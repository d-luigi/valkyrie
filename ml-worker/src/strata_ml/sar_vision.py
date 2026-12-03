"""Sentinel-1 SAR floodwater & landslide scar segmentation scaffolds + evaluation metrics."""

from __future__ import annotations

from dataclasses import dataclass
from typing import Dict

import numpy as np


@dataclass(frozen=True)
class SegmentationMetrics:
    precision: float
    recall: float
    f1_score: float
    iou: float
    dice: float


def compute_segmentation_metrics(pred_mask: np.ndarray, true_mask: np.ndarray) -> SegmentationMetrics:
    """Compute Precision, Recall, F1, IoU, and Dice on binary segmentation masks."""
    pred = np.asarray(pred_mask, dtype=bool)
    true = np.asarray(true_mask, dtype=bool)
    if pred.shape != true.shape:
        raise ValueError(f"Mask shape mismatch: {pred.shape} vs {true.shape}")

    tp = int(np.logical_and(pred, true).sum())
    fp = int(np.logical_and(pred, ~true).sum())
    fn = int(np.logical_and(~pred, true).sum())

    precision = tp / (tp + fp) if (tp + fp) > 0 else 0.0
    recall = tp / (tp + fn) if (tp + fn) > 0 else 0.0
    f1 = (2.0 * precision * recall / (precision + recall)) if (precision + recall) > 0 else 0.0
    union = tp + fp + fn
    iou = tp / union if union > 0 else 1.0
    dice = (2.0 * tp / (2 * tp + fp + fn)) if (2 * tp + fp + fn) > 0 else 1.0

    return SegmentationMetrics(
        precision=round(precision, 4),
        recall=round(recall, 4),
        f1_score=round(f1, 4),
        iou=round(iou, 4),
        dice=round(dice, 4),
    )


def detect_sar_floodwater_baseline(
    vv_backscatter_db: np.ndarray,
    hand_m: np.ndarray,
    vv_threshold_db: float = -15.5,
    max_hand_m: float = 8.0,
) -> np.ndarray:
    """Physics-constrained SAR water threshold baseline (smooth open water has low VV + low HAND)."""
    vv = np.asarray(vv_backscatter_db, dtype=np.float64)
    hand = np.asarray(hand_m, dtype=np.float64)
    if vv.shape != hand.shape:
        raise ValueError(f"Array shape mismatch: {vv.shape} vs {hand.shape}")
    return (vv <= vv_threshold_db) & (hand <= max_hand_m)


def detect_sar_coherence_scar_baseline(
    pre_coherence: np.ndarray,
    post_coherence: np.ndarray,
    slope_deg: np.ndarray,
    min_coherence_drop: float = 0.35,
    min_slope_deg: float = 18.0,
) -> np.ndarray:
    """Detect candidate landslide disturbance where interferometric coherence drops on steep slopes."""
    drop = np.asarray(pre_coherence, dtype=np.float64) - np.asarray(post_coherence, dtype=np.float64)
    slope = np.asarray(slope_deg, dtype=np.float64)
    return (drop >= min_coherence_drop) & (slope >= min_slope_deg)


def summary_dict(metrics: SegmentationMetrics) -> Dict[str, float]:
    return {
        "precision": metrics.precision,
        "recall": metrics.recall,
        "f1_score": metrics.f1_score,
        "iou": metrics.iou,
        "dice": metrics.dice,
    }
