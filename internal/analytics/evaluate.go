package analytics

import (
	"math"
	"math/rand"
)

const (
	DefaultWindowSize = 50
	DefaultThreshold  = 2.0
	SyntheticPoints   = 1000
)

type Evaluation struct {
	Points               int     `json:"points"`
	WindowSize           int     `json:"window_size"`
	InjectedAnomalies    int     `json:"injected_anomalies"`
	DetectedAnomalies    int     `json:"detected_anomalies"`
	TruePositives        int     `json:"true_positives"`
	FalsePositives       int     `json:"false_positives"`
	FalseNegatives       int     `json:"false_negatives"`
	MAPEPercent          float64 `json:"mape_percent"`
	RecallPercent        float64 `json:"recall_percent"`
	FalsePositivePercent float64 `json:"false_positive_percent"`
	Threshold            float64 `json:"threshold"`
}

// EvaluateSynthetic creates a deterministic baseline (low-amplitude sine wave
// plus Gaussian noise) and inserts known positive/negative outliers.
func EvaluateSynthetic(seed int64) Evaluation {
	const n = SyntheticPoints
	const windowSize = DefaultWindowSize
	rng := rand.New(rand.NewSource(seed))
	window := NewWindow(windowSize)
	truth := make(map[int]bool)

	for i := 100; i < n; i += 37 {
		truth[i] = true
	}

	result := Evaluation{Points: n, WindowSize: windowSize, InjectedAnomalies: len(truth), Threshold: DefaultThreshold}
	mapeSum := 0.0
	mapeCount := 0

	for i := 0; i < n; i++ {
		value := 100.0 + 2.0*math.Sin(2*math.Pi*float64(i)/200.0) + rng.NormFloat64()*0.8
		if truth[i] {
			if i%2 == 0 {
				value += 22
			} else {
				value -= 22
			}
		}

		if prediction, ok := window.Mean(); ok {
			mapeSum += math.Abs((prediction - value) / value)
			mapeCount++
		}

		score, ready := window.ZScore(value)
		detected := ready && math.Abs(score) > DefaultThreshold
		if ready {
			if truth[i] {
				if detected {
					result.TruePositives++
				} else {
					result.FalseNegatives++
				}
			} else if detected {
				result.FalsePositives++
			}
		}
		if detected {
			result.DetectedAnomalies++
		}
		window.Add(value)
	}

	if mapeCount > 0 {
		result.MAPEPercent = mapeSum / float64(mapeCount) * 100
	}
	if result.InjectedAnomalies > 0 {
		result.RecallPercent = float64(result.TruePositives) / float64(result.InjectedAnomalies) * 100
	}
	normalPoints := n - windowSize - result.InjectedAnomalies
	if normalPoints > 0 {
		result.FalsePositivePercent = float64(result.FalsePositives) / float64(normalPoints) * 100
	}
	return result
}
