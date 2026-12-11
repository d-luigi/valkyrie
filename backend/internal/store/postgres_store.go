package store

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/strata-ner/backend/internal/models"
	"github.com/strata-ner/backend/internal/scoring"
)

// PostgresStore connects to PostgreSQL + PostGIS + TimescaleDB and uses ST_AsMVT for tiles.
type PostgresStore struct {
	pool     *pgxpool.Pool
	seedMeta map[string]models.Corridor
}

// NewPostgresStore creates a pooled connection to PostgreSQL/PostGIS and verifies connectivity.
func NewPostgresStore(ctx context.Context, databaseURL string, seedPath string) (*PostgresStore, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	meta := make(map[string]models.Corridor)
	if seedStore, err := NewSeedStore(seedPath); err == nil {
		for _, c := range seedStore.corridors {
			meta[c.ID] = c
		}
	}

	return &PostgresStore{pool: pool, seedMeta: meta}, nil
}

func (p *PostgresStore) Mode() string {
	return "postgres-postgis"
}

func (p *PostgresStore) Close() {
	p.pool.Close()
}

func (p *PostgresStore) ListCorridors(
	ctx context.Context,
	hazard models.HazardMode,
	timeOffset int,
	cfg scoring.ThresholdConfig,
) ([]models.CorridorSummary, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT id, name, state_region, primary_hazard, center_lon, center_lat, zoom, bbox, description
		FROM corridors
		ORDER BY id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var summaries []models.CorridorSummary
	byID := make(map[string]*models.CorridorSummary)
	for rows.Next() {
		var c models.Corridor
		var hazardStr string
		var bboxSlice []float64
		if err := rows.Scan(
			&c.ID, &c.Name, &c.StateRegion, &hazardStr,
			&c.CenterLon, &c.CenterLat, &c.Zoom, &bboxSlice, &c.Description,
		); err != nil {
			return nil, err
		}
		c.PrimaryHazard = models.HazardMode(hazardStr)
		if len(bboxSlice) == 4 {
			copy(c.BBox[:], bboxSlice)
		}
		if extra, ok := p.seedMeta[c.ID]; ok {
			c.RoadPolyline = extra.RoadPolyline
			c.RiverPolyline = extra.RiverPolyline
			c.FaultPolyline = extra.FaultPolyline
		}
		summaries = append(summaries, models.CorridorSummary{Corridor: c})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range summaries {
		byID[summaries[i].ID] = &summaries[i]
	}

	zones, err := p.ListZones(ctx, "all", hazard, timeOffset, cfg)
	if err != nil {
		return nil, err
	}
	for _, z := range zones {
		cs, ok := byID[z.CorridorID]
		if !ok {
			continue
		}
		cs.TotalZones++
		switch z.RiskTier {
		case models.TierHighRisk:
			cs.HighRiskZones++
			cs.ExposedBridges += z.ExposedBridges
			cs.ExposedClinics += z.ExposedClinics
			cs.ExposedHighwayKm += z.ExposedHwyKm
		case models.TierCaution:
			cs.CautionZones++
		case models.TierUnknown:
			cs.UnknownZones++
		default:
			cs.SafeZones++
		}
	}
	for i := range summaries {
		summaries[i].ExposedHighwayKm = math.Round(summaries[i].ExposedHighwayKm*100) / 100
	}
	return summaries, nil
}

func (p *PostgresStore) ListZones(
	ctx context.Context,
	corridorID string,
	hazard models.HazardMode,
	timeOffset int,
	cfg scoring.ThresholdConfig,
) ([]models.ScoredZoneView, error) {
	query := `
		SELECT
			z.h3_index, z.corridor_id, z.resolution, z.centroid_lon, z.centroid_lat,
			ST_AsGeoJSON(z.geom)::text,
			z.elevation_m, z.slope_deg, z.max_slope_deg, z.aspect_deg, z.curvature,
			z.twi, z.dist_to_road_m, z.dist_to_fault_m, z.ndvi,
			z.hand_m, z.flow_accumulation, z.drainage_density, z.dist_to_river_m,
			z.exposed_bridges, z.exposed_clinics, z.exposed_hwy_km,
			z.highway_name, z.locality_name, z.data_quality_ok,
			c.primary_hazard,
			s.observed_at, s.time_offset_hours,
			s.rain_1h_mm, s.rain_3h_mm, s.rain_24h_mm, s.rain_72h_mm,
			s.rain_7d_mm, s.rain_15d_mm, s.api_index, s.upstream_rain_mm,
			s.sar_water_fraction, s.sar_coherence_drop, s.sar_occluded
		FROM h3_zones z
		JOIN corridors c ON c.id = z.corridor_id
		JOIN latest_zone_snapshots s ON s.h3_index = z.h3_index AND s.time_offset_hours = $1
		WHERE ($2 = '' OR $2 = 'all' OR z.corridor_id = $2)
		ORDER BY z.h3_index
	`
	rows, err := p.pool.Query(ctx, query, timeOffset, corridorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.ScoredZoneView
	for rows.Next() {
		scored, err := scanAndScoreRow(rows, hazard, cfg)
		if err != nil {
			return nil, err
		}
		out = append(out, scored)
	}
	return out, rows.Err()
}

// ListZonesAtSnapshot scores static terrain against a supplied historical weather snapshot.
func (p *PostgresStore) ListZonesAtSnapshot(
	ctx context.Context,
	corridorID string,
	hazard models.HazardMode,
	snapshot models.ZoneSnapshot,
	cfg scoring.ThresholdConfig,
) ([]models.ScoredZoneView, error) {
	query := `
		SELECT
			z.h3_index, z.corridor_id, z.resolution, z.centroid_lon, z.centroid_lat,
			ST_AsGeoJSON(z.geom)::text,
			z.elevation_m, z.slope_deg, z.max_slope_deg, z.aspect_deg, z.curvature,
			z.twi, z.dist_to_road_m, z.dist_to_fault_m, z.ndvi,
			z.hand_m, z.flow_accumulation, z.drainage_density, z.dist_to_river_m,
			z.exposed_bridges, z.exposed_clinics, z.exposed_hwy_km,
			z.highway_name, z.locality_name, z.data_quality_ok,
			c.primary_hazard,
			s.observed_at, s.time_offset_hours,
			s.rain_1h_mm, s.rain_3h_mm, s.rain_24h_mm, s.rain_72h_mm,
			s.rain_7d_mm, s.rain_15d_mm, s.api_index, s.upstream_rain_mm,
			s.sar_water_fraction, s.sar_coherence_drop, s.sar_occluded
		FROM h3_zones z
		JOIN corridors c ON c.id = z.corridor_id
		JOIN latest_zone_snapshots s ON s.h3_index = z.h3_index AND s.time_offset_hours = 0
		WHERE ($1 = '' OR $1 = 'all' OR z.corridor_id = $1)
		ORDER BY z.h3_index
	`
	rows, err := p.pool.Query(ctx, query, corridorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.ScoredZoneView
	for rows.Next() {
		zone, _, primary, err := scanZoneRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, scoring.ScoreZone(zone, snapshot, primary, hazard, cfg))
	}
	return out, rows.Err()
}

func (p *PostgresStore) GetZone(
	ctx context.Context,
	h3Index string,
	hazard models.HazardMode,
	timeOffset int,
	cfg scoring.ThresholdConfig,
) (*models.ScoredZoneView, error) {
	query := `
		SELECT
			z.h3_index, z.corridor_id, z.resolution, z.centroid_lon, z.centroid_lat,
			ST_AsGeoJSON(z.geom)::text,
			z.elevation_m, z.slope_deg, z.max_slope_deg, z.aspect_deg, z.curvature,
			z.twi, z.dist_to_road_m, z.dist_to_fault_m, z.ndvi,
			z.hand_m, z.flow_accumulation, z.drainage_density, z.dist_to_river_m,
			z.exposed_bridges, z.exposed_clinics, z.exposed_hwy_km,
			z.highway_name, z.locality_name, z.data_quality_ok,
			c.primary_hazard,
			s.observed_at, s.time_offset_hours,
			s.rain_1h_mm, s.rain_3h_mm, s.rain_24h_mm, s.rain_72h_mm,
			s.rain_7d_mm, s.rain_15d_mm, s.api_index, s.upstream_rain_mm,
			s.sar_water_fraction, s.sar_coherence_drop, s.sar_occluded
		FROM h3_zones z
		JOIN corridors c ON c.id = z.corridor_id
		JOIN latest_zone_snapshots s ON s.h3_index = z.h3_index AND s.time_offset_hours = $1
		WHERE z.h3_index = $2
		LIMIT 1
	`
	row := p.pool.QueryRow(ctx, query, timeOffset, h3Index)
	scored, err := scanAndScoreRow(row, hazard, cfg)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &scored, nil
}

func (p *PostgresStore) ListAlerts(
	ctx context.Context,
	corridorID string,
	hazard models.HazardMode,
	timeOffset int,
	cfg scoring.ThresholdConfig,
) ([]models.AlertItem, error) {
	zones, err := p.ListZones(ctx, corridorID, hazard, timeOffset, cfg)
	if err != nil {
		return nil, err
	}
	var alerts []models.AlertItem
	for _, z := range zones {
		if z.RiskTier != models.TierHighRisk && z.RiskTier != models.TierCaution {
			continue
		}
		primaryDriver := "Composite Risk Index"
		if len(z.TopDrivers) > 0 {
			primaryDriver = fmt.Sprintf("%s (%s)", z.TopDrivers[0].Factor, z.TopDrivers[0].Detail)
		}
		alerts = append(alerts, models.AlertItem{
			ID:             fmt.Sprintf("%s-%d", z.H3Index, timeOffset),
			H3Index:        z.H3Index,
			CorridorID:     z.CorridorID,
			LocalityName:   z.LocalityName,
			HighwayName:    z.HighwayName,
			Hazard:         hazard,
			RiskScore:      z.RiskScore,
			RiskTier:       z.RiskTier,
			PrimaryDriver:  primaryDriver,
			ExposedBridges: z.ExposedBridges,
			ExposedClinics: z.ExposedClinics,
			ExposedHwyKm:   z.ExposedHwyKm,
			CentroidLon:    z.CentroidLon,
			CentroidLat:    z.CentroidLat,
			IssuedAt:       z.ObservedAt,
			Drivers:        z.TopDrivers,
		})
	}
	sort.Slice(alerts, func(i, j int) bool {
		if alerts[i].RiskTier != alerts[j].RiskTier {
			return alerts[i].RiskTier == models.TierHighRisk
		}
		return alerts[i].RiskScore > alerts[j].RiskScore
	})
	return alerts, nil
}

func (p *PostgresStore) ListReports(ctx context.Context, corridorID string) ([]models.FieldReport, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT id, h3_index, corridor_id, hazard_type, severity, reporter_name, notes, latitude, longitude, verified, created_at
		FROM field_reports
		WHERE ($1 = '' OR $1 = 'all' OR corridor_id = $1)
		ORDER BY created_at DESC
	`, corridorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.FieldReport
	for rows.Next() {
		var r models.FieldReport
		if err := rows.Scan(
			&r.ID, &r.H3Index, &r.CorridorID, &r.HazardType, &r.Severity,
			&r.ReporterName, &r.Notes, &r.Latitude, &r.Longitude, &r.Verified, &r.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (p *PostgresStore) CreateReport(ctx context.Context, report models.FieldReport) (*models.FieldReport, error) {
	err := p.pool.QueryRow(ctx, `
		INSERT INTO field_reports (h3_index, corridor_id, hazard_type, severity, reporter_name, notes, latitude, longitude, verified)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, created_at
	`,
		report.H3Index, report.CorridorID, report.HazardType, report.Severity,
		report.ReporterName, report.Notes, report.Latitude, report.Longitude, report.Verified,
	).Scan(&report.ID, &report.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &report, nil
}

func (p *PostgresStore) GetRiskTileMVT(
	ctx context.Context,
	z, x, y int,
	hazard models.HazardMode,
	timeOffset int,
	_ scoring.ThresholdConfig,
) ([]byte, error) {
	var tileBytes []byte
	err := p.pool.QueryRow(
		ctx,
		`SELECT strata_mvt_risk_tile($1, $2, $3, $4, $5)`,
		z, x, y, string(hazard), timeOffset,
	).Scan(&tileBytes)
	if err != nil {
		return nil, err
	}
	return tileBytes, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanAndScoreRow(r rowScanner, mode models.HazardMode, cfg scoring.ThresholdConfig) (models.ScoredZoneView, error) {
	z, s, primaryHazard, err := scanZoneRow(r)
	if err != nil {
		return models.ScoredZoneView{}, err
	}
	return scoring.ScoreZone(z, s, primaryHazard, mode, cfg), nil
}

func scanZoneRow(r rowScanner) (models.H3Zone, models.ZoneSnapshot, models.HazardMode, error) {
	var z models.H3Zone
	var s models.ZoneSnapshot
	var geomJSON string
	var primaryHazard string

	err := r.Scan(
		&z.H3Index, &z.CorridorID, &z.Resolution, &z.CentroidLon, &z.CentroidLat,
		&geomJSON,
		&z.ElevationM, &z.SlopeDeg, &z.MaxSlopeDeg, &z.AspectDeg, &z.Curvature,
		&z.TWI, &z.DistToRoadM, &z.DistToFaultM, &z.NDVI,
		&z.HandM, &z.FlowAccumulation, &z.DrainageDensity, &z.DistToRiverM,
		&z.ExposedBridges, &z.ExposedClinics, &z.ExposedHwyKm,
		&z.HighwayName, &z.LocalityName, &z.DataQualityOK,
		&primaryHazard,
		&s.ObservedAt, &s.TimeOffsetHours,
		&s.Rain1hMM, &s.Rain3hMM, &s.Rain24hMM, &s.Rain72hMM,
		&s.Rain7dMM, &s.Rain15dMM, &s.APIIndex, &s.UpstreamRainMM,
		&s.SARWaterFraction, &s.SARCoherenceDrop, &s.SAROccluded,
	)
	if err != nil {
		return models.H3Zone{}, models.ZoneSnapshot{}, "", err
	}

	var polyGeom struct {
		Coordinates [][][2]float64 `json:"coordinates"`
	}
	if err := json.Unmarshal([]byte(geomJSON), &polyGeom); err == nil && len(polyGeom.Coordinates) > 0 {
		z.Polygon = polyGeom.Coordinates[0]
	}
	return z, s, models.HazardMode(primaryHazard), nil
}
