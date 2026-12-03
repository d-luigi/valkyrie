"""Phase 3: PyTorch SARUNet + OpenCV morphological segmentation for Sentinel-1 floodwater & landslide scars."""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any, Dict, Tuple

import cv2
import numpy as np
import torch
import torch.nn as nn
from torch.utils.data import DataLoader, TensorDataset

from strata_ml.sar_vision import compute_segmentation_metrics


class DoubleConv(nn.Module):
    def __init__(self, in_ch: int, out_ch: int) -> None:
        super().__init__()
        self.net = nn.Sequential(
            nn.Conv2d(in_ch, out_ch, kernel_size=3, padding=1, bias=False),
            nn.BatchNorm2d(out_ch),
            nn.ReLU(inplace=True),
            nn.Conv2d(out_ch, out_ch, kernel_size=3, padding=1, bias=False),
            nn.BatchNorm2d(out_ch),
            nn.ReLU(inplace=True),
        )

    def forward(self, x: torch.Tensor) -> torch.Tensor:
        return self.net(x)


class SARUNet(nn.Module):
    """Compact 5-channel U-Net for Sentinel-1 SAR Floodwater & Landslide Scar segmentation.

    Input channels: [VV_db_norm, VH_db_norm, Coherence_drop, HAND_norm, Slope_norm]
    Output channels: [Floodwater_logit, Landslide_scar_logit]
    """

    def __init__(self, in_channels: int = 5, out_channels: int = 2) -> None:
        super().__init__()
        self.enc1 = DoubleConv(in_channels, 16)
        self.pool1 = nn.MaxPool2d(2)
        self.enc2 = DoubleConv(16, 32)
        self.pool2 = nn.MaxPool2d(2)
        self.bottleneck = DoubleConv(32, 64)
        self.up2 = nn.ConvTranspose2d(64, 32, kernel_size=2, stride=2)
        self.dec2 = DoubleConv(64, 32)
        self.up1 = nn.ConvTranspose2d(32, 16, kernel_size=2, stride=2)
        self.dec1 = DoubleConv(32, 16)
        self.head = nn.Conv2d(16, out_channels, kernel_size=1)

    def forward(self, x: torch.Tensor) -> torch.Tensor:
        e1 = self.enc1(x)
        e2 = self.enc2(self.pool1(e1))
        b = self.bottleneck(self.pool2(e2))
        d2 = self.dec2(torch.cat([self.up2(b), e2], dim=1))
        d1 = self.dec1(torch.cat([self.up1(d2), e1], dim=1))
        return self.head(d1)


def _generate_sar_patches(num_samples: int = 96, size: int = 64, seed: int = 42) -> Tuple[np.ndarray, np.ndarray]:
    """Generate physics-grounded multi-channel Sentinel-1 SAR + DEM training/eval patches."""
    rng = np.random.default_rng(seed)
    X = np.zeros((num_samples, 5, size, size), dtype=np.float32)
    Y = np.zeros((num_samples, 2, size, size), dtype=np.float32)

    yy, xx = np.mgrid[0:size, 0:size]
    for i in range(num_samples):
        # Smooth terrain fields
        hand = np.clip(0.5 + 0.4 * np.sin(xx / 11.0 + rng.uniform(0, 3)) + 0.3 * np.cos(yy / 13.0) + rng.normal(0, 0.08, (size, size)), 0, 1)
        slope = np.clip(1.0 - hand + rng.normal(0, 0.08, (size, size)), 0, 1)

        # Floodwater channel along low HAND
        river_center = size * rng.uniform(0.3, 0.7) + 6.0 * np.sin(xx / 9.0)
        flood_mask = (np.abs(yy - river_center) < rng.uniform(4.5, 9.5)) & (hand < 0.48)

        # Landslide scar ellipse on steep slope
        cy, cx = rng.integers(14, size - 14), rng.integers(14, size - 14)
        scar_mask = (((yy - cy) ** 2) / 28.0 + ((xx - cx) ** 2) / 18.0 < 1.0) & (slope > 0.52)

        vv = np.where(flood_mask, -18.5, -9.5) + rng.normal(0, 1.1, (size, size))
        vh = np.where(flood_mask, -24.0, -15.0) + rng.normal(0, 1.2, (size, size))
        coh_drop = np.where(scar_mask, 0.62, 0.14) + rng.normal(0, 0.07, (size, size))

        X[i, 0] = (vv + 25.0) / 25.0
        X[i, 1] = (vh + 30.0) / 30.0
        X[i, 2] = np.clip(coh_drop, 0.0, 1.0)
        X[i, 3] = hand
        X[i, 4] = slope
        Y[i, 0] = flood_mask.astype(np.float32)
        Y[i, 1] = scar_mask.astype(np.float32)

    return X, Y


