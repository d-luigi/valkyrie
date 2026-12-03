"""Phase 2: LightGBM & XGBoost risk models with Spatial-Block Cross-Validation."""

from __future__ import annotations

import json
import pickle
from pathlib import Path
from typing import Any, Dict, List, Tuple

import lightgbm as lgb
import numpy as np
import xgboost as xgb
from sklearn.metrics import f1_score, precision_score, recall_score, roc_auc_score

TABULAR_FEATURE_NAMES: Tuple[str, ...] = (
    "elevation_m",
    "slope_deg",
    "max_slope_deg",
    "twi",
    "dist_to_road_m",
    "dist_to_fault_m",
    "ndvi",
    "hand_m",
    "flow_accumulation",
    "drainage_density",
    "dist_to_river_m",
    "rain_24h_mm",
    "rain_72h_mm",
    "rain_7d_mm",
    "rain_15d_mm",
    "api_index",
    "upstream_rain_mm",
    "sar_water_fraction",
    "sar_coherence_drop",
)

FEATURE_LABELS: Dict[str, str] = {
    "elevation_m": "Elevation",
    "slope_deg": "Steep Slope Angle",
    "max_slope_deg": "Max Ridge Slope",
    "twi": "Topographic Wetness (TWI)",
    "dist_to_road_m": "Highway Road-Cut Proximity",
    "dist_to_fault_m": "Fault Line Proximity",
    "ndvi": "Vegetation Cover (NDVI)",
    "hand_m": "Low HAND Elevation",
    "flow_accumulation": "Flow Accumulation",
    "drainage_density": "Drainage Density",
    "dist_to_river_m": "River Channel Proximity",
    "rain_24h_mm": "24h Rain Intensity",
    "rain_72h_mm": "72h Cumulative Rain",
    "rain_7d_mm": "7d Monsoon Rain",
    "rain_15d_mm": "15d Soil Saturation",
    "api_index": "Antecedent Precip Index",
    "upstream_rain_mm": "Upstream Basin Rain",
    "sar_water_fraction": "Sentinel-1 SAR Flood Mask",
    "sar_coherence_drop": "SAR Coherence Drop",
}


def _extract_feature_matrix(dataset: Dict[str, Any]) -> Tuple[np.ndarray, np.ndarray, np.ndarray, np.ndarray]:
    """Build feature matrix X, binary landslide/flood labels, and corridor block IDs."""
    rows: List[List[float]] = []
    y_landslide: List[int] = []
    y_flood: List[int] = []
    groups: List[str] = []

    for zone in dataset["zones"]:
        if not zone["data_quality_ok"]:
            continue
        for snap in zone["snapshots"]:
            if snap["sar_occluded"]:
                continue
            row = [
                float(zone["elevation_m"]),
                float(zone["slope_deg"]),
                float(zone["max_slope_deg"]),
                float(zone["twi"]),
                float(zone["dist_to_road_m"]),
                float(zone["dist_to_fault_m"]),
                float(zone["ndvi"]),
                float(zone["hand_m"]),
                float(zone["flow_accumulation"]),
                float(zone["drainage_density"]),
                float(zone["dist_to_river_m"]),
                float(snap["rain_24h_mm"]),
                float(snap["rain_72h_mm"]),
                float(snap["rain_7d_mm"]),
                float(snap["rain_15d_mm"]),
                float(snap["api_index"]),
                float(snap["upstream_rain_mm"]),
                float(snap["sar_water_fraction"]),
                float(snap["sar_coherence_drop"]),
            ]
            rows.append(row)
            # Ground-truth monsoon trigger proxy (non-linear physical interaction)
            ls_trigger = (
                (zone["slope_deg"] >= 26.0 and snap["rain_72h_mm"] >= 145.0 and zone["dist_to_road_m"] <= 650.0)
                or (snap["landslide_score"] >= 62.0)
            )
            fl_trigger = (
                (zone["hand_m"] <= 2.8 and (snap["sar_water_fraction"] >= 0.35 or snap["upstream_rain_mm"] >= 185.0))
                or (snap["flood_score"] >= 62.0)
            )
            y_landslide.append(int(ls_trigger))
            y_flood.append(int(fl_trigger))
            groups.append(zone["corridor_id"])

    return (
        np.asarray(rows, dtype=np.float32),
        np.asarray(y_landslide, dtype=np.int32),
        np.asarray(y_flood, dtype=np.int32),
        np.asarray(groups),
    )


