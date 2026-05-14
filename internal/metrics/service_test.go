package metrics

import (
	"math"
	"testing"

	"github.com/econosim/econosim/internal/ledger"
	"github.com/econosim/econosim/internal/sim"
	"github.com/google/uuid"
)

func TestGiniEqualBalancesIsZero(t *testing.T) {
	balances := []int64{100, 100, 100, 100, 100}
	gini := CalculateGini(balances)
	if math.Abs(gini-0.0) > 1e-9 {
		t.Fatalf("expected Gini for equal balances to be 0.0, got %f", gini)
	}
}

func TestGiniOneHolderMatchesFormula(t *testing.T) {
	n := 10
	balances := make([]int64, n)
	// One holder holds all 10,000, others hold 0
	balances[n-1] = 10000

	expectedGini := float64(n-1) / float64(n) // (10-1)/10 = 0.9
	actualGini := CalculateGini(balances)

	if math.Abs(actualGini-expectedGini) > 1e-6 {
		t.Fatalf("expected Gini of one holder to be %f, got %f", expectedGini, actualGini)
	}
}

func TestHandBuiltLedgerFixtureProducesExactFlows(t *testing.T) {
	runID := uuid.New()
	book := ledger.NewBook(runID)

	sourceID := int32(1)
	player1 := int32(10)
	player2 := int32(11)
	sinkID := int32(100)

	book.RegisterAccount(sourceID, ledger.KindSource, "quest_source", "")
	book.RegisterAccount(player1, ledger.KindPlayer, "p1", "casual")
	book.RegisterAccount(player2, ledger.KindPlayer, "p2", "grinder")
	book.RegisterAccount(sinkID, ledger.KindSink, "shop_sink", "")

	// Mint 1000 to p1, 2000 to p2
	_, _ = book.Transfer(1, sourceID, player1, ledger.CurrencyGold, 1000, ledger.ReasonQuestReward, 0)
	_, _ = book.Transfer(1, sourceID, player2, ledger.CurrencyGold, 2000, ledger.ReasonQuestReward, 0)

	// p1 spends 400, p2 spends 600
	_, _ = book.Transfer(1, player1, sinkID, ledger.CurrencyGold, 400, ledger.ReasonShopPurchase, 0)
	_, _ = book.Transfer(1, player2, sinkID, ledger.CurrencyGold, 600, ledger.ReasonShopPurchase, 0)

	ok, playerTotal, minted, destroyed, err := book.Invariant(ledger.CurrencyGold)
	if !ok || err != nil {
		t.Fatalf("invariant broken: %v", err)
	}

	if minted != 3000 {
		t.Errorf("expected minted 3000, got %d", minted)
	}
	if destroyed != 1000 {
		t.Errorf("expected destroyed 1000, got %d", destroyed)
	}
	if playerTotal != 2000 {
		t.Errorf("expected player total 2000, got %d", playerTotal)
	}
	if netFlow := minted - destroyed; netFlow != 2000 {
		t.Errorf("expected net flow 2000, got %d", netFlow)
	}

	ratio := float64(minted) / float64(destroyed)
	if math.Abs(ratio-3.0) > 1e-9 {
		t.Errorf("expected source sink ratio 3.0, got %f", ratio)
	}
}

func TestCompareRunsImprovedVerdict(t *testing.T) {
	run1 := uuid.New()
	run2 := uuid.New()

	// Baseline is heavily inflationary (ratio = 4.0)
	baseline := []sim.DailyMetric{
		{Day: 1, MoneySupply: 1000, SourceSinkRatio: 4.0, Gini: 0.25},
		{Day: 2, MoneySupply: 4000, SourceSinkRatio: 4.0, Gini: 0.26},
	}

	// Proposal is well-balanced (ratio = 1.05)
	proposal := []sim.DailyMetric{
		{Day: 1, MoneySupply: 1000, SourceSinkRatio: 1.05, Gini: 0.25},
		{Day: 2, MoneySupply: 1050, SourceSinkRatio: 1.05, Gini: 0.25},
	}

	cmp, err := CompareRuns(run1, run2, baseline, proposal)
	if err != nil {
		t.Fatalf("CompareRuns error: %v", err)
	}

	if cmp.Verdict != "improved" {
		t.Fatalf("expected verdict 'improved', got %s", cmp.Verdict)
	}
}
