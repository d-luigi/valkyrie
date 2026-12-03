"""Static H3 + 30m DEM terrain feature pipeline and dynamic snapshot synthesis."""

from __future__ import annotations

import hashlib
import json
import math
import urllib.request
from datetime import datetime, timedelta, timezone
from pathlib import Path
from typing import Any, Dict, Iterable, List, Optional, Sequence, Tuple

import h3
import numpy as np

from strata_ml.corridors import PILOT_CORRIDORS, CorridorSpec, Waypoint

TIME_OFFSETS_HOURS: Tuple[int, ...] = (-168, -120, -72, -48, -24, 0, 24, 48)
OPEN_METEO_ELEVATION_URL = "https://api.open-meteo.com/v1/elevation"


def haversine_m(lat1: float, lon1: float, lat2: float, lon2: float) -> float:
    """Great-circle distance in meters between two WGS84 points."""
    r = 6371000.0
    p1, p2 = math.radians(lat1), math.radians(lat2)
    dp = math.radians(lat2 - lat1)
    dl = math.radians(lon2 - lon1)
    a = math.sin(dp / 2.0) ** 2 + math.cos(p1) * math.cos(p2) * math.sin(dl / 2.0) ** 2
    return 2.0 * r * math.atan2(math.sqrt(a), math.sqrt(max(0.0, 1.0 - a)))


def min_distance_to_polyline_m(
    lat: float, lon: float, polyline: Sequence[Tuple[float, float]]
) -> float:
    """Approximate minimum distance in meters from (lat, lon) to a (lon, lat) polyline."""
    if not polyline:
        return 5000.0
    if len(polyline) == 1:
        return haversine_m(lat, lon, polyline[0][1], polyline[0][0])

    best = float("inf")
    # Local equirectangular projection around query point for segment projection accuracy
    cos_lat = math.cos(math.radians(lat))
    m_per_deg_lat = 111132.92
    m_per_deg_lon = 111412.84 * max(0.2, cos_lat)

    for (x1_lon, y1_lat), (x2_lon, y2_lat) in zip(polyline[:-1], polyline[1:]):
        ax = (x1_lon - lon) * m_per_deg_lon
        ay = (y1_lat - lat) * m_per_deg_lat
        bx = (x2_lon - lon) * m_per_deg_lon
        by = (y2_lat - lat) * m_per_deg_lat
        dx, dy = bx - ax, by - ay
        seg_len_sq = dx * dx + dy * dy
        if seg_len_sq <= 1e-9:
            d = math.hypot(ax, ay)
        else:
            t = max(0.0, min(1.0, -(ax * dx + ay * dy) / seg_len_sq))
            px = ax + t * dx
            py = ay + t * dy
            d = math.hypot(px, py)
        if d < best:
            best = d
    return best


def _deterministic_noise(h3_index: str, salt: str) -> float:
    """Deterministic uniform [0.0, 1.0) hash per H3 cell."""
    digest = hashlib.sha256(f"{h3_index}:{salt}".encode("utf-8")).digest()
    val = int.from_bytes(digest[:8], "big")
    return val / float(1 << 64)


def _nearest_waypoint(lat: float, lon: float, waypoints: Sequence[Waypoint]) -> Tuple[Waypoint, float]:
    best_wp = waypoints[0]
    best_dist = float("inf")
    for wp in waypoints:
        d = haversine_m(lat, lon, wp.lat, wp.lon)
        if d < best_dist:
            best_dist = d
            best_wp = wp
    return best_wp, best_dist


