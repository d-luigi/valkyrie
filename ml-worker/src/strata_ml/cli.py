"""CLI entrypoint for STRATA Python H3 + DEM pipeline, ML training, and PostGIS loader."""

from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
from typing import Any, Dict, Optional

from strata_ml.sar_unet import train_and_evaluate_sar_unet
from strata_ml.stac_watcher import query_latest_sentinel_passes
from strata_ml.tabular_risk import (
    score_dataset_with_trained_models,
    train_and_evaluate_tabular_models,
)
from strata_ml.terrain import build_pilot_dataset, to_geojson_feature_collection


def _write_json(path: Path, payload: Any) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    with path.open("w", encoding="utf-8") as fh:
        json.dump(payload, fh, indent=2)


def _load_into_postgis(dataset: Dict[str, Any], database_url: str) -> None:
    try:
        import psycopg
    except ImportError as exc:
        raise RuntimeError(
            "psycopg is required for load-postgis. Install with: pip install '.[db]'"
        ) from exc

    with psycopg.connect(database_url) as conn:
        with conn.cursor() as cur:
            for c in dataset["corridors"]:
                cur.execute(
                    """
                    INSERT INTO corridors (
                        id, name, state_region, primary_hazard,
                        center_lon, center_lat, zoom, bbox, description
                    )
                    VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s)
                    ON CONFLICT (id) DO UPDATE SET
                        name = EXCLUDED.name,
                        state_region = EXCLUDED.state_region,
                        primary_hazard = EXCLUDED.primary_hazard,
                        center_lon = EXCLUDED.center_lon,
                        center_lat = EXCLUDED.center_lat,
                        zoom = EXCLUDED.zoom,
                        bbox = EXCLUDED.bbox,
                        description = EXCLUDED.description
                    """,
                    (
                        c["id"],
                        c["name"],
                        c["state_region"],
                        c["primary_hazard"],
                        c["center_lon"],
                        c["center_lat"],
                        c["zoom"],
                        c["bbox"],
                        c["description"],
                    ),
                )

            for z in dataset["zones"]:
                geojson_poly = json.dumps({"type": "Polygon", "coordinates": [z["polygon"]]})
                cur.execute(
                    """
                    INSERT INTO h3_zones (
                        h3_index, corridor_id, resolution, centroid_lon, centroid_lat,
                        geom, geom_3857,
                        elevation_m, slope_deg, max_slope_deg, aspect_deg, curvature,
                        twi, dist_to_road_m, dist_to_fault_m, ndvi,
                        hand_m, flow_accumulation, drainage_density, dist_to_river_m,
                        exposed_bridges, exposed_clinics, exposed_hwy_km,
                        highway_name, locality_name, data_quality_ok
                    )
                    VALUES (
                        %s, %s, %s, %s, %s,
                        ST_SetSRID(ST_GeomFromGeoJSON(%s), 4326),
                        ST_Transform(ST_SetSRID(ST_GeomFromGeoJSON(%s), 4326), 3857),
                        %s, %s, %s, %s, %s,
                        %s, %s, %s, %s,
                        %s, %s, %s, %s,
                        %s, %s, %s,
                        %s, %s, %s
                    )
                    ON CONFLICT (h3_index) DO UPDATE SET
                        slope_deg = EXCLUDED.slope_deg,
                        hand_m = EXCLUDED.hand_m,
                        data_quality_ok = EXCLUDED.data_quality_ok,
                        updated_at = NOW()
                    """,
                    (
                        z["h3_index"],
                        z["corridor_id"],
                        z["resolution"],
                        z["centroid_lon"],
                        z["centroid_lat"],
                        geojson_poly,
                        geojson_poly,
                        z["elevation_m"],
                        z["slope_deg"],
                        z["max_slope_deg"],
                        z["aspect_deg"],
                        z["curvature"],
                        z["twi"],
                        z["dist_to_road_m"],
                        z["dist_to_fault_m"],
                        z["ndvi"],
                        z["hand_m"],
                        z["flow_accumulation"],
                        z["drainage_density"],
                        z["dist_to_river_m"],
                        z["exposed_bridges"],
                        z["exposed_clinics"],
                        z["exposed_hwy_km"],
                        z["highway_name"],
                        z["locality_name"],
                        z["data_quality_ok"],
                    ),
                )

                for snap in z["snapshots"]:
                    cur.execute(
                        """
                        INSERT INTO zone_risk_snapshots (
                            observed_at, time_offset_hours, h3_index,
                            rain_1h_mm, rain_3h_mm, rain_24h_mm, rain_72h_mm,
                            rain_7d_mm, rain_15d_mm, api_index, upstream_rain_mm,
                            sar_water_fraction, sar_coherence_drop, sar_occluded,
                            landslide_score, flood_score, combined_score,
                            risk_tier, top_drivers_json
                        )
                        VALUES (
                            %s, %s, %s,
                            %s, %s, %s, %s,
                            %s, %s, %s, %s,
                            %s, %s, %s,
                            %s, %s, %s,
                            %s, %s::jsonb
                        )
                        ON CONFLICT (h3_index, time_offset_hours, observed_at) DO UPDATE SET
                            landslide_score = EXCLUDED.landslide_score,
                            flood_score = EXCLUDED.flood_score,
                            combined_score = EXCLUDED.combined_score,
                            risk_tier = EXCLUDED.risk_tier,
                            top_drivers_json = EXCLUDED.top_drivers_json
                        """,
                        (
                            snap["observed_at"],
                            snap["time_offset_hours"],
                            z["h3_index"],
                            snap["rain_1h_mm"],
                            snap["rain_3h_mm"],
                            snap["rain_24h_mm"],
                            snap["rain_72h_mm"],
                            snap["rain_7d_mm"],
                            snap["rain_15d_mm"],
                            snap["api_index"],
                            snap["upstream_rain_mm"],
                            snap["sar_water_fraction"],
                            snap["sar_coherence_drop"],
                            snap["sar_occluded"],
                            snap["landslide_score"],
                            snap["flood_score"],
                            snap["combined_score"],
                            snap["risk_tier"],
                            json.dumps(snap["top_drivers"]),
                        ),
                    )
        conn.commit()


