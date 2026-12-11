package store

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/paulmach/orb"
	"github.com/paulmach/orb/encoding/mvt"
	"github.com/paulmach/orb/geojson"
	"github.com/paulmach/orb/maptile"
	"github.com/strata-ner/backend/internal/ingestion"
	"github.com/strata-ner/backend/internal/models"
	"github.com/strata-ner/backend/internal/scoring"
)

// SeedStore serves the corridor dataset from JSON, refreshes live Open-Meteo rainfall,
// and runs LightGBM + MVT tile generation in pure Go.
type SeedStore struct {
	mu           sync.RWMutex
	corridors    []models.Corridor
	corridorByID map[string]models.Corridor
	zones        []models.H3Zone
	zoneByID     map[string]models.H3Zone
	reports      []models.FieldReport
	nextReportID int64
	mlRuntime    *scoring.LGBMRuntime
	liveWeather  bool
}

// NewSeedStore loads corridors and H3 zones from the ml-worker generated JSON file.
func NewSeedStore(seedPath string, modelsDir ...string) (*SeedStore, error) {
	raw, err := os.ReadFile(seedPath)
	if err != nil {
		return nil, fmt.Errorf("read seed file %s: %w", seedPath, err)
	}

	var ds models.PilotDataset
	if err := json.Unmarshal(raw, &ds); err != nil {
		return nil, fmt.Errorf("parse seed file %s: %w", seedPath, err)
	}

	corridorByID := make(map[string]models.Corridor, len(ds.Corridors))
	for _, c := range ds.Corridors {
		corridorByID[c.ID] = c
	}

	zoneByID := make(map[string]models.H3Zone, len(ds.Zones))
	for _, z := range ds.Zones {
		zoneByID[z.H3Index] = z
	}

	var mlRT *scoring.LGBMRuntime
	if len(modelsDir) > 0 && modelsDir[0] != "" {
		mlRT = scoring.LoadLGBMRuntime(modelsDir[0])
	}

	s := &SeedStore{
		corridors:    ds.Corridors,
		corridorByID: corridorByID,
		zones:        ds.Zones,
		zoneByID:     zoneByID,
		nextReportID: 1,
		mlRuntime:    mlRT,
	}
	s.seedInitialReports()
	return s, nil
}

// RefreshLiveRainfall fetches real 15-day past + 48h forecast precipitation from Open-Meteo
// and updates every H3 zone's snapshots so scores reflect live weather.
func (s *SeedStore) RefreshLiveRainfall(ctx context.Context) int {
	s.mu.RLock()
	corridorsCopy := make([]models.Corridor, len(s.corridors))
	copy(corridorsCopy, s.corridors)
	s.mu.RUnlock()

	offsets := []int{-168, -120, -72, -48, -24, 0, 24, 48}
	liveByCorridor := ingestion.FetchCorridorOffsetSnapshots(ctx, corridorsCopy, offsets)
	if len(liveByCorridor) == 0 {
		return 0
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	updatedCorridors := len(liveByCorridor)
	for i := range s.zones {
		z := &s.zones[i]
		corridorOffsets, ok := liveByCorridor[z.CorridorID]
		if !ok {
			continue
		}
		for j := range z.Snapshots {
			snap := &z.Snapshots[j]
			liveSnap, ok := corridorOffsets[snap.TimeOffsetHours]
			if !ok {
				continue
			}
			snap.Rain1hMM = liveSnap.Rain1hMM
			snap.Rain3hMM = liveSnap.Rain3hMM
			snap.Rain24hMM = liveSnap.Rain24hMM
			snap.Rain72hMM = liveSnap.Rain72hMM
			snap.Rain7dMM = liveSnap.Rain7dMM
			snap.Rain15dMM = liveSnap.Rain15dMM
			snap.APIIndex = liveSnap.APIIndex
			snap.UpstreamRainMM = liveSnap.UpstreamRainMM

			// Scale SAR surface-water proxy with actual 7d rainfall rather than fixed monsoon floodwater
			rainFactor := math.Min(1.0, snap.Rain7dMM/220.0)
			if z.HandM < 2.0 {
				snap.SARWaterFraction = math.Round((0.04+0.55*rainFactor)*1000) / 1000
			} else {
				snap.SARWaterFraction = math.Round((0.01+0.15*rainFactor)*1000) / 1000
			}
			snap.SARCoherenceDrop = math.Round((0.08+0.45*rainFactor)*1000) / 1000
			snap.LandslideScore = 0
			snap.FloodScore = 0
			snap.TopDrivers = nil
		}
		s.zoneByID[z.H3Index] = *z
	}
	s.liveWeather = true
	return updatedCorridors
}

func (s *SeedStore) seedInitialReports() {
	for _, z := range s.zones {
		if z.CorridorID == "nh10-sikkim" && z.LocalityName == "Singtam Industrial Valley" {
			s.reports = append(s.reports, models.FieldReport{
				ID:           s.nextReportID,
				H3Index:      z.H3Index,
				CorridorID:   z.CorridorID,
				HazardType:   "road_blockage",
				Severity:     "high",
				ReporterName: "Sikkim PWD Sector-4",
				Notes:        "Debris flow observed along uphill cut slope near Singtam approach; single-lane traffic cleared.",
				Latitude:     z.CentroidLat,
				Longitude:    z.CentroidLon,
				Verified:     true,
				CreatedAt:    time.Now().UTC().Add(-45 * time.Minute),
			})
			s.nextReportID++
			break
		}
	}
	for _, z := range s.zones {
		if z.CorridorID == "assam-kaziranga-subbasin" && z.LocalityName == "Morigaon Beel Basin" {
			s.reports = append(s.reports, models.FieldReport{
				ID:           s.nextReportID,
				H3Index:      z.H3Index,
				CorridorID:   z.CorridorID,
				HazardType:   "flood",
				Severity:     "critical",
				ReporterName: "ASDMA Morigaon Unit",
				Notes:        "Kopili backwater overtopping low embankment near beel outlet; water rising ~8cm/hr.",
				Latitude:     z.CentroidLat,
				Longitude:    z.CentroidLon,
				Verified:     true,
				CreatedAt:    time.Now().UTC().Add(-20 * time.Minute),
			})
			s.nextReportID++
			break
		}
	}
}

func (s *SeedStore) Mode() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.liveWeather && s.mlRuntime != nil {
		return "live-openmeteo+lgbm"
	}
	if s.liveWeather {
		return "live-openmeteo"
	}
	return "seed-memory"
}

