package scoring

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
)

// LGBMNode represents a single split or leaf node from LightGBM booster.dump_model().
type LGBMNode struct {
	SplitFeature *int      `json:"split_feature,omitempty"`
	Threshold    float64   `json:"threshold,omitempty"`
	DecisionType string    `json:"decision_type,omitempty"`
	DefaultLeft  bool      `json:"default_left,omitempty"`
	LeftChild    *LGBMNode `json:"left_child,omitempty"`
	RightChild   *LGBMNode `json:"right_child,omitempty"`
	LeafValue    float64   `json:"leaf_value,omitempty"`
}

// LGBMTreeInfo holds a single tree in a LightGBM ensemble.
type LGBMTreeInfo struct {
	TreeStructure LGBMNode `json:"tree_structure"`
}

// LGBMModel represents a dumped LightGBM binary classification ensemble.
type LGBMModel struct {
	TreeInfo []LGBMTreeInfo `json:"tree_info"`
}

// PredictProb evaluates the LightGBM tree ensemble on a feature vector and returns [0..1].
func (m *LGBMModel) PredictProb(features []float64) float64 {
	if m == nil || len(m.TreeInfo) == 0 {
		return 0.5
	}
	rawSum := 0.0
	for i := range m.TreeInfo {
		rawSum += evalLGBMNode(&m.TreeInfo[i].TreeStructure, features)
	}
	return 1.0 / (1.0 + math.Exp(-rawSum))
}

func evalLGBMNode(node *LGBMNode, features []float64) float64 {
	if node.SplitFeature == nil || node.LeftChild == nil || node.RightChild == nil {
		return node.LeafValue
	}
	idx := *node.SplitFeature
	if idx < 0 || idx >= len(features) {
		return evalLGBMNode(node.LeftChild, features)
	}
	val := features[idx]
	if math.IsNaN(val) {
		if node.DefaultLeft {
			return evalLGBMNode(node.LeftChild, features)
		}
		return evalLGBMNode(node.RightChild, features)
	}
	if val <= node.Threshold {
		return evalLGBMNode(node.LeftChild, features)
	}
	return evalLGBMNode(node.RightChild, features)
}

// LGBMRuntime holds loaded landslide and flood LightGBM models for live Go inference.
type LGBMRuntime struct {
	Landslide *LGBMModel
	Flood     *LGBMModel
}

// LoadLGBMRuntime loads dumped LightGBM JSON models from modelsDir if present.
func LoadLGBMRuntime(modelsDir string) *LGBMRuntime {
	if modelsDir == "" {
		return nil
	}
	ls, err1 := loadLGBMFile(filepath.Join(modelsDir, "lgbm_landslide.json"))
	fl, err2 := loadLGBMFile(filepath.Join(modelsDir, "lgbm_flood.json"))
	if err1 != nil && err2 != nil {
		return nil
	}
	return &LGBMRuntime{Landslide: ls, Flood: fl}
}

func loadLGBMFile(path string) (*LGBMModel, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m LGBMModel
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return &m, nil
}
