"""Unit & ML training/evaluation tests for STRATA (Phases 1-4)."""

import h3
import numpy as np

from strata_ml.sar_unet import train_and_evaluate_sar_unet
from strata_ml.sar_vision import (
    compute_segmentation_metrics,
    detect_sar_coherence_scar_baseline,
    detect_sar_floodwater_baseline,
)
from strata_ml.tabular_risk import score_dataset_with_trained_models, train_and_evaluate_tabular_models
from strata_ml.terrain import TIME_OFFSETS_HOURS, build_pilot_dataset, to_geojson_feature_collection


def test_build_ner_8state_dataset_integrity():
    ds = build_pilot_dataset()
    assert len(ds["corridors"]) == 8
    assert len(ds["zones"]) > 300

    nh10_zones = [z for z in ds["zones"] if z["corridor_id"] == "nh10-sikkim"]
    assam_zones = [z for z in ds["zones"] if z["corridor_id"] == "assam-kaziranga-subbasin"]
    assert len(nh10_zones) > 40
    assert len(assam_zones) > 40

    for zone in ds["zones"]:
        assert h3.is_valid_cell(zone["h3_index"])
        ring = zone["polygon"]
        assert len(ring) == 7
        assert ring[0] == ring[-1]
        assert len(zone["snapshots"]) == len(TIME_OFFSETS_HOURS)

    avg_sikkim_slope = float(np.mean([z["slope_deg"] for z in nh10_zones]))
    avg_assam_slope = float(np.mean([z["slope_deg"] for z in assam_zones]))
    assert avg_sikkim_slope > avg_assam_slope + 12.0

    avg_sikkim_hand = float(np.mean([z["hand_m"] for z in nh10_zones]))
    avg_assam_hand = float(np.mean([z["hand_m"] for z in assam_zones]))
    assert avg_assam_hand < avg_sikkim_hand

    live_tiers = {
        next(s for s in z["snapshots"] if s["time_offset_hours"] == 0)["risk_tier"]
        for z in ds["zones"]
    }
    assert {"SAFE", "CAUTION", "HIGH_RISK"}.issubset(live_tiers)


def test_geojson_export():
    ds = build_pilot_dataset()
    fc = to_geojson_feature_collection(ds, time_offset_hours=0)
    assert fc["type"] == "FeatureCollection"
    assert len(fc["features"]) == len(ds["zones"])
    sample = fc["features"][0]
    assert sample["geometry"]["type"] == "Polygon"
    assert "risk_tier" in sample["properties"]


def test_sar_vision_baselines_and_metrics():
    vv = np.array([[-18.0, -16.5], [-10.0, -19.0]])
    hand = np.array([[1.2, 12.0], [2.0, 0.8]])
    flood = detect_sar_floodwater_baseline(vv, hand)
    expected = np.array([[True, False], [False, True]])
    assert np.array_equal(flood, expected)

    metrics = compute_segmentation_metrics(flood, expected)
    assert metrics.iou == 1.0
    assert metrics.f1_score == 1.0

    pre_coh = np.array([[0.85, 0.80], [0.40, 0.90]])
    post_coh = np.array([[0.30, 0.72], [0.35, 0.42]])
    slope = np.array([[32.0, 30.0], [28.0, 12.0]])
    scar = detect_sar_coherence_scar_baseline(pre_coh, post_coh, slope)
    assert np.array_equal(scar, np.array([[True, False], [False, False]]))


def test_tabular_lightgbm_xgboost_spatial_cv(tmp_path):
    ds = build_pilot_dataset()
    metrics = train_and_evaluate_tabular_models(ds, tmp_path)
    assert metrics["landslide_lightgbm"]["roc_auc"] >= 0.80
    assert metrics["flood_xgboost"]["roc_auc"] >= 0.80
    assert (tmp_path / "tabular_models.pkl").exists()

    scored = score_dataset_with_trained_models(ds, tmp_path)
    sample_snap = scored["zones"][0]["snapshots"][0]
    assert len(sample_snap["top_drivers"]) == 3


def test_pytorch_sar_unet_training(tmp_path):
    metrics = train_and_evaluate_sar_unet(tmp_path, epochs=8)
    assert (tmp_path / "sar_unet.pt").exists()
    assert metrics["held_out_flood"]["iou"] >= 0.55
    assert metrics["held_out_landslide_scar"]["dice"] >= 0.55