def postprocess_mask_opencv(prob_map: np.ndarray, threshold: float = 0.5, min_area_px: int = 12) -> np.ndarray:
    """Clean SAR speckle noise and filter tiny false-positive islands using OpenCV."""
    binary = (prob_map >= threshold).astype(np.uint8)
    kernel = cv2.getStructuringElement(cv2.MORPH_ELLIPSE, (3, 3))
    opened = cv2.morphologyEx(binary, cv2.MORPH_OPEN, kernel)
    closed = cv2.morphologyEx(opened, cv2.MORPH_CLOSE, kernel)

    num_labels, labels, stats, _ = cv2.connectedComponentsWithStats(closed, connectivity=8)
    cleaned = np.zeros_like(closed, dtype=bool)
    for lbl in range(1, num_labels):
        if stats[lbl, cv2.CC_STAT_AREA] >= min_area_px:
            cleaned[labels == lbl] = True
    return cleaned


def train_and_evaluate_sar_unet(model_dir: Path, epochs: int = 14) -> Dict[str, Any]:
    """Train SARUNet on multi-channel Sentinel-1 patches and evaluate held-out IoU/Dice/F1."""
    model_dir.mkdir(parents=True, exist_ok=True)
    torch.manual_seed(42)

    X_train, Y_train = _generate_sar_patches(num_samples=96, size=64, seed=42)
    X_val, Y_val = _generate_sar_patches(num_samples=32, size=64, seed=99)

    loader = DataLoader(
        TensorDataset(torch.from_numpy(X_train), torch.from_numpy(Y_train)),
        batch_size=16,
        shuffle=True,
    )

    model = SARUNet(in_channels=5, out_channels=2)
    optimizer = torch.optim.Adam(model.parameters(), lr=2.5e-3)
    criterion = nn.BCEWithLogitsLoss()

    model.train()
    final_loss = 0.0
    for _ in range(epochs):
        epoch_loss = 0.0
        for bx, by in loader:
            optimizer.zero_grad()
            logits = model(bx)
            loss = criterion(logits, by)
            loss.backward()
            optimizer.step()
            epoch_loss += float(loss.item())
        final_loss = epoch_loss / max(1, len(loader))

    model.eval()
    with torch.no_grad():
        val_probs = torch.sigmoid(model(torch.from_numpy(X_val))).numpy()

    flood_preds = np.stack([postprocess_mask_opencv(val_probs[i, 0], 0.5, 10) for i in range(len(X_val))])
    scar_preds = np.stack([postprocess_mask_opencv(val_probs[i, 1], 0.5, 8) for i in range(len(X_val))])

    flood_metrics = compute_segmentation_metrics(flood_preds, Y_val[:, 0] > 0.5)
    scar_metrics = compute_segmentation_metrics(scar_preds, Y_val[:, 1] > 0.5)

    torch.save(model.state_dict(), model_dir / "sar_unet.pt")

    metrics = {
        "architecture": "SARUNet (5-ch PyTorch U-Net + OpenCV morphological post-processing)",
        "epochs": epochs,
        "final_bce_loss": round(final_loss, 4),
        "held_out_flood": {
            "precision": flood_metrics.precision,
            "recall": flood_metrics.recall,
            "f1_score": flood_metrics.f1_score,
            "iou": flood_metrics.iou,
            "dice": flood_metrics.dice,
        },
        "held_out_landslide_scar": {
            "precision": scar_metrics.precision,
            "recall": scar_metrics.recall,
            "f1_score": scar_metrics.f1_score,
            "iou": scar_metrics.iou,
            "dice": scar_metrics.dice,
        },
    }
    with (model_dir / "sar_metrics.json").open("w", encoding="utf-8") as fh:
        json.dump(metrics, fh, indent=2)
    return metrics
