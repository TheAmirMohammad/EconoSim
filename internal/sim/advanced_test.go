package sim

import (
	"context"
	"testing"
)

func TestAutomatedMarketMakerSwaps(t *testing.T) {
	// Pool with 1,000,000 Gold and 10,000 Gems (spot price = 100 gold/gem)
	amm := NewAutomatedMarketMaker(1000000, 10000, 30) // 30 bps fee

	spotInit := amm.SpotPriceGoldPerGem()
	if spotInit != 100.0 {
		t.Fatalf("expected spot price 100.0, got %f", spotInit)
	}

	// Swap 10,000 gold for gems
	gemsOut, feeGold, err := amm.SwapGoldForGems(10000)
	if err != nil {
		t.Fatalf("swap gold for gems failed: %v", err)
	}
	if gemsOut <= 0 {
		t.Errorf("expected positive gems out, got %d", gemsOut)
	}
	if feeGold != 30 { // 10000 * 30 / 10000 = 30 gold
		t.Errorf("expected fee 30 gold, got %d", feeGold)
	}

	// Spot price should have increased because gems were withdrawn and gold deposited
	spotAfter := amm.SpotPriceGoldPerGem()
	if spotAfter <= spotInit {
		t.Errorf("spot price should increase after buying gems, got %f <= %f", spotAfter, spotInit)
	}

	// Swap gems back for gold
	goldOut, feeGems, err := amm.SwapGemsForGold(gemsOut)
	if err != nil {
		t.Fatalf("swap gems back failed: %v", err)
	}
	if goldOut <= 0 {
		t.Errorf("expected positive gold out, got %d", goldOut)
	}
	if feeGems < 0 {
		t.Errorf("fee cannot be negative, got %d", feeGems)
	}
}

func TestMonteCarloAnalysis(t *testing.T) {
	econCfg, archs := loadTestConfigs(t)
	mcCfg := MonteCarloConfig{
		Iterations: 5,
		Days:       5,
		Players:    50,
		BaseSeed:   12345,
	}

	res, err := RunMonteCarlo(context.Background(), econCfg, archs, mcCfg)
	if err != nil {
		t.Fatalf("RunMonteCarlo failed: %v", err)
	}

	if res.Iterations != 5 {
		t.Errorf("expected 5 iterations, got %d", res.Iterations)
	}
	if res.MeanFinalSupply <= 0 {
		t.Errorf("expected positive mean supply, got %f", res.MeanFinalSupply)
	}
	if res.P10FinalSupply > res.P90FinalSupply {
		t.Errorf("p10 (%f) cannot exceed p90 (%f)", res.P10FinalSupply, res.P90FinalSupply)
	}
}
