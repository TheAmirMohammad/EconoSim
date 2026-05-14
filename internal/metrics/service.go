package metrics

import (
	"fmt"
	"math"
	"sort"

	"github.com/econosim/econosim/internal/sim"
	"github.com/google/uuid"
)

// HealthSeriesResponse represents full timeseries metrics for a scenario run.
type HealthSeriesResponse struct {
	ScenarioID uuid.UUID        `json:"scenario_id"`
	RunID      uuid.UUID        `json:"run_id"`
	Series     []sim.DailyMetric `json:"series"`
}

// ComparisonSummary contains statistical deltas between baseline and proposal runs.
type ComparisonSummary struct {
	BaselineRunID       uuid.UUID `json:"baseline_run_id"`
	ProposalRunID       uuid.UUID `json:"proposal_run_id"`
	SupplyGrowthDelta   float64   `json:"supply_growth_pct_delta"`
	MeanRatioDelta      float64   `json:"mean_ratio_delta"`
	FinalGiniDelta      float64   `json:"final_gini_delta"`
	TargetRatioDistance float64   `json:"target_ratio_distance"`
	Verdict             string    `json:"verdict"` // "improved", "no_change", "worse"
}

// CalculateGini computes the exact Gini inequality coefficient.
func CalculateGini(balances []int64) float64 {
	n := len(balances)
	if n <= 1 {
		return 0.0
	}

	sorted := make([]int64, n)
	copy(sorted, balances)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })

	var totalSum int64 = 0
	var weightedSum int64 = 0

	for i, b := range sorted {
		if b < 0 {
			b = 0
		}
		totalSum += b
		weightedSum += int64(i+1) * b
	}

	if totalSum == 0 {
		return 0.0
	}

	num := float64(2*weightedSum - int64(n+1)*totalSum)
	den := float64(int64(n) * totalSum)
	gini := num / den
	if gini < 0 {
		return 0.0
	}
	if gini > 1.0 {
		return 1.0
	}
	return gini
}

// CompareRuns computes aligned comparative metrics and generates an objective verdict.
func CompareRuns(baseRunID, propRunID uuid.UUID, baseline, proposal []sim.DailyMetric) (*ComparisonSummary, error) {
	if len(baseline) == 0 || len(proposal) == 0 {
		return nil, fmt.Errorf("both baseline and proposal series must be non-empty")
	}

	// Calculate baseline summary
	baseInitSupply := float64(baseline[0].MoneySupply)
	baseFinalSupply := float64(baseline[len(baseline)-1].MoneySupply)
	baseGrowth := 0.0
	if baseInitSupply > 0 {
		baseGrowth = (baseFinalSupply - baseInitSupply) / baseInitSupply
	}
	baseMeanRatio := meanSourceSinkRatio(baseline)
	baseFinalGini := baseline[len(baseline)-1].Gini

	// Calculate proposal summary
	propInitSupply := float64(proposal[0].MoneySupply)
	propFinalSupply := float64(proposal[len(proposal)-1].MoneySupply)
	propGrowth := 0.0
	if propInitSupply > 0 {
		propGrowth = (propFinalSupply - propInitSupply) / propInitSupply
	}
	propMeanRatio := meanSourceSinkRatio(proposal)
	propFinalGini := proposal[len(proposal)-1].Gini

	supplyGrowthDelta := propGrowth - baseGrowth
	meanRatioDelta := propMeanRatio - baseMeanRatio
	finalGiniDelta := propFinalGini - baseFinalGini

	// Objective: Target source/sink ratio is 1.0 (balanced economy).
	baseDistFrom1 := math.Abs(baseMeanRatio - 1.0)
	propDistFrom1 := math.Abs(propMeanRatio - 1.0)

	// Improvement criteria:
	// - Moves closer to ratio 1.0 by at least 0.05
	// - Or reduces runaway inflation/deflation without spiking Gini (> +0.05)
	verdict := "no_change"
	if propDistFrom1 < baseDistFrom1-0.05 && finalGiniDelta <= 0.05 {
		verdict = "improved"
	} else if propDistFrom1 > baseDistFrom1+0.05 || finalGiniDelta > 0.08 {
		verdict = "worse"
	}

	return &ComparisonSummary{
		BaselineRunID:       baseRunID,
		ProposalRunID:       propRunID,
		SupplyGrowthDelta:   supplyGrowthDelta,
		MeanRatioDelta:      meanRatioDelta,
		FinalGiniDelta:      finalGiniDelta,
		TargetRatioDistance: propDistFrom1,
		Verdict:             verdict,
	}, nil
}

func meanSourceSinkRatio(series []sim.DailyMetric) float64 {
	if len(series) == 0 {
		return 1.0
	}
	total := 0.0
	for _, m := range series {
		total += m.SourceSinkRatio
	}
	return total / float64(len(series))
}