def _sample_dem_patch_from_geotiff(
    dem_path: Path, lat: float, lon: float
) -> Optional[Tuple[float, float, float, float, float]]:
    """Sample elevation, slope, max_slope, aspect, curvature from a 30m DEM GeoTIFF if available."""
    try:
        import rasterio
        from rasterio.windows import Window
    except ImportError:
        return None

    with rasterio.open(dem_path) as src:
        if not (src.bounds.left <= lon <= src.bounds.right and src.bounds.bottom <= lat <= src.bounds.top):
            return None
        row, col = src.index(lon, lat)
        r0 = max(0, row - 2)
        c0 = max(0, col - 2)
        win = Window(c0, r0, min(5, src.width - c0), min(5, src.height - r0))
        patch = src.read(1, window=win).astype(np.float64)
        if patch.shape[0] < 3 or patch.shape[1] < 3:
            return None
        nodata = src.nodata
        if nodata is not None:
            patch = np.where(patch == nodata, np.nan, patch)
        if np.isnan(patch).any():
            patch = np.nan_to_num(patch, nan=float(np.nanmean(patch)))
        res_m = 30.0
        dy, dx = np.gradient(patch, res_m)
        slope_rad = np.arctan(np.hypot(dx, dy))
        slope_deg_arr = np.degrees(slope_rad)
        aspect_arr = (np.degrees(np.arctan2(-dx, dy)) + 360.0) % 360.0
        lap = np.gradient(dx, axis=1) + np.gradient(dy, axis=0)
        center_r, center_c = patch.shape[0] // 2, patch.shape[1] // 2
        return (
            float(patch[center_r, center_c]),
            float(np.mean(slope_deg_arr)),
            float(np.max(slope_deg_arr)),
            float(aspect_arr[center_r, center_c]),
            float(lap[center_r, center_c]),
        )


def _fetch_open_meteo_elevations(coords: Sequence[Tuple[float, float]]) -> Optional[List[float]]:
    """Batch-fetch Copernicus DEM elevations (meters) from Open-Meteo Elevation API."""
    if not coords:
        return []
    out: List[float] = []
    batch_size = 95
    try:
        for i in range(0, len(coords), batch_size):
            batch = coords[i : i + batch_size]
            lats = ",".join(f"{lat:.5f}" for lat, _ in batch)
            lons = ",".join(f"{lon:.5f}" for _, lon in batch)
            url = f"{OPEN_METEO_ELEVATION_URL}?latitude={lats}&longitude={lons}"
            req = urllib.request.Request(url, headers={"User-Agent": "VALKRYE-DEM/1.0"})
            with urllib.request.urlopen(req, timeout=12) as resp:
                payload = json.loads(resp.read().decode("utf-8"))
            elevs = payload.get("elevation")
            if not isinstance(elevs, list) or len(elevs) != len(batch):
                return None
            out.extend(float(v) for v in elevs)
        return out
    except Exception:
        return None


def _compute_real_dem_features_for_cells(
    cell_coords: Sequence[Tuple[float, float]],
) -> Optional[List[Tuple[float, float, float, float, float]]]:
    """Compute real (elevation_m, slope_deg, max_slope_deg, aspect_deg, curvature) via 90m stencil."""
    step_deg = 0.00085  # ~94 m finite difference stencil matching Copernicus GLO-90 DEM
    stencil_coords: List[Tuple[float, float]] = []
    for lat, lon in cell_coords:
        stencil_coords.extend(
            [
                (lat, lon),
                (lat + step_deg, lon),
                (lat - step_deg, lon),
                (lat, lon + step_deg),
                (lat, lon - step_deg),
            ]
        )

    elevs = _fetch_open_meteo_elevations(stencil_coords)
    if elevs is None or len(elevs) != len(stencil_coords):
        return None

    results: List[Tuple[float, float, float, float, float]] = []
    for idx, (lat, _) in enumerate(cell_coords):
        z_c, z_n, z_s, z_e, z_w = elevs[idx * 5 : idx * 5 + 5]
        dx_m = 2.0 * step_deg * 111412.84 * max(0.2, math.cos(math.radians(lat)))
        dy_m = 2.0 * step_deg * 111132.92
        dz_dx = (z_e - z_w) / dx_m
        dz_dy = (z_n - z_s) / dy_m

        slope_deg = math.degrees(math.atan(math.hypot(dz_dx, dz_dy)))
        # Directional max slope across the 4 cardinal neighbors
        d_n = abs(z_n - z_c) / (dy_m * 0.5)
        d_s = abs(z_s - z_c) / (dy_m * 0.5)
        d_e = abs(z_e - z_c) / (dx_m * 0.5)
        d_w = abs(z_w - z_c) / (dx_m * 0.5)
        max_slope_deg = math.degrees(math.atan(max(d_n, d_s, d_e, d_w)))
        aspect_deg = (math.degrees(math.atan2(-dz_dx, dz_dy)) + 360.0) % 360.0
        curvature = round(((z_n + z_s + z_e + z_w) - 4.0 * z_c) / 10.0, 3)

        results.append((z_c, slope_deg, max_slope_deg, aspect_deg, curvature))
    return results


