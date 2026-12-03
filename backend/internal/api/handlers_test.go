package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/strata-ner/backend/internal/api"
	"github.com/strata-ner/backend/internal/models"
	"github.com/strata-ner/backend/internal/store"
)

func setupTestRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	tmpDir := t.TempDir()
	seedPath := filepath.Join(tmpDir, "seed.json")

	ds := models.PilotDataset{
		SchemaVersion:    "1.0.0",
		TimeOffsetsHours: []int{-24, 0, 24},
		Corridors: []models.Corridor{
			{
				ID:            "nh10-sikkim",
				Name:          "NH-10 Sikkim",
				StateRegion:   "Sikkim",
				PrimaryHazard: models.HazardLandslide,
				CenterLon:     88.50,
				CenterLat:     27.23,
				Zoom:          10.4,
				BBox:          [4]float64{88.40, 27.15, 88.60, 27.32},
			},
		},
		Zones: []models.H3Zone{
			{
				H3Index:        "883d136a43fffff",
				CorridorID:     "nh10-sikkim",
				Resolution:     8,
				CentroidLon:    88.497,
				CentroidLat:    27.234,
				Polygon:        [][2]float64{{88.492, 27.230}, {88.502, 27.230}, {88.505, 27.236}, {88.497, 27.240}, {88.490, 27.236}, {88.492, 27.230}},
				ElevationM:     640.0,
				SlopeDeg:       38.5,
				MaxSlopeDeg:    46.0,
				TWI:            10.2,
				DistToRoadM:    95.0,
				HandM:          24.0,
				DistToRiverM:   600.0,
				ExposedBridges: 2,
				ExposedClinics: 1,
				ExposedHwyKm:   1.2,
				HighwayName:    "NH-10",
				LocalityName:   "Singtam Industrial Valley",
				DataQualityOK:  true,
				Snapshots: []models.ZoneSnapshot{
					{
						TimeOffsetHours: 0,
						Rain72hMM:       242.0,
						Rain15dMM:       485.0,
						UpstreamRainMM:  160.0,
					},
				},
			},
		},
	}

	raw, err := json.Marshal(ds)
	if err != nil {
		t.Fatalf("marshal test seed: %v", err)
	}
	if err := os.WriteFile(seedPath, raw, 0o600); err != nil {
		t.Fatalf("write test seed: %v", err)
	}

	st, err := store.NewSeedStore(seedPath)
	if err != nil {
		t.Fatalf("NewSeedStore: %v", err)
	}

	r := gin.New()
	srv := api.NewServer(st, t.TempDir())
	srv.RegisterRoutes(r, []string{"http://localhost:3000"})
	return r
}

func TestAPIRoutesAndMVTTile(t *testing.T) {
	r := setupTestRouter(t)

	// 1. Health
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/health", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on /health, got %d", w.Code)
	}

	// 2. Zone detail
	w = httptest.NewRecorder()
	req, _ = http.NewRequest(http.MethodGet, "/api/v1/zones/883d136a43fffff?hazard=landslide&time_offset=0", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on zone detail, got %d (%s)", w.Code, w.Body.String())
	}
	var zone models.ScoredZoneView
	if err := json.Unmarshal(w.Body.Bytes(), &zone); err != nil {
		t.Fatalf("decode zone detail: %v", err)
	}
	if zone.RiskTier != models.TierHighRisk {
		t.Fatalf("expected HIGH_RISK, got %s", zone.RiskTier)
	}

	// 3. MVT Tile covering 27.234N, 88.497E at z=9 (x=381, y=215)
	w = httptest.NewRecorder()
	req, _ = http.NewRequest(http.MethodGet, "/tiles/risk/9/381/215.mvt?hazard=landslide&time_offset=0", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on MVT tile, got %d (%s)", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/vnd.mapbox-vector-tile" {
		t.Fatalf("unexpected MVT content-type: %s", ct)
	}
	if len(w.Body.Bytes()) == 0 {
		t.Fatalf("expected non-empty MVT tile bytes")
	}

	// 4. Create field report
	payload := `{"h3_index":"883d136a43fffff","corridor_id":"nh10-sikkim","hazard_type":"landslide","severity":"high","reporter_name":"Field Officer A","notes":"Fresh slope tension cracks above highway"}`
	w = httptest.NewRecorder()
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/reports", bytes.NewBufferString(payload))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 on create report, got %d (%s)", w.Code, w.Body.String())
	}

	// 5. Watchlists & CAP v1.2 XML
	w = httptest.NewRecorder()
	req, _ = http.NewRequest(http.MethodGet, "/api/v1/watchlists?hazard=landslide&time_offset=0", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on watchlists, got %d", w.Code)
	}

	w = httptest.NewRecorder()
	req, _ = http.NewRequest(http.MethodGet, "/api/v1/alerts/cap.xml?hazard=landslide&time_offset=0", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK || !bytes.Contains(w.Body.Bytes(), []byte("urn:oasis:names:tc:emergency:cap:1.2")) {
		t.Fatalf("expected valid CAP XML response, got %d (%s)", w.Code, w.Body.String())
	}
}