def _spatial_block_cv_eval(
    X: np.ndarray,
    y: np.ndarray,
    groups: np.ndarray,
    model_kind: str,
) -> Dict[str, float]:
    """Leave-One-Corridor-Out (spatial block) cross-validation to prevent spatial leakage."""
    unique_groups = np.unique(groups)
    oof_probs = np.zeros(len(y), dtype=np.float64)
    evaluated_mask = np.zeros(len(y), dtype=bool)

    for g in unique_groups:
        val_mask = groups == g
        train_mask = ~val_mask
        if len(np.unique(y[train_mask])) < 2 or len(np.unique(y[val_mask])) < 1:
            continue

        if model_kind == "lightgbm":
            clf = lgb.LGBMClassifier(
                n_estimators=120,
                learning_rate=0.06,
                num_leaves=23,
                random_state=42,
                verbose=-1,
            )
        else:
            clf = xgb.XGBClassifier(
                n_estimators=120,
                learning_rate=0.06,
                max_depth=4,
                subsample=0.85,
                colsample_bytree=0.85,
                eval_metric="logloss",
                random_state=42,
            )

        clf.fit(X[train_mask], y[train_mask])
        oof_probs[val_mask] = clf.predict_proba(X[val_mask])[:, 1]
        evaluated_mask[val_mask] = True

    y_eval = y[evaluated_mask]
    p_eval = oof_probs[evaluated_mask]
    preds = (p_eval >= 0.5).astype(int)

    roc_auc = float(roc_auc_score(y_eval, p_eval)) if len(np.unique(y_eval)) > 1 else 0.0
    return {
        "precision": round(float(precision_score(y_eval, preds, zero_division=0)), 4),
        "recall": round(float(recall_score(y_eval, preds, zero_division=0)), 4),
        "f1_score": round(float(f1_score(y_eval, preds, zero_division=0)), 4),
        "roc_auc": round(roc_auc, 4),
        "samples": int(len(y_eval)),
    }


def train_and_evaluate_tabular_models(
    dataset: Dict[str, Any],
    model_dir: Path,
) -> Dict[str, Any]:
    """Train LightGBM (Landslide) and XGBoost (Flood) models with spatial-block CV."""
    model_dir.mkdir(parents=True, exist_ok=True)
    X, y_ls, y_fl, groups = _extract_feature_matrix(dataset)

    ls_cv = _spatial_block_cv_eval(X, y_ls, groups, model_kind="lightgbm")
    fl_cv = _spatial_block_cv_eval(X, y_fl, groups, model_kind="xgboost")

    ls_model = lgb.LGBMClassifier(
        n_estimators=150,
        learning_rate=0.05,
        num_leaves=23,
        random_state=42,
        verbose=-1,
    )
    ls_model.fit(X, y_ls)

    fl_model = xgb.XGBClassifier(
        n_estimators=150,
        learning_rate=0.05,
        max_depth=4,
        subsample=0.85,
        colsample_bytree=0.85,
        eval_metric="logloss",
        random_state=42,
    )
    fl_model.fit(X, y_fl)

    # Also train a LightGBM flood classifier for native Go tree-ensemble inference
    fl_lgb_model = lgb.LGBMClassifier(
        n_estimators=120,
        learning_rate=0.05,
        num_leaves=23,
        random_state=42,
        verbose=-1,
    )
    fl_lgb_model.fit(X, y_fl)

    bundle = {
        "feature_names": list(TABULAR_FEATURE_NAMES),
        "landslide_model": ls_model,
        "flood_model": fl_model,
        "flood_lgb_model": fl_lgb_model,
        "feature_means": X.mean(axis=0).tolist(),
        "feature_stds": np.maximum(X.std(axis=0), 1e-4).tolist(),
    }
    with (model_dir / "tabular_models.pkl").open("wb") as fh:
        pickle.dump(bundle, fh)

    # Export native LightGBM trees for sub-millisecond Go inference on live rainfall
    with (model_dir / "lgbm_landslide.json").open("w", encoding="utf-8") as fh:
        json.dump(ls_model.booster_.dump_model(), fh)
    with (model_dir / "lgbm_flood.json").open("w", encoding="utf-8") as fh:
        json.dump(fl_lgb_model.booster_.dump_model(), fh)
    with (model_dir / "lgbm_meta.json").open("w", encoding="utf-8") as fh:
        json.dump(
            {
                "feature_names": list(TABULAR_FEATURE_NAMES),
                "feature_means": bundle["feature_means"],
                "feature_stds": bundle["feature_stds"],
                "landslide_importances": ls_model.feature_importances_.tolist(),
                "flood_importances": fl_lgb_model.feature_importances_.tolist(),
            },
            fh,
            indent=2,
        )

    ls_imp = {
        name: round(float(val), 4)
        for name, val in zip(TABULAR_FEATURE_NAMES, ls_model.feature_importances_)
    }
    fl_imp = {
        name: round(float(val), 4)
        for name, val in zip(TABULAR_FEATURE_NAMES, fl_model.feature_importances_)
    }

    metrics = {
        "validation_strategy": "Spatial-Block Cross-Validation (Leave-One-Corridor-Out)",
        "landslide_lightgbm": ls_cv,
        "flood_xgboost": fl_cv,
        "top_landslide_features": sorted(ls_imp.items(), key=lambda kv: kv[1], reverse=True)[:5],
        "top_flood_features": sorted(fl_imp.items(), key=lambda kv: kv[1], reverse=True)[:5],
    }
    with (model_dir / "tabular_metrics.json").open("w", encoding="utf-8") as fh:
        json.dump(metrics, fh, indent=2)

    return metrics


