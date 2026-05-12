package ledger

import (
	"errors"
	"math/rand/v2"
	"testing"
	"testing/quick"

	"github.com/google/uuid"
)

func TestLedgerBasicTransferAndOverdraft(t *testing.T) {
	runID := uuid.New()
	book := NewBook(runID)

	sourceID := int32(1)
	playerID := int32(2)
	sinkID := int32(3)

	book.RegisterAccount(sourceID, KindSource, "quest_reward", "")
	book.RegisterAccount(playerID, KindPlayer, "player_1", "casual")
	book.RegisterAccount(sinkID, KindSink, "shop_purchase", "")

	// 1. Player cannot transfer without funds
	_, err := book.Transfer(1, playerID, sinkID, CurrencyGold, 100, ReasonShopPurchase, 0)
	if !errors.Is(err, ErrOverdraft) {
		t.Fatalf("expected ErrOverdraft when player has 0 balance, got: %v", err)
	}

	// 2. Mint 500 gold from source to player
	_, err = book.Transfer(1, sourceID, playerID, CurrencyGold, 500, ReasonQuestReward, 0)
	if err != nil {
		t.Fatalf("minting failed: %v", err)
	}

	if bal := book.GetBalance(playerID, CurrencyGold); bal != 500 {
		t.Errorf("expected player balance 500, got %d", bal)
	}
	if bal := book.GetBalance(sourceID, CurrencyGold); bal != -500 {
		t.Errorf("expected source balance -500, got %d", bal)
	}

	// Check Invariant
	ok, playerTotal, minted, destroyed, invErr := book.Invariant(CurrencyGold)
	if !ok || invErr != nil {
		t.Fatalf("invariant broken: %v", invErr)
	}
	if playerTotal != 500 || minted != 500 || destroyed != 0 {
		t.Errorf("unexpected counts: playerTotal=%d, minted=%d, destroyed=%d", playerTotal, minted, destroyed)
	}

	// 3. Player spends 200 gold to sink
	_, err = book.Transfer(1, playerID, sinkID, CurrencyGold, 200, ReasonShopPurchase, 0)
	if err != nil {
		t.Fatalf("sink transfer failed: %v", err)
	}

	if bal := book.GetBalance(playerID, CurrencyGold); bal != 300 {
		t.Errorf("expected player balance 300, got %d", bal)
	}
	if bal := book.GetBalance(sinkID, CurrencyGold); bal != 200 {
		t.Errorf("expected sink balance 200, got %d", bal)
	}

	// Recheck Invariant
	ok, playerTotal, minted, destroyed, invErr = book.Invariant(CurrencyGold)
	if !ok || invErr != nil {
		t.Fatalf("invariant broken after spend: %v", invErr)
	}
	if playerTotal != 300 || minted != 500 || destroyed != 200 {
		t.Errorf("unexpected counts: playerTotal=%d, minted=%d, destroyed=%d", playerTotal, minted, destroyed)
	}
}

func TestPropertyRandomTransferSequencesPreserveInvariant(t *testing.T) {
	property := func(seed uint64) bool {
		runID := uuid.New()
		book := NewBook(runID)

		sourceID := int32(1)
		sinkID := int32(2)
		book.RegisterAccount(sourceID, KindSource, "source_1", "")
		book.RegisterAccount(sinkID, KindSink, "sink_1", "")

		numPlayers := 10
		for i := 1; i <= numPlayers; i++ {
			pID := int32(10 + i)
			book.RegisterAccount(pID, KindPlayer, "p", "casual")
		}

		pcg := rand.New(rand.NewPCG(seed, seed^0x55AA))

		// Execute 200 random operations
		for step := 0; step < 200; step++ {
			op := pcg.IntN(4)
			pID := int32(11 + pcg.IntN(numPlayers))
			amount := int64(1 + pcg.IntN(500))

			switch op {
			case 0: // Mint
				_, _ = book.Transfer(1, sourceID, pID, CurrencyGold, amount, ReasonQuestReward, 0)
			case 1: // Spend
				_, _ = book.Transfer(1, pID, sinkID, CurrencyGold, amount, ReasonShopPurchase, 0)
			case 2: // Player to player trade
				otherPID := int32(11 + pcg.IntN(numPlayers))
				if otherPID != pID {
					_, _ = book.Transfer(1, pID, otherPID, CurrencyGold, amount, ReasonPlayerTrade, 0)
				}
			case 3: // Overdraft attempt or invalid transfer
				_, _ = book.Transfer(1, pID, sinkID, CurrencyGold, amount*1000, ReasonShopPurchase, 0)
			}
		}

		ok, _, _, _, err := book.Invariant(CurrencyGold)
		return ok && err == nil
	}

	cfg := &quick.Config{MaxCount: 50}
	if err := quick.Check(property, cfg); err != nil {
		t.Fatalf("property test failed: %v", err)
	}
}

func TestLedgerHashDeterministic(t *testing.T) {
	runID := uuid.MustParse("00000000-0000-0000-0000-000000000001")

	runOnce := func() string {
		book := NewBook(runID)
		book.RegisterAccount(1, KindSource, "src", "")
		book.RegisterAccount(2, KindPlayer, "p1", "casual")
		book.RegisterAccount(3, KindSink, "snk", "")

		_, _ = book.Transfer(1, 1, 2, CurrencyGold, 100, ReasonQuestReward, 0)
		_, _ = book.Transfer(1, 2, 3, CurrencyGold, 40, ReasonShopPurchase, 0)
		_, _ = book.Transfer(2, 1, 2, CurrencyGold, 50, ReasonDailyLogin, 0)
		return book.LedgerHash()
	}

	h1 := runOnce()
	h2 := runOnce()
	if h1 != h2 {
		t.Fatalf("expected deterministic hash across identical runs, got %s vs %s", h1, h2)
	}
}
