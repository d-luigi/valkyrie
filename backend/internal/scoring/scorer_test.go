package scoring_test

import (
	"testing"
	"time"

	"github.com/strata-ner/backend/internal/models"
	"github.com/strata-ner/backend/internal/scoring"
)

func TestScoreZoneHighRiskLandslideAndDrivers(t *testing.T) {
	zone := models.H3Zone{
		H3Index:       "883d136a43fffff",
		CorridorID:    "nh10-sikkim",
		SlopeDeg:      39.0,
		TWI:           10.5,
		DistToRoadM:   120.0,
		HandM:         18.0,
		DistToRiverM:  900.0,
		HighwayName:   "NH-10",
		LocalityName:  "Singtam",
		DataQualityOK: true,
	}
	snap := models.ZoneSnapshot{
		ObservedAt:      time.Now().UTC(),
		TimeOffsetHours: 0,
		Rain72hMM:       245.0,
		Rain15dMM:       490.0,
		UpstreamRainMM:  160.0,
	}

	res := scoring.ScoreZone(zone, snap, models.HazardLandslide, models.HazardLandslide, scoring.DefaultThresholds())
	if res.RiskTier != models.TierHighRisk {
		t.Fatalf("expected HIGH_RISK, got %s (score %.1f)", res.RiskTier, res.RiskScore)
	}
	if len(res.TopDrivers) != 3 {
		t.Fatalf("expected 3 drivers, got %d", len(res.TopDrivers))
	}
	if res.TopDrivers[0].Impact < res.TopDrivers[1].Impact {
		t.Fatalf("expected drivers sorted descending by impact: %+v", res.TopDrivers)
	}
}

func TestScoreZoneOccludedIsUnknownNotSafe(t *testing.T) {
	zone := models.H3Zone{
		H3Index:       "883d136a45fffff",
		CorridorID:    "nh10-sikkim",
		DataQualityOK: false,
	}
	snap := models.ZoneSnapshot{
		ObservedAt:  time.Now().UTC(),
		SAROccluded: true,
	}

	res := scoring.ScoreZone(zone, snap, models.HazardLandslide, models.HazardBoth, scoring.DefaultThresholds())
	if res.RiskTier != models.TierUnknown {
		t.Fatalf("expected UNKNOWN for occluded zone, got %s", res.RiskTier)
	}
}

func TestScoreZoneConfigurableThresholds(t *testing.T) {
	zone := models.H3Zone{
		H3Index:          "873d40000ffffff",
		CorridorID:       "assam-kaziranga-subbasin",
		HandM:            2.1,
		FlowAccumulation: 1900,
		DistToRiverM:     800,
		DataQualityOK:    true,
	}
	snap := models.ZoneSnapshot{
		ObservedAt:       time.Now().UTC(),
		UpstreamRainMM:   170,
		SARWaterFraction: 0.42,
	}

	strict := scoring.DefaultThresholds()
	strict.HighRiskThreshold = 55.0
	res := scoring.ScoreZone(zone, snap, models.HazardFlood, models.HazardFlood, strict)
	if res.RiskTier != models.TierHighRisk {
		t.Fatalf("expected HIGH_RISK under strict threshold 55, got %s (score %.1f)", res.RiskTier, res.RiskScore)
	}
}

func TestLGBMTreeInferenceDryVsMonsoon(t *testing.T) {
	featIdx := 12 // rain_72h_mm
	model := &scoring.LGBMModel{
		TreeInfo: []scoring.LGBMTreeInfo{
			{
				TreeStructure: scoring.LGBMNode{
					SplitFeature: &featIdx,
					Threshold:    100.0,
					LeftChild:    &scoring.LGBMNode{LeafValue: -2.2},
					RightChild:   &scoring.LGBMNode{LeafValue: 2.2},
				},
			},
		},
	}

	dryVec := make([]float64, 19)
	dryVec[12] = 0.0
	monsoonVec := make([]float64, 19)
	monsoonVec[12] = 220.0

	if p := model.PredictProb(dryVec); p >= 0.15 {
		t.Fatalf("expected low dry-season probability, got %.3f", p)
	}
	if p := model.PredictProb(monsoonVec); p <= 0.85 {
		t.Fatalf("expected high monsoon probability, got %.3f", p)
	}
}