func (s *SeedStore) Close() {}

func (s *SeedStore) findSnapshot(z models.H3Zone, timeOffset int) (models.ZoneSnapshot, bool) {
	if len(z.Snapshots) == 0 {
		return models.ZoneSnapshot{}, false
	}
	best := z.Snapshots[0]
	bestDiff := int(math.Abs(float64(best.TimeOffsetHours - timeOffset)))
	for _, snap := range z.Snapshots[1:] {
		if snap.TimeOffsetHours == timeOffset {
			return snap, true
		}
		diff := int(math.Abs(float64(snap.TimeOffsetHours - timeOffset)))
		if diff < bestDiff {
			best = snap
			bestDiff = diff
		}
	}
	return best, true
}

func (s *SeedStore) ListCorridors(
	_ context.Context,
	hazard models.HazardMode,
	timeOffset int,
	cfg scoring.ThresholdConfig,
) ([]models.CorridorSummary, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	summaries := make([]models.CorridorSummary, 0, len(s.corridors))
	byID := make(map[string]*models.CorridorSummary, len(s.corridors))

	for _, c := range s.corridors {
		cs := models.CorridorSummary{Corridor: c}
		summaries = append(summaries, cs)
	}
	for i := range summaries {
		byID[summaries[i].ID] = &summaries[i]
	}

	for _, z := range s.zones {
		cs, ok := byID[z.CorridorID]
		if !ok {
			continue
		}
		snap, ok := s.findSnapshot(z, timeOffset)
		if !ok {
			continue
		}
		scored := scoring.ScoreZone(z, snap, cs.PrimaryHazard, hazard, cfg, s.mlRuntime)
		cs.TotalZones++
		switch scored.RiskTier {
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

func (s *SeedStore) ListZones(
	_ context.Context,
	corridorID string,
	hazard models.HazardMode,
	timeOffset int,
	cfg scoring.ThresholdConfig,
) ([]models.ScoredZoneView, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]models.ScoredZoneView, 0, len(s.zones))
	for _, z := range s.zones {
		if corridorID != "" && corridorID != "all" && z.CorridorID != corridorID {
			continue
		}
		snap, ok := s.findSnapshot(z, timeOffset)
		if !ok {
			continue
		}
		primary := s.corridorByID[z.CorridorID].PrimaryHazard
		out = append(out, scoring.ScoreZone(z, snap, primary, hazard, cfg, s.mlRuntime))
	}
	return out, nil
}

// ListZonesAtSnapshot scores corridor terrain against a supplied historical weather snapshot.
func (s *SeedStore) ListZonesAtSnapshot(
	_ context.Context,
	corridorID string,
	hazard models.HazardMode,
	snapshot models.ZoneSnapshot,
	cfg scoring.ThresholdConfig,
) ([]models.ScoredZoneView, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]models.ScoredZoneView, 0, len(s.zones))
	for _, z := range s.zones {
		if corridorID != "" && corridorID != "all" && z.CorridorID != corridorID {
			continue
		}
		primary := s.corridorByID[z.CorridorID].PrimaryHazard
		out = append(out, scoring.ScoreZone(z, snapshot, primary, hazard, cfg, s.mlRuntime))
	}
	return out, nil
}