def _synthesize_static_features(
    corridor: CorridorSpec,
    h3_index: str,
    lat: float,
    lon: float,
    dem_path: Optional[Path] = None,
    real_dem_stats: Optional[Tuple[float, float, float, float, float]] = None,
    corridor_base_elev: Optional[float] = None,
) -> Dict[str, Any]:
    """Compute realistic static terrain and hydro-geomorphic features per H3 cell."""
    n1 = _deterministic_noise(h3_index, "n1")
    n2 = _deterministic_noise(h3_index, "n2")
    n3 = _deterministic_noise(h3_index, "n3")
    n4 = _deterministic_noise(h3_index, "n4")

    wp, wp_dist_m = _nearest_waypoint(lat, lon, corridor.waypoints)
    dist_road = min_distance_to_polyline_m(lat, lon, corridor.road_polyline)
    dist_river = min_distance_to_polyline_m(lat, lon, corridor.river_polyline)
    dist_fault = min_distance_to_polyline_m(lat, lon, corridor.fault_polyline)

    # Decay hotspot influence smoothly across neighborhood (~6 km scale)
    hotspot = wp.hotspot_weight * math.exp(-wp_dist_m / 6500.0)

    dem_stats = real_dem_stats or (
        _sample_dem_patch_from_geotiff(dem_path, lat, lon) if dem_path else None
    )

    if corridor.primary_hazard == "landslide":
        # Himalayan gorge terrain: elevation rises northward from Sevoke (~220m) to Gangtok (~1750m)
        north_progress = max(0.0, min(1.0, (lat - 26.86) / 0.50))
        valley_climb = min(650.0, dist_river * 0.22)
        base_elev = 210.0 + north_progress * 1350.0 + valley_climb + (n1 - 0.5) * 140.0
        base_slope = 17.0 + 21.0 * hotspot + (10.0 if dist_road < 450.0 else 2.5) + (n2 - 0.5) * 8.5
        base_slope = max(6.0, min(48.0, base_slope))
        max_slope = min(58.0, base_slope + 4.5 + n3 * 7.5)
        aspect = round((95.0 + n4 * 170.0) % 360.0, 1)
        curvature = round((n2 - 0.45) * 1.4, 3)
        twi = round(max(3.5, min(14.5, 6.2 + (1.0 - min(1.0, dist_river / 2500.0)) * 5.2 + n3 * 2.1)), 2)
        hand_m = round(max(4.0, 12.0 + valley_climb * 0.24 + n1 * 18.0), 1)
        flow_acc = round(max(12.0, 45.0 + (1.0 - min(1.0, dist_river / 2500.0)) * 280.0 + n4 * 60.0), 1)
        drainage_density = round(1.8 + n2 * 1.4, 2)
        ndvi = round(max(0.18, min(0.84, 0.68 - 0.22 * hotspot + (n1 - 0.5) * 0.14)), 3)

        exposed_bridges = 1 if dist_road < 900.0 and dist_river < 850.0 else 0
        exposed_clinics = 1 if wp_dist_m < 1800.0 and n3 > 0.55 else 0
        exposed_hwy_km = round(max(0.0, (1400.0 - dist_road) / 1400.0) * 1.45, 2) if dist_road < 1400.0 else 0.0
        # Flag rare SAR radar-shadow occlusion on ultra-steep ridge pockets
        data_quality_ok = not (n4 > 0.965 and base_slope > 30.0)
    else:
        # Brahmaputra-Kopili alluvial flood plain: gentle low elevation, ultra-low HAND near channels
        east_progress = max(0.0, min(1.0, (lon - 92.10) / 1.55))
        channel_relief = min(14.0, (dist_river / 1000.0) * 0.65)
        base_elev = 54.0 + east_progress * 26.0 + channel_relief + (n1 - 0.5) * 6.0
        base_slope = max(0.4, min(9.5, 1.2 + (1.0 - hotspot) * 2.8 + n2 * 2.4))
        max_slope = min(14.0, base_slope + 1.2 + n3 * 2.5)
        aspect = round(n4 * 360.0, 1)
        curvature = round((n2 - 0.55) * 0.25, 3)
        hand_m = round(max(0.25, min(14.0, 0.35 + (dist_river / 4500.0) * 4.8 + (1.0 - hotspot) * 2.9 + n1 * 1.1)), 2)
        twi = round(max(7.5, min(19.5, 12.2 + hotspot * 4.8 + n3 * 1.8)), 2)
        flow_acc = round(max(180.0, 620.0 + hotspot * 3200.0 + (1.0 / max(0.4, hand_m)) * 450.0 + n4 * 350.0), 1)
        drainage_density = round(2.6 + hotspot * 2.1 + n2 * 0.8, 2)
        ndvi = round(max(0.12, min(0.76, 0.48 - 0.16 * hotspot + (n1 - 0.5) * 0.14)), 3)

        exposed_bridges = 1 + int(n2 > 0.65) if dist_road < 2400.0 and dist_river < 3500.0 else 0
        exposed_clinics = 1 if wp_dist_m < 4200.0 and n3 > 0.52 else 0
        exposed_hwy_km = round(max(0.0, (3200.0 - dist_road) / 3200.0) * 3.8, 2) if dist_road < 3200.0 else 0.0
        data_quality_ok = not (n4 > 0.975)

    if dem_stats is not None:
        base_elev, base_slope, max_slope, aspect, curvature = dem_stats
        if corridor_base_elev is not None and corridor.primary_hazard == "flood":
            hand_m = round(max(0.2, base_elev - corridor_base_elev), 2)
        elif corridor_base_elev is not None:
            hand_m = round(max(1.5, base_elev - corridor_base_elev), 1)

    return {
        "elevation_m": round(base_elev, 1),
        "slope_deg": round(base_slope, 1),
        "max_slope_deg": round(max_slope, 1),
        "aspect_deg": round(aspect, 1),
        "curvature": curvature,
        "twi": twi,
        "dist_to_road_m": round(dist_road, 1),
        "dist_to_fault_m": round(dist_fault, 1),
        "ndvi": ndvi,
        "hand_m": hand_m,
        "flow_accumulation": flow_acc,
        "drainage_density": drainage_density,
        "dist_to_river_m": round(dist_river, 1),
        "exposed_bridges": exposed_bridges,
        "exposed_clinics": exposed_clinics,
        "exposed_hwy_km": exposed_hwy_km,
        "highway_name": wp.highway_name,
        "locality_name": wp.name,
        "data_quality_ok": data_quality_ok,
        "_hotspot": round(hotspot, 4),
    }


