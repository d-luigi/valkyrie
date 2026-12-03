package store_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/strata-ner/backend/internal/models"
	"github.com/strata-ner/backend/internal/scoring"
	"github.com/strata-ner/backend/internal/store"
)

func TestSeedStoreLoadsPilotDatasetAndServesMVT(t *testing.T) {
	seedPath := filepath.Join("..", "..", "..", "data", "seed", "corridors_h3.json")
	if _, err := os.Stat(seedPath); err != nil {
		t.Skipf("seed dataset not generated yet at %s: %v", seedPath, err)
	}

	st, err := store.NewSeedStore(seedPath)
	if err != nil {
		t.Fatalf("NewSeedStore failed: %v", err)
	}
	defer st.Close()

	ctx := context.Background()
	cfg := scoring.DefaultThresholds()

	corridors, err := st.ListCorridors(ctx, models.HazardBoth, 0, cfg)
	if err != nil {
		t.Fatalf("ListCorridors failed: %v", err)
	}
	if len(corridors) != 8 {
		t.Fatalf("expected 8 NER corridors, got %d", len(corridors))
	}

	zonesLive, err := st.ListZones(ctx, "all", models.HazardBoth, 0, cfg)
	if err != nil {
		t.Fatalf("ListZones failed: %v", err)
	}
	if len(zonesLive) < 200 {
		t.Fatalf("expected >200 H3 zones, got %d", len(zonesLive))
	}

	// Verify time-travel escalation from T-7d (-168h) to +48h forecast
	alertsPast, err := st.ListAlerts(ctx, "all", models.HazardBoth, -168, cfg)
	if err != nil {
		t.Fatalf("ListAlerts past failed: %v", err)
	}
	alertsForecast, err := st.ListAlerts(ctx, "all", models.HazardBoth, 48, cfg)
	if err != nil {
		t.Fatalf("ListAlerts forecast failed: %v", err)
	}
	if len(alertsForecast) <= len(alertsPast) {
		t.Fatalf("expected forecast alerts (%d) to exceed T-7d alerts (%d)", len(alertsForecast), len(alertsPast))
	}

	// Verify real MVT tile generation over NH-10 Sikkim at zoom 9 (x=381, y=215)
	tileBytes, err := st.GetRiskTileMVT(ctx, 9, 381, 215, models.HazardLandslide, 0, cfg)
	if err != nil {
		t.Fatalf("GetRiskTileMVT failed: %v", err)
	}
	if len(tileBytes) == 0 {
		t.Fatalf("expected non-empty MVT protobuf bytes for NH-10 tile 9/381/215")
	}
}