func (s *SeedStore) GetZone(
	_ context.Context,
	h3Index string,
	hazard models.HazardMode,
	timeOffset int,
	cfg scoring.ThresholdConfig,
) (*models.ScoredZoneView, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	z, ok := s.zoneByID[h3Index]
	if !ok {
		return nil, nil
	}
	snap, ok := s.findSnapshot(z, timeOffset)
	if !ok {
		return nil, nil
	}
	primary := s.corridorByID[z.CorridorID].PrimaryHazard
	scored := scoring.ScoreZone(z, snap, primary, hazard, cfg, s.mlRuntime)
	return &scored, nil
}

func (s *SeedStore) ListAlerts(
	ctx context.Context,
	corridorID string,
	hazard models.HazardMode,
	timeOffset int,
	cfg scoring.ThresholdConfig,
) ([]models.AlertItem, error) {
	zones, err := s.ListZones(ctx, corridorID, hazard, timeOffset, cfg)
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

func (s *SeedStore) ListReports(_ context.Context, corridorID string) ([]models.FieldReport, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var out []models.FieldReport
	for _, r := range s.reports {
		if corridorID == "" || corridorID == "all" || r.CorridorID == corridorID {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

func (s *SeedStore) CreateReport(_ context.Context, report models.FieldReport) (*models.FieldReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	z, ok := s.zoneByID[report.H3Index]
	if !ok {
		return nil, fmt.Errorf("unknown h3_index: %s", report.H3Index)
	}
	if report.Latitude == 0 && report.Longitude == 0 {
		report.Latitude = z.CentroidLat
		report.Longitude = z.CentroidLon
	}
	report.ID = s.nextReportID
	s.nextReportID++
	report.CreatedAt = time.Now().UTC()
	s.reports = append(s.reports, report)
	return &report, nil
}

func (s *SeedStore) GetRiskTileMVT(
	_ context.Context,
	z, x, y int,
	hazard models.HazardMode,
	timeOffset int,
	cfg scoring.ThresholdConfig,
) ([]byte, error) {
	if z < 0 || z > 22 || x < 0 || y < 0 {
		return nil, fmt.Errorf("invalid tile coordinates %d/%d/%d", z, x, y)
	}
	maxCoord := 1 << uint(z)
	if x >= maxCoord || y >= maxCoord {
		return nil, fmt.Errorf("tile coordinate out of range for zoom %d", z)
	}

	tile := maptile.New(uint32(x), uint32(y), maptile.Zoom(z))
	tileBound := tile.Bound()

	s.mu.RLock()
	defer s.mu.RUnlock()

	fc := geojson.NewFeatureCollection()
	for _, zone := range s.zones {
		if len(zone.Polygon) < 4 {
			continue
		}
		ring := make(orb.Ring, 0, len(zone.Polygon))
		for _, pt := range zone.Polygon {
			ring = append(ring, orb.Point{pt[0], pt[1]})
		}
		poly := orb.Polygon{ring}
		if !tileBound.Intersects(poly.Bound()) {
			continue
		}

		snap, ok := s.findSnapshot(zone, timeOffset)
		if !ok {
			continue
		}
		primary := s.corridorByID[zone.CorridorID].PrimaryHazard
		scored := scoring.ScoreZone(zone, snap, primary, hazard, cfg, s.mlRuntime)

		feat := geojson.NewFeature(poly)
		feat.Properties = geojson.Properties{
			"h3_index":           scored.H3Index,
			"corridor_id":        scored.CorridorID,
			"locality_name":      scored.LocalityName,
			"highway_name":       scored.HighwayName,
			"elevation_m":        scored.ElevationM,
			"slope_deg":          scored.SlopeDeg,
			"hand_m":             scored.HandM,
			"rain_72h_mm":        scored.Rain72hMM,
			"sar_water_fraction": scored.SARWaterFraction,
			"risk_score":         scored.RiskScore,
			"risk_tier":          string(scored.RiskTier),
			"exposed_bridges":    scored.ExposedBridges,
			"exposed_clinics":    scored.ExposedClinics,
			"exposed_hwy_km":     scored.ExposedHwyKm,
		}
		fc.Append(feat)
	}

	if len(fc.Features) == 0 {
		return []byte{}, nil
	}

	layers := mvt.NewLayers(map[string]*geojson.FeatureCollection{
		"strata_risk_zones": fc,
	})
	layers.ProjectToTile(tile)
	layers.Clip(mvt.MapboxGLDefaultExtentBound)
	return mvt.Marshal(layers)
}