def main(argv: Optional[list[str]] = None) -> int:
    parser = argparse.ArgumentParser(prog="strata-ml")
    sub = parser.add_subparsers(dest="command", required=True)

    p_build = sub.add_parser("build-pilot", help="Generate 8-state NER H3 + DEM dataset")
    p_build.add_argument("--out", default="../data/seed/corridors_h3.json")
    p_build.add_argument("--geojson", default=None)
    p_build.add_argument("--dem", default=None)
    p_build.add_argument("--models-dir", default="../data/models")

    p_train = sub.add_parser("train-all", help="Train LightGBM, XGBoost, and PyTorch SARUNet models")
    p_train.add_argument("--models-dir", default="../data/models")
    p_train.add_argument("--epochs", type=int, default=14)

    p_load = sub.add_parser("load-postgis", help="Load H3 dataset JSON into PostGIS")
    p_load.add_argument("--in", dest="input_path", required=True)
    p_load.add_argument("--database-url", default=os.environ.get("DATABASE_URL", ""))

    args = parser.parse_args(argv)

    if args.command == "train-all":
        models_dir = Path(args.models_dir).resolve()
        dataset = build_pilot_dataset()
        tab_metrics = train_and_evaluate_tabular_models(dataset, models_dir)
        sar_metrics = train_and_evaluate_sar_unet(models_dir, epochs=args.epochs)
        stac_passes = query_latest_sentinel_passes(limit=5)
        _write_json(models_dir / "stac_passes.json", {"passes": stac_passes})
        print(
            f"Trained LightGBM (ROC-AUC={tab_metrics['landslide_lightgbm']['roc_auc']}), "
            f"XGBoost (ROC-AUC={tab_metrics['flood_xgboost']['roc_auc']}), "
            f"SARUNet (Flood IoU={sar_metrics['held_out_flood']['iou']}, Scar IoU={sar_metrics['held_out_landslide_scar']['iou']})"
        )
        return 0

    if args.command == "build-pilot":
        dem_path = Path(args.dem) if args.dem else None
        models_dir = Path(args.models_dir).resolve()
        dataset = build_pilot_dataset(dem_path=dem_path)
        dataset = score_dataset_with_trained_models(dataset, models_dir)
        out_path = Path(args.out).resolve()
        _write_json(out_path, dataset)
        geojson_path = Path(args.geojson).resolve() if args.geojson else out_path.with_suffix(".geojson")
        _write_json(geojson_path, to_geojson_feature_collection(dataset, time_offset_hours=0))
        print(
            f"Generated {len(dataset['zones'])} H3 cells across "
            f"{len(dataset['corridors'])} NER corridors -> {out_path}"
        )
        return 0

    if args.command == "load-postgis":
        if not args.database_url:
            raise SystemExit("DATABASE_URL must be provided via --database-url or env")
        with Path(args.input_path).open("r", encoding="utf-8") as fh:
            dataset = json.load(fh)
        _load_into_postgis(dataset, args.database_url)
        print(f"Loaded {len(dataset['zones'])} H3 zones into PostGIS")
        return 0

    return 1


if __name__ == "__main__":
    raise SystemExit(main())