def _time_wave_multiplier(offset_hours: int) -> float:
    """Simulates a monsoon rainfall escalation curve from T-7d (-168h) to +48h forecast."""
    curve = {
        -168: 0.28,
        -120: 0.36,
        -72: 0.52,
        -48: 0.68,
        -24: 0.84,
        0: 1.00,
        24: 1.14,
        48: 1.24,
    }
    return curve.get(offset_hours, 1.0)


def _compute_drivers_and_scores(
    corridor: CorridorSpec,
    static: Dict[str, Any],
    dyn: Dict[str, Any],
) -> Dict[str, Any]:
    """Compute landslide, flood, and combined risk scores + top 3 'Why is it Red?' drivers."""
    if not static["data_quality_ok"] or dyn["sar_occluded"]:
        return {
            "landslide_score": 0.0,
            "flood_score": 0.0,
            "combined_score": 0.0,
            "risk_tier": "UNKNOWN",
            "top_drivers": [
                {"factor": "SAR Radar Shadow / Missing Telemetry", "detail": "Terrain occluded in pass", "impact": 100.0},
                {"factor": "Quality Flag", "detail": "Marked Unknown instead of Safe", "impact": 85.0},
                {"factor": "Field Confirmation Needed", "detail": "Awaiting optical/field check", "impact": 60.0},
            ],
        }

    # Landslide factor contributions (0..100 normalized)
    f_rain72 = min(100.0, (dyn["rain_72h_mm"] / 260.0) * 100.0)
    f_rain15d = min(100.0, (dyn["rain_15d_mm"] / 580.0) * 100.0)
    f_slope = min(100.0, max(0.0, (static["slope_deg"] - 8.0) / 34.0) * 100.0)
    f_road = min(100.0, max(0.0, (1200.0 - static["dist_to_road_m"]) / 1200.0) * 100.0)
    f_twi = min(100.0, max(0.0, (static["twi"] - 4.0) / 11.0) * 100.0)

    landslide_score = round(
        min(
            99.0,
            0.34 * f_rain72 + 0.28 * f_slope + 0.16 * f_road + 0.12 * f_rain15d + 0.10 * f_twi,
        ),
        1,
    )

    # Flood factor contributions (0..100 normalized)
    f_hand = min(100.0, max(0.0, (10.0 - static["hand_m"]) / 9.5) * 100.0)
    f_sar = min(100.0, dyn["sar_water_fraction"] * 125.0)
    f_upstream = min(100.0, (dyn["upstream_rain_mm"] / 300.0) * 100.0)
    f_flow = min(100.0, (static["flow_accumulation"] / 3800.0) * 100.0)
    f_river = min(100.0, max(0.0, (4500.0 - static["dist_to_river_m"]) / 4500.0) * 100.0)

    flood_score = round(
        min(
            99.0,
            0.30 * f_hand + 0.28 * f_sar + 0.22 * f_upstream + 0.12 * f_flow + 0.08 * f_river,
        ),
        1,
    )

    if corridor.primary_hazard == "landslide":
        combined_score = round(max(landslide_score, 0.78 * landslide_score + 0.22 * flood_score), 1)
    elif corridor.primary_hazard == "flood":
        combined_score = round(max(flood_score, 0.78 * flood_score + 0.22 * landslide_score), 1)
    else:
        combined_score = round(max(landslide_score, flood_score), 1)

    if combined_score >= 70.0:
        tier = "HIGH_RISK"
    elif combined_score >= 45.0:
        tier = "CAUTION"
    else:
        tier = "SAFE"

    landslide_drivers = [
        {"factor": "72h Cumulative Rain", "detail": f"{dyn['rain_72h_mm']:.0f} mm", "impact": round(f_rain72, 1)},
        {"factor": "Steep Slope Angle", "detail": f"{static['slope_deg']:.1f} deg", "impact": round(f_slope, 1)},
        {"factor": "Highway Road-Cut Proximity", "detail": f"{static['dist_to_road_m']:.0f} m to {static['highway_name']}", "impact": round(f_road, 1)},
        {"factor": "15d Soil Saturation (TWI)", "detail": f"{dyn['rain_15d_mm']:.0f} mm / TWI {static['twi']:.1f}", "impact": round(0.5 * (f_rain15d + f_twi), 1)},
    ]
    flood_drivers = [
        {"factor": "Low HAND Elevation", "detail": f"{static['hand_m']:.1f} m above drainage", "impact": round(f_hand, 1)},
        {"factor": "Sentinel-1 SAR Flood Mask", "detail": f"{dyn['sar_water_fraction']*100:.0f}% cell inundation", "impact": round(f_sar, 1)},
        {"factor": "Upstream Basin Rain", "detail": f"{dyn['upstream_rain_mm']:.0f} mm", "impact": round(f_upstream, 1)},
        {"factor": "Drainage Flow Accumulation", "detail": f"{static['flow_accumulation']:.0f} units", "impact": round(f_flow, 1)},
    ]

    pool = landslide_drivers if landslide_score >= flood_score else flood_drivers
    top_drivers = sorted(pool, key=lambda d: d["impact"], reverse=True)[:3]

    return {
        "landslide_score": landslide_score,
        "flood_score": flood_score,
        "combined_score": combined_score,
        "risk_tier": tier,
        "top_drivers": top_drivers,
    }


