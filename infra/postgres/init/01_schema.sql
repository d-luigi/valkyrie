-- STRATA Phase 1 PostGIS + TimescaleDB Schema
-- Unifies terrain features, H3 zones, dynamic hydro/SAR snapshots, exposed assets, and MVT serving.

CREATE EXTENSION IF NOT EXISTS postgis;

DO $$
BEGIN
    CREATE EXTENSION IF NOT EXISTS timescaledb;
EXCEPTION
    WHEN OTHERS THEN
        RAISE NOTICE 'timescaledb extension unavailable; continuing with standard PostgreSQL tables';
END $$;

CREATE TABLE IF NOT EXISTS corridors (
    id              TEXT PRIMARY KEY,
    name            TEXT NOT NULL,
    state_region    TEXT NOT NULL,
    primary_hazard  TEXT NOT NULL CHECK (primary_hazard IN ('landslide', 'flood', 'both')),
    center_lon      DOUBLE PRECISION NOT NULL,
    center_lat      DOUBLE PRECISION NOT NULL,
    zoom            DOUBLE PRECISION NOT NULL DEFAULT 10.5,
    bbox            DOUBLE PRECISION[4] NOT NULL,
    description     TEXT NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS h3_zones (
    h3_index        TEXT PRIMARY KEY,
    corridor_id     TEXT NOT NULL REFERENCES corridors(id) ON DELETE CASCADE,
    resolution      INTEGER NOT NULL CHECK (resolution BETWEEN 7 AND 10),
    centroid_lon    DOUBLE PRECISION NOT NULL,
    centroid_lat    DOUBLE PRECISION NOT NULL,
    geom            GEOMETRY(Polygon, 4326) NOT NULL,
    geom_3857       GEOMETRY(Polygon, 3857) NOT NULL,

    -- Static Landslide Terrain Features (30m DEM + OSM/GSI)
    elevation_m     DOUBLE PRECISION NOT NULL,
    slope_deg       DOUBLE PRECISION NOT NULL,
    max_slope_deg   DOUBLE PRECISION NOT NULL,
    aspect_deg      DOUBLE PRECISION NOT NULL,
    curvature       DOUBLE PRECISION NOT NULL,
    twi             DOUBLE PRECISION NOT NULL,
    dist_to_road_m  DOUBLE PRECISION NOT NULL,
    dist_to_fault_m DOUBLE PRECISION NOT NULL,
    ndvi            DOUBLE PRECISION NOT NULL,

    -- Static Flood Hydro-Geomorphic Features
    hand_m              DOUBLE PRECISION NOT NULL,
    flow_accumulation   DOUBLE PRECISION NOT NULL,
    drainage_density    DOUBLE PRECISION NOT NULL,
    dist_to_river_m     DOUBLE PRECISION NOT NULL,

    -- Exposed Critical Infrastructure Counts
    exposed_bridges     INTEGER NOT NULL DEFAULT 0,
    exposed_clinics     INTEGER NOT NULL DEFAULT 0,
    exposed_hwy_km      DOUBLE PRECISION NOT NULL DEFAULT 0.0,
    highway_name        TEXT NOT NULL DEFAULT '',
    locality_name       TEXT NOT NULL DEFAULT '',

    data_quality_ok BOOLEAN NOT NULL DEFAULT TRUE,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_h3_zones_corridor ON h3_zones (corridor_id);
CREATE INDEX IF NOT EXISTS idx_h3_zones_geom ON h3_zones USING GIST (geom);
CREATE INDEX IF NOT EXISTS idx_h3_zones_geom_3857 ON h3_zones USING GIST (geom_3857);

-- Dynamic time-series snapshots (T-7d -> Live -> +48h forecast)
CREATE TABLE IF NOT EXISTS zone_risk_snapshots (
    observed_at         TIMESTAMPTZ NOT NULL,
    time_offset_hours   INTEGER NOT NULL,
    h3_index            TEXT NOT NULL REFERENCES h3_zones(h3_index) ON DELETE CASCADE,

    -- Dynamic hydrometeorological & SAR signals
    rain_1h_mm          DOUBLE PRECISION NOT NULL DEFAULT 0,
    rain_3h_mm          DOUBLE PRECISION NOT NULL DEFAULT 0,
    rain_24h_mm         DOUBLE PRECISION NOT NULL DEFAULT 0,
    rain_72h_mm         DOUBLE PRECISION NOT NULL DEFAULT 0,
    rain_7d_mm          DOUBLE PRECISION NOT NULL DEFAULT 0,
    rain_15d_mm         DOUBLE PRECISION NOT NULL DEFAULT 0,
    api_index           DOUBLE PRECISION NOT NULL DEFAULT 0,
    upstream_rain_mm    DOUBLE PRECISION NOT NULL DEFAULT 0,
    sar_water_fraction  DOUBLE PRECISION NOT NULL DEFAULT 0,
    sar_coherence_drop  DOUBLE PRECISION NOT NULL DEFAULT 0,
    sar_occluded        BOOLEAN NOT NULL DEFAULT FALSE,

    -- Computed Risk Scores (0-100) and Tiers
    landslide_score     DOUBLE PRECISION NOT NULL,
    flood_score         DOUBLE PRECISION NOT NULL,
    combined_score      DOUBLE PRECISION NOT NULL,
    risk_tier           TEXT NOT NULL CHECK (risk_tier IN ('SAFE', 'CAUTION', 'HIGH_RISK', 'UNKNOWN')),
    top_drivers_json    JSONB NOT NULL DEFAULT '[]'::jsonb,

    PRIMARY KEY (h3_index, time_offset_hours, observed_at)
);

CREATE INDEX IF NOT EXISTS idx_zone_snapshots_offset ON zone_risk_snapshots (time_offset_hours, h3_index);

-- Convert snapshots to Timescale hypertable when available
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'timescaledb') THEN
        PERFORM create_hypertable('zone_risk_snapshots', 'observed_at', if_not_exists => TRUE);
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS field_reports (
    id              BIGSERIAL PRIMARY KEY,
    h3_index        TEXT NOT NULL REFERENCES h3_zones(h3_index) ON DELETE CASCADE,
    corridor_id     TEXT NOT NULL REFERENCES corridors(id) ON DELETE CASCADE,
    hazard_type     TEXT NOT NULL CHECK (hazard_type IN ('landslide', 'flood', 'road_blockage', 'false_positive')),
    severity        TEXT NOT NULL CHECK (severity IN ('low', 'medium', 'high', 'critical')),
    reporter_name   TEXT NOT NULL,
    notes           TEXT NOT NULL,
    latitude        DOUBLE PRECISION NOT NULL,
    longitude       DOUBLE PRECISION NOT NULL,
    verified        BOOLEAN NOT NULL DEFAULT FALSE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Latest snapshot helper view per time_offset_hours
CREATE OR REPLACE VIEW latest_zone_snapshots AS
SELECT DISTINCT ON (h3_index, time_offset_hours)
    *
FROM zone_risk_snapshots
ORDER BY h3_index, time_offset_hours, observed_at DESC;

-- Mapbox Vector Tile function powered by PostGIS ST_AsMVT
CREATE OR REPLACE FUNCTION strata_mvt_risk_tile(
    z INTEGER,
    x INTEGER,
    y INTEGER,
    p_hazard TEXT DEFAULT 'both',
    p_time_offset INTEGER DEFAULT 0
)
RETURNS BYTEA
LANGUAGE SQL
STABLE
PARALLEL SAFE
AS $$
WITH bounds AS (
    SELECT ST_TileEnvelope(z, x, y) AS geom
),
mvt_features AS (
    SELECT
        z.h3_index,
        z.corridor_id,
        z.locality_name,
        z.highway_name,
        ROUND(z.elevation_m::numeric, 1) AS elevation_m,
        ROUND(z.slope_deg::numeric, 1) AS slope_deg,
        ROUND(z.hand_m::numeric, 1) AS hand_m,
        ROUND(s.rain_72h_mm::numeric, 1) AS rain_72h_mm,
        ROUND(s.sar_water_fraction::numeric, 3) AS sar_water_fraction,
        ROUND(
            CASE
                WHEN p_hazard = 'landslide' THEN s.landslide_score
                WHEN p_hazard = 'flood' THEN s.flood_score
                ELSE s.combined_score
            END::numeric, 1
        ) AS risk_score,
        s.risk_tier,
        z.exposed_bridges,
        z.exposed_clinics,
        ROUND(z.exposed_hwy_km::numeric, 2) AS exposed_hwy_km,
        ST_AsMVTGeom(
            z.geom_3857,
            bounds.geom,
            4096,
            256,
            true
        ) AS geom
    FROM h3_zones z
    JOIN latest_zone_snapshots s
      ON s.h3_index = z.h3_index
     AND s.time_offset_hours = p_time_offset
    CROSS JOIN bounds
    WHERE z.geom_3857 && bounds.geom
)
SELECT COALESCE(ST_AsMVT(mvt_features, 'strata_risk_zones', 4096, 'geom'), ''::bytea)
FROM mvt_features
WHERE geom IS NOT NULL;
$$;
