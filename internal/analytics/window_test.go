package analytics

import (
	"math"
	"testing"
)

func TestWindowMeanAndRingBuffer(t *testing.T) {
	w := NewWindow(3)
	if _, ok := w.Mean(); ok {
		t.Fatal("empty window must not have a mean")
	}
	w.Add(10)
	w.Add(20)
	w.Add(30)
	mean, ok := w.Mean()
	if !ok || mean != 20 {
		t.Fatalf("expected mean 20, got %v (ok=%v)", mean, ok)
	}
	w.Add(40)
	mean, _ = w.Mean()
	if mean != 30 {
		t.Fatalf("expected rolling mean 30 after overwrite, got %v", mean)
	}
}

func TestZScoreRequiresFullWindow(t *testing.T) {
	w := NewWindow(3)
	w.Add(10)
	if _, ready := w.ZScore(100); ready {
		t.Fatal("score must not be ready before warm-up")
	}
	w.Add(11)
	w.Add(9)
	score, ready := w.ZScore(30)
	if !ready || math.Abs(score) < 2 {
		t.Fatalf("expected an outlier score, got %v (ready=%v)", score, ready)
	}
}

func TestSyntheticEvaluationMeetsTargets(t *testing.T) {
	result := EvaluateSynthetic(42)
	if result.MAPEPercent >= 30 {
		t.Fatalf("MAPE must be below 30%%, got %.2f%%", result.MAPEPercent)
	}
	if result.RecallPercent < 70 {
		t.Fatalf("recall must be at least 70%%, got %.2f%%", result.RecallPercent)
	}
	if result.FalsePositivePercent >= 10 {
		t.Fatalf("false positive rate must be below 10%%, got %.2f%%", result.FalsePositivePercent)
	}
}
