package scoring

import (
	"fmt"
	"math"
	"sort"

	"github.com/strata-ner/backend/internal/models"
)

// ThresholdConfig holds adjustable rainfall & terrain thresholds for zone risk classification.
type ThresholdConfig struct {
	HighRiskThreshold  float64 `json:"high_risk_threshold"`
	CautionThreshold   float64 `json:"caution_threshold"`
	Rain72hScaleMM     float64 `json:"rain_72h_scale_mm"`
	Rain15dScaleMM     float64 `json:"rain_15d_scale_mm"`
	UpstreamRainScale  float64 `json:"upstream_rain_scale_mm"`
	HandDangerCeilingM float64 `json:"hand_danger_ceiling_m"`
}

// DefaultThresholds returns calibrated monsoon thresholds for North East India pilot corridors.
func DefaultThresholds() ThresholdConfig {
	return ThresholdConfig{
		HighRiskThreshold:  70.0,
		CautionThreshold:   45.0,
		Rain72hScaleMM:     260.0,
		Rain15dScaleMM:     580.0,
		UpstreamRainScale:  300.0,
		HandDangerCeilingM: 10.0,
	}
}

// ScoreZone evaluates an H3 zone and snapshot under the requested hazard mode & thresholds.
func ScoreZone(
	zone models.H3Zone,
	snap models.ZoneSnapshot,
	primaryHazard models.HazardMode,
	mode models.HazardMode,
	cfg ThresholdConfig,
	ml ...*LGBMRuntime,
) models.ScoredZoneView {
	view := models.ScoredZoneView{
		H3Index:          zone.H3Index,
		CorridorID:       zone.CorridorID,
		LocalityName:     zone.LocalityName,
		HighwayName:      zone.HighwayName,
		CentroidLon:      zone.CentroidLon,
		CentroidLat:      zone.CentroidLat,
		Polygon:          zone.Polygon,
		ElevationM:       zone.ElevationM,
		SlopeDeg:         zone.SlopeDeg,
		MaxSlopeDeg:      zone.MaxSlopeDeg,
		TWI:              zone.TWI,
		HandM:            zone.HandM,
		DistToRoadM:      zone.DistToRoadM,
		DistToRiverM:     zone.DistToRiverM,
		FlowAccumulation: zone.FlowAccumulation,
		Rain24hMM:        snap.Rain24hMM,
		Rain72hMM:        snap.Rain72hMM,
		Rain7dMM:         snap.Rain7dMM,
		Rain15dMM:        snap.Rain15dMM,
		UpstreamRainMM:   snap.UpstreamRainMM,
		SARWaterFraction: snap.SARWaterFraction,
		SAROccluded:      snap.SAROccluded,
		ExposedBridges:   zone.ExposedBridges,
		ExposedClinics:   zone.ExposedClinics,
		ExposedHwyKm:     zone.ExposedHwyKm,
		TimeOffsetHours:  snap.TimeOffsetHours,
		ObservedAt:       snap.ObservedAt,
	}

	// Explicitly mark occluded or missing telemetry as UNKNOWN rather than SAFE.
	if !zone.DataQualityOK || snap.SAROccluded {
		view.RiskTier = models.TierUnknown
		view.RiskScore = 0
		view.TopDrivers = []models.DriverAttribution{
			{Factor: "SAR Radar Shadow / Missing Data", Detail: "Steep gorge occlusion or missing pass", Impact: 100},
			{Factor: "Data Quality Policy", Detail: "Flagged Unknown instead of Safe", Impact: 85},
			{Factor: "Field Verification Needed", Detail: "Dispatch ground check if rainfall rises", Impact: 60},
		}
		return view
	}

	fRain72 := clamp100((snap.Rain72hMM / math.Max(1.0, cfg.Rain72hScaleMM)) * 100.0)
	fRain15d := clamp100((snap.Rain15dMM / math.Max(1.0, cfg.Rain15dScaleMM)) * 100.0)
	fSlope := clamp100(((zone.SlopeDeg - 8.0) / 34.0) * 100.0)
	fRoad := clamp100(((1200.0 - zone.DistToRoadM) / 1200.0) * 100.0)
	fTWI := clamp100(((zone.TWI - 4.0) / 11.0) * 100.0)

	landslideScore := round1(math.Min(99.0, 0.34*fRain72+0.28*fSlope+0.16*fRoad+0.12*fRain15d+0.10*fTWI))

	fHand := clamp100(((cfg.HandDangerCeilingM - zone.HandM) / math.Max(1.0, cfg.HandDangerCeilingM-0.5)) * 100.0)
	fSAR := clamp100(snap.SARWaterFraction * 125.0)
	fUpstream := clamp100((snap.UpstreamRainMM / math.Max(1.0, cfg.UpstreamRainScale)) * 100.0)
	fFlow := clamp100((zone.FlowAccumulation / 3800.0) * 100.0)
	fRiver := clamp100(((4500.0 - zone.DistToRiverM) / 4500.0) * 100.0)

	floodScore := round1(math.Min(99.0, 0.30*fHand+0.28*fSAR+0.22*fUpstream+0.12*fFlow+0.08*fRiver))

	// Run real LightGBM tree-ensemble inference when loaded; otherwise preserve snapshot ML score if present
	var runtime *LGBMRuntime
	if len(ml) > 0 {
		runtime = ml[0]
	}
	if runtime != nil {
		vec := []float64{
			zone.ElevationM,
			zone.SlopeDeg,
			zone.MaxSlopeDeg,
			zone.TWI,
			zone.DistToRoadM,
			zone.DistToFaultM,
			zone.NDVI,
			zone.HandM,
			zone.FlowAccumulation,
			zone.DrainageDensity,
			zone.DistToRiverM,
			snap.Rain24hMM,
			snap.Rain72hMM,
			snap.Rain7dMM,
			snap.Rain15dMM,
			snap.APIIndex,
			snap.UpstreamRainMM,
			snap.SARWaterFraction,
			snap.SARCoherenceDrop,
		}
		if runtime.Landslide != nil {
			mlLandslide := runtime.Landslide.PredictProb(vec) * 100.0
			landslideScore = round1(0.65*mlLandslide + 0.35*landslideScore)
		}
		if runtime.Flood != nil {
			mlFlood := runtime.Flood.PredictProb(vec) * 100.0
			floodScore = round1(0.65*mlFlood + 0.35*floodScore)
		}
	} else {
		if snap.LandslideScore > 0 && cfg.Rain72hScaleMM == DefaultThresholds().Rain72hScaleMM {
			landslideScore = round1(snap.LandslideScore)
		}
		if snap.FloodScore > 0 && cfg.HandDangerCeilingM == DefaultThresholds().HandDangerCeilingM {
			floodScore = round1(snap.FloodScore)
		}
	}

	// Suppress riverine flood score on elevated ridges well above nearest drainage (HAND > 6m)
	if zone.HandM > 6.0 && snap.SARWaterFraction < 0.20 {
		damp := math.Max(0.05, 1.0-(zone.HandM-6.0)/12.0)
		floodScore = round1(floodScore * damp)
	}

	var activeScore float64
	switch mode {
	case models.HazardLandslide:
		activeScore = landslideScore
	case models.HazardFlood:
		activeScore = floodScore
	default:
		switch primaryHazard {
		case models.HazardLandslide:
			activeScore = round1(math.Max(landslideScore, 0.78*landslideScore+0.22*floodScore))
		case models.HazardFlood:
			activeScore = round1(math.Max(floodScore, 0.78*floodScore+0.22*landslideScore))
		default:
			activeScore = round1(math.Max(landslideScore, floodScore))
		}
	}

	tier := models.TierSafe
	if activeScore >= cfg.HighRiskThreshold {
		tier = models.TierHighRisk
	} else if activeScore >= cfg.CautionThreshold {
		tier = models.TierCaution
	}

	landslideDrivers := []models.DriverAttribution{
		{Factor: "72h Cumulative Rain", Detail: fmt.Sprintf("%.0f mm", snap.Rain72hMM), Impact: round1(fRain72)},
		{Factor: "Steep Slope Angle", Detail: fmt.Sprintf("%.1f deg", zone.SlopeDeg), Impact: round1(fSlope)},
		{Factor: "Highway Road-Cut Proximity", Detail: fmt.Sprintf("%.0f m to %s", zone.DistToRoadM, zone.HighwayName), Impact: round1(fRoad)},
		{Factor: "15d Soil Saturation (TWI)", Detail: fmt.Sprintf("%.0f mm / TWI %.1f", snap.Rain15dMM, zone.TWI), Impact: round1(0.5 * (fRain15d + fTWI))},
	}
	floodDrivers := []models.DriverAttribution{
		{Factor: "Low HAND Elevation", Detail: fmt.Sprintf("%.1f m above drainage", zone.HandM), Impact: round1(fHand)},
		{Factor: "Sentinel-1 SAR Flood Mask", Detail: fmt.Sprintf("%.0f%% cell inundation", snap.SARWaterFraction*100.0), Impact: round1(fSAR)},
		{Factor: "Upstream Basin Rain", Detail: fmt.Sprintf("%.0f mm", snap.UpstreamRainMM), Impact: round1(fUpstream)},
		{Factor: "Drainage Flow Accumulation", Detail: fmt.Sprintf("%.0f units", zone.FlowAccumulation), Impact: round1(fFlow)},
	}

	var driverPool []models.DriverAttribution
	switch mode {
	case models.HazardLandslide:
		driverPool = landslideDrivers
	case models.HazardFlood:
		driverPool = floodDrivers
	default:
		if landslideScore >= floodScore {
			driverPool = landslideDrivers
		} else {
			driverPool = floodDrivers
		}
	}
	sort.Slice(driverPool, func(i, j int) bool {
		return driverPool[i].Impact > driverPool[j].Impact
	})
	if len(driverPool) > 3 {
		driverPool = driverPool[:3]
	}

	view.LandslideScore = landslideScore
	view.FloodScore = floodScore
	view.RiskScore = activeScore
	view.RiskTier = tier
	if mode == models.HazardBoth && len(snap.TopDrivers) > 0 {
		view.TopDrivers = snap.TopDrivers
	} else {
		view.TopDrivers = driverPool
	}
	return view
}

func clamp100(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func round1(v float64) float64 {
	return math.Round(v*10.0) / 10.0
}
