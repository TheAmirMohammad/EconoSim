package sim

import (
	"context"
	"math"
	"sort"
	"sync"

	"github.com/econosim/econosim/internal/config"
	"github.com/google/uuid"
)

// MonteCarloConfig specifies parameters for stochastic sensitivity analysis.
type MonteCarloConfig struct {
	Iterations int     `json:"iterations"`
	Days       int     `json:"days"`
	Players    int     `json:"players"`
	BaseSeed   int64   `json:"base_seed"`
}

// MonteCarloResult captures aggregated empirical probability distributions.
type MonteCarloResult struct {
	Iterations             int       `json:"iterations"`
	MeanFinalSupply        float64   `json:"mean_final_supply"`
	P10FinalSupply         float64   `json:"p10_final_supply"`
	P50FinalSupply         float64   `json:"p50_final_supply"`
	P90FinalSupply         float64   `json:"p90_final_supply"`
	MeanFinalGini          float64   `json:"mean_final_gini"`
	ProbabilityInflationary float64  `json:"probability_inflationary"` // ratio > 1.05
	ProbabilityDeflationary float64  `json:"probability_deflationary"` // ratio < 0.95
	ProbabilityStable      float64   `json:"probability_stable"`       // 0.95 <= ratio <= 1.05
}

// RunMonteCarlo executes N parallel deterministic simulations and calculates empirical percentiles.
func RunMonteCarlo(ctx context.Context, econCfg *config.EconomyConfig, archs *config.ArchetypeCollection, mcCfg MonteCarloConfig) (*MonteCarloResult, error) {
	if mcCfg.Iterations <= 0 {
		mcCfg.Iterations = 20
	}
	if mcCfg.Days <= 0 {
		mcCfg.Days = 15
	}
	if mcCfg.Players <= 0 {
		mcCfg.Players = 100
	}

	type iterationOutcome struct {
		finalSupply float64
		finalGini   float64
		meanRatio   float64
	}

	results := make([]iterationOutcome, mcCfg.Iterations)
	errChan := make(chan error, mcCfg.Iterations)
	var wg sync.WaitGroup

	// Run iterations with worker limit
	sem := make(chan struct{}, 8)

	for i := 0; i < mcCfg.Iterations; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				errChan <- ctx.Err()
				return
			}

			iterSeed := mcCfg.BaseSeed + int64(idx*997)
			runID := uuid.New()
			engine, err := NewEngine(runID, econCfg, archs, iterSeed, mcCfg.Days, mcCfg.Players, nil)
			if err != nil {
				errChan <- err
				return
			}

			res, err := engine.Run(ctx)
			if err != nil {
				errChan <- err
				return
			}

			last := res.DailyMetrics[len(res.DailyMetrics)-1]
			var sumRatio float64
			for _, m := range res.DailyMetrics {
				sumRatio += m.SourceSinkRatio
			}
			meanRatio := sumRatio / float64(len(res.DailyMetrics))

			results[idx] = iterationOutcome{
				finalSupply: float64(last.MoneySupply),
				finalGini:   last.Gini,
				meanRatio:   meanRatio,
			}
		}(i)
	}

	wg.Wait()
	close(errChan)

	if len(errChan) > 0 {
		return nil, <-errChan
	}

	// Calculate statistics
	supplies := make([]float64, len(results))
	ginis := make([]float64, len(results))
	var totalSupply, totalGini float64
	var inflationaryCount, deflationaryCount, stableCount int

	for i, r := range results {
		supplies[i] = r.finalSupply
		ginis[i] = r.finalGini
		totalSupply += r.finalSupply
		totalGini += r.finalGini

		if r.meanRatio > 1.05 {
			inflationaryCount++
		} else if r.meanRatio < 0.95 {
			deflationaryCount++
		} else {
			stableCount++
		}
	}

	sort.Float64s(supplies)
	n := float64(len(results))

	p10Idx := int(math.Floor(0.10 * n))
	p50Idx := int(math.Floor(0.50 * n))
	p90Idx := int(math.Floor(0.90 * n))
	if p90Idx >= len(supplies) {
		p90Idx = len(supplies) - 1
	}

	return &MonteCarloResult{
		Iterations:             mcCfg.Iterations,
		MeanFinalSupply:        totalSupply / n,
		P10FinalSupply:         supplies[p10Idx],
		P50FinalSupply:         supplies[p50Idx],
		P90FinalSupply:         supplies[p90Idx],
		MeanFinalGini:          totalGini / n,
		ProbabilityInflationary: float64(inflationaryCount) / n,
		ProbabilityDeflationary: float64(deflationaryCount) / n,
		ProbabilityStable:      float64(stableCount) / n,
	}, nil
}