def _build_snapshots_for_zone(
    corridor: CorridorSpec,
    h3_index: str,
    static: Dict[str, Any],
    base_time: datetime,
) -> List[Dict[str, Any]]:
    hotspot = static["_hotspot"]
    n_dyn = _deterministic_noise(h3_index, "dyn")
    snapshots: List[Dict[str, Any]] = []

    for offset in TIME_OFFSETS_HOURS:
        wave = _time_wave_multiplier(offset)
        intensity = min(1.35, (0.35 + 0.65 * hotspot + 0.14 * (n_dyn - 0.5)) * wave)

        if corridor.primary_hazard == "landslide":
            rain_72h = round(max(12.0, 235.0 * intensity), 1)
            rain_24h = round(rain_72h * 0.44, 1)
            rain_3h = round(rain_24h * 0.24, 1)
            rain_1h = round(rain_3h * 0.45, 1)
            rain_7d = round(rain_72h * 1.65 + 45.0, 1)
            rain_15d = round(rain_7d * 1.48 + 70.0, 1)
            upstream_rain = round(rain_72h * 0.85, 1)
            sar_water = round(max(0.0, min(0.35, 0.04 + 0.14 * intensity * (1.0 if static["dist_to_river_m"] < 700 else 0.2))), 3)
        else:
            rain_72h = round(max(15.0, 195.0 * intensity), 1)
            rain_24h = round(rain_72h * 0.42, 1)
            rain_3h = round(rain_24h * 0.22, 1)
            rain_1h = round(rain_3h * 0.40, 1)
            rain_7d = round(rain_72h * 1.72 + 55.0, 1)
            rain_15d = round(rain_7d * 1.52 + 85.0, 1)
            upstream_rain = round(max(35.0, 255.0 * intensity), 1)
            low_hand_factor = max(0.08, min(1.0, (5.5 - static["hand_m"]) / 5.0))
            sar_water = round(max(0.02, min(0.92, 0.10 + 0.72 * intensity * low_hand_factor)), 3)

        api_index = round(rain_24h * 0.55 + rain_7d * 0.18 + rain_15d * 0.07, 1)
        sar_coherence_drop = round(min(0.95, 0.15 + 0.55 * intensity), 3)
        sar_occluded = not static["data_quality_ok"]

        dyn = {
            "observed_at": (base_time + timedelta(hours=offset)).isoformat(),
            "time_offset_hours": offset,
            "rain_1h_mm": rain_1h,
            "rain_3h_mm": rain_3h,
            "rain_24h_mm": rain_24h,
            "rain_72h_mm": rain_72h,
            "rain_7d_mm": rain_7d,
            "rain_15d_mm": rain_15d,
            "api_index": api_index,
            "upstream_rain_mm": upstream_rain,
            "sar_water_fraction": sar_water,
            "sar_coherence_drop": sar_coherence_drop,
            "sar_occluded": sar_occluded,
        }
        scored = _compute_drivers_and_scores(corridor, static, dyn)
        dyn.update(scored)
        snapshots.append(dyn)

    return snapshots


