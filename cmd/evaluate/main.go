package main

import (
	"encoding/json"
	"fmt"
	"os"

	"go-stream-analytics/internal/analytics"
)

func main() {
	result := analytics.EvaluateSynthetic(42)
	encoded, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(string(encoded))

	passed := result.MAPEPercent < 30 && result.RecallPercent >= 70 && result.FalsePositivePercent < 10
	if !passed {
		fmt.Fprintln(os.Stderr, "FAIL: synthetic quality thresholds were not met")
		os.Exit(1)
	}
	fmt.Println("PASS: MAPE < 30%, anomaly recall >= 70%, false positives < 10%")
}