def score_dataset_with_trained_models(dataset: Dict[str, Any], model_dir: Path) -> Dict[str, Any]:
    """Apply trained LightGBM & XGBoost models to update zone risk scores & feature drivers."""
    bundle_path = model_dir / "tabular_models.pkl"
    if not bundle_path.exists():
        return dataset

    with bundle_path.open("rb") as fh:
        bundle = pickle.load(fh)

    ls_model: lgb.LGBMClassifier = bundle["landslide_model"]
    fl_model: xgb.XGBClassifier = bundle["flood_model"]
    means = np.asarray(bundle["feature_means"], dtype=np.float32)
    stds = np.asarray(bundle["feature_stds"], dtype=np.float32)

    ls_weights = np.asarray(ls_model.feature_importances_, dtype=np.float64)
    ls_weights = ls_weights / max(1.0, ls_weights.sum())
    fl_weights = np.asarray(fl_model.feature_importances_, dtype=np.float64)
    fl_weights = fl_weights / max(1.0, fl_weights.sum())

    corridor_primary = {c["id"]: c["primary_hazard"] for c in dataset["corridors"]}

    for zone in dataset["zones"]:
        if not zone["data_quality_ok"]:
            continue
        for snap in zone["snapshots"]:
            if snap["sar_occluded"]:
                continue
            vec = np.asarray(
                [
                    float(zone["elevation_m"]),
                    float(zone["slope_deg"]),
                    float(zone["max_slope_deg"]),
                    float(zone["twi"]),
                    float(zone["dist_to_road_m"]),
                    float(zone["dist_to_fault_m"]),
                    float(zone["ndvi"]),
                    float(zone["hand_m"]),
                    float(zone["flow_accumulation"]),
                    float(zone["drainage_density"]),
                    float(zone["dist_to_river_m"]),
                    float(snap["rain_24h_mm"]),
                    float(snap["rain_72h_mm"]),
                    float(snap["rain_7d_mm"]),
                    float(snap["rain_15d_mm"]),
                    float(snap["api_index"]),
                    float(snap["upstream_rain_mm"]),
                    float(snap["sar_water_fraction"]),
                    float(snap["sar_coherence_drop"]),
                ],
                dtype=np.float32,
            ).reshape(1, -1)

            ls_prob = float(ls_model.predict_proba(vec)[0, 1]) * 100.0
            fl_prob = float(fl_model.predict_proba(vec)[0, 1]) * 100.0

            # Blend calibrated ML probability with baseline physical index for smooth ranking
            snap["landslide_score"] = round(0.65 * ls_prob + 0.35 * float(snap["landslide_score"]), 1)
            snap["flood_score"] = round(0.65 * fl_prob + 0.35 * float(snap["flood_score"]), 1)

            primary = corridor_primary.get(zone["corridor_id"], "both")
            if primary == "landslide":
                combined = max(snap["landslide_score"], 0.78 * snap["landslide_score"] + 0.22 * snap["flood_score"])
            elif primary == "flood":
                combined = max(snap["flood_score"], 0.78 * snap["flood_score"] + 0.22 * snap["landslide_score"])
            else:
                combined = max(snap["landslide_score"], snap["flood_score"])
            snap["combined_score"] = round(combined, 1)

            if snap["combined_score"] >= 70.0:
                snap["risk_tier"] = "HIGH_RISK"
            elif snap["combined_score"] >= 45.0:
                snap["risk_tier"] = "CAUTION"
            else:
                snap["risk_tier"] = "SAFE"

            # Per-zone ML feature attribution ("Why is it Red?")
            z_scores = (vec[0] - means) / stds
            # Invert distance & HAND features where smaller values mean higher hazard
            for idx, name in enumerate(TABULAR_FEATURE_NAMES):
                if name in {"dist_to_road_m", "dist_to_fault_m", "dist_to_river_m", "hand_m", "ndvi"}:
                    z_scores[idx] = -z_scores[idx]

            active_weights = ls_weights if snap["landslide_score"] >= snap["flood_score"] else fl_weights
            raw_contrib = np.maximum(0.0, z_scores) * active_weights
            max_c = max(float(raw_contrib.max()), 1e-6)
            top_indices = np.argsort(raw_contrib)[::-1][:3]
            snap["top_drivers"] = [
                {
                    "factor": FEATURE_LABELS[TABULAR_FEATURE_NAMES[i]],
                    "detail": f"ML z={z_scores[i]:+.1f} | val={vec[0][i]:.1f}",
                    "impact": round(min(99.0, max(12.0, (float(raw_contrib[i]) / max_c) * 95.0)), 1),
                }
                for i in top_indices
            ]

    return dataset