def generate_corridor_cells(corridor: CorridorSpec) -> List[str]:
    """Generate unique sorted H3 cell IDs covering the corridor waypoints."""
    cells = set()
    for wp in corridor.waypoints:
        center = h3.latlng_to_cell(wp.lat, wp.lon, corridor.h3_resolution)
        cells.update(h3.grid_disk(center, corridor.k_ring))
    return sorted(cells)


def build_pilot_dataset(
    corridors: Optional[Iterable[CorridorSpec]] = None,
    dem_path: Optional[Path] = None,
    reference_time: Optional[datetime] = None,
) -> Dict[str, Any]:
    """Build the complete Phase 1 static H3 + DEM and time-series pilot dataset."""
    selected = list(corridors) if corridors is not None else list(PILOT_CORRIDORS.values())
    base_time = reference_time or datetime(2026, 7, 15, 6, 0, 0, tzinfo=timezone.utc)

    corridor_records: List[Dict[str, Any]] = []
    zone_records: List[Dict[str, Any]] = []
    seen_cells = set()

    for corridor in selected:
        cell_ids = [c for c in generate_corridor_cells(corridor) if c not in seen_cells]
        seen_cells.update(cell_ids)

        cell_coords = [h3.cell_to_latlng(c) for c in cell_ids]
        real_dem_list = (
            _compute_real_dem_features_for_cells(cell_coords)
            if dem_path is None
            else None
        )
        corridor_min_elev = (
            min(item[0] for item in real_dem_list) if real_dem_list else None
        )

        lons: List[float] = []
        lats: List[float] = []

        for idx, h3_index in enumerate(cell_ids):
            c_lat, c_lon = cell_coords[idx]
            boundary = h3.cell_to_boundary(h3_index)
            ring = [[round(lng, 6), round(lat, 6)] for lat, lng in boundary]
            ring.append(ring[0])

            lons.append(c_lon)
            lats.append(c_lat)

            real_dem_stats = real_dem_list[idx] if real_dem_list else None
            static = _synthesize_static_features(
                corridor,
                h3_index,
                c_lat,
                c_lon,
                dem_path=dem_path,
                real_dem_stats=real_dem_stats,
                corridor_base_elev=corridor_min_elev,
            )
            snapshots = _build_snapshots_for_zone(corridor, h3_index, static, base_time)
            static.pop("_hotspot", None)

            zone_records.append(
                {
                    "h3_index": h3_index,
                    "corridor_id": corridor.id,
                    "resolution": corridor.h3_resolution,
                    "centroid_lon": round(c_lon, 6),
                    "centroid_lat": round(c_lat, 6),
                    "polygon": ring,
                    **static,
                    "snapshots": snapshots,
                }
            )

        bbox = [
            round(min(lons) - 0.04, 5),
            round(min(lats) - 0.04, 5),
            round(max(lons) + 0.04, 5),
            round(max(lats) + 0.04, 5),
        ]
        corridor_records.append(
            {
                "id": corridor.id,
                "name": corridor.name,
                "state_region": corridor.state_region,
                "primary_hazard": corridor.primary_hazard,
                "center_lon": corridor.center_lon,
                "center_lat": corridor.center_lat,
                "zoom": corridor.zoom,
                "bbox": bbox,
                "description": corridor.description,
                "road_polyline": [list(pt) for pt in corridor.road_polyline],
                "river_polyline": [list(pt) for pt in corridor.river_polyline],
                "fault_polyline": [list(pt) for pt in corridor.fault_polyline],
            }
        )

    return {
        "schema_version": "1.0.0",
        "generated_at": datetime.now(timezone.utc).isoformat(),
        "time_offsets_hours": list(TIME_OFFSETS_HOURS),
        "corridors": corridor_records,
        "zones": zone_records,
    }


