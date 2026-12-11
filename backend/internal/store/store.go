package store

import (
	"context"

	"github.com/strata-ner/backend/internal/models"
	"github.com/strata-ner/backend/internal/scoring"
)

// Store defines the persistence and spatial-tile interface for STRATA.
type Store interface {
	Mode() string
	ListCorridors(ctx context.Context, hazard models.HazardMode, timeOffset int, cfg scoring.ThresholdConfig) ([]models.CorridorSummary, error)
	ListZones(ctx context.Context, corridorID string, hazard models.HazardMode, timeOffset int, cfg scoring.ThresholdConfig) ([]models.ScoredZoneView, error)
	ListZonesAtSnapshot(ctx context.Context, corridorID string, hazard models.HazardMode, snapshot models.ZoneSnapshot, cfg scoring.ThresholdConfig) ([]models.ScoredZoneView, error)
	GetZone(ctx context.Context, h3Index string, hazard models.HazardMode, timeOffset int, cfg scoring.ThresholdConfig) (*models.ScoredZoneView, error)
	ListAlerts(ctx context.Context, corridorID string, hazard models.HazardMode, timeOffset int, cfg scoring.ThresholdConfig) ([]models.AlertItem, error)
	ListReports(ctx context.Context, corridorID string) ([]models.FieldReport, error)
	CreateReport(ctx context.Context, report models.FieldReport) (*models.FieldReport, error)
	GetRiskTileMVT(ctx context.Context, z, x, y int, hazard models.HazardMode, timeOffset int, cfg scoring.ThresholdConfig) ([]byte, error)
	Close()
}