def to_geojson_feature_collection(dataset: Dict[str, Any], time_offset_hours: int = 0) -> Dict[str, Any]:
    """Convert the pilot dataset at a given time offset into a GeoJSON FeatureCollection."""
    features: List[Dict[str, Any]] = []
    for zone in dataset["zones"]:
        snap = next(
            (s for s in zone["snapshots"] if s["time_offset_hours"] == time_offset_hours),
            zone["snapshots"][0],
        )
        props = {
            "h3_index": zone["h3_index"],
            "corridor_id": zone["corridor_id"],
            "locality_name": zone["locality_name"],
            "highway_name": zone["highway_name"],
            "elevation_m": zone["elevation_m"],
            "slope_deg": zone["slope_deg"],
            "hand_m": zone["hand_m"],
            "twi": zone["twi"],
            "rain_72h_mm": snap["rain_72h_mm"],
            "sar_water_fraction": snap["sar_water_fraction"],
            "landslide_score": snap["landslide_score"],
            "flood_score": snap["flood_score"],
            "combined_score": snap["combined_score"],
            "risk_tier": snap["risk_tier"],
            "exposed_bridges": zone["exposed_bridges"],
            "exposed_clinics": zone["exposed_clinics"],
            "exposed_hwy_km": zone["exposed_hwy_km"],
        }
        features.append(
            {
                "type": "Feature",
                "id": zone["h3_index"],
                "properties": props,
                "geometry": {
                    "type": "Polygon",
                    "coordinates": [zone["polygon"]],
                },
            }
        )
    return {"type": "FeatureCollection", "features": features}
