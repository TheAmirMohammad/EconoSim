package sim

import (
	"context"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/econosim/econosim/internal/config"
	"github.com/google/uuid"
)

func loadTestConfigs(t *testing.T) (*config.EconomyConfig, *config.ArchetypeCollection) {
	t.Helper()
	econPath := filepath.Join("..", "..", "configs", "economy.default.yaml")
	econCfg, err := config.LoadEconomyConfig(econPath)
	if err != nil {
		t.Fatalf("loading economy config: %v", err)
	}

	archPath := filepath.Join("..", "..", "configs", "archetypes.yaml")
	archs, err := config.LoadArchetypes(archPath)
	if err != nil {
		t.Fatalf("loading archetypes: %v", err)
	}
	return econCfg, archs
}

func TestSimulationDeterminismAcrossGOMAXPROCS(t *testing.T) {
	econCfg, archs := loadTestConfigs(t)
	seed := int64(1337)
	days := 10
	players := 100
	fixedRunID := uuid.MustParse("00000000-0000-0000-0000-000000000042")

	runSim := func(procs int) string {
		orig := runtime.GOMAXPROCS(procs)
		defer runtime.GOMAXPROCS(orig)

		engine, err := NewEngine(fixedRunID, econCfg, archs, seed, days, players, nil)
		if err != nil {
			t.Fatalf("NewEngine: %v", err)
		}
		res, err := engine.Run(context.Background())
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		return res.LedgerHash
	}

	hash1 := runSim(1)
	hash2 := runSim(8)
	hash3 := runSim(4)

	if hash1 != hash2 {
		t.Fatalf("non-deterministic: hash(GOMAXPROCS=1)=%s != hash(GOMAXPROCS=8)=%s", hash1, hash2)
	}
	if hash1 != hash3 {
		t.Fatalf("non-deterministic: hash(GOMAXPROCS=1)=%s != hash(GOMAXPROCS=4)=%s", hash1, hash3)
	}
}

func TestSimulationDifferentSeedYieldsDifferentHash(t *testing.T) {
	econCfg, archs := loadTestConfigs(t)
	days := 5
	players := 50
	fixedRunID := uuid.MustParse("00000000-0000-0000-0000-000000000042")

	engine1, _ := NewEngine(fixedRunID, econCfg, archs, 42, days, players, nil)
	res1, err := engine1.Run(context.Background())
	if err != nil {
		t.Fatalf("Run 1 failed: %v", err)
	}

	engine2, _ := NewEngine(fixedRunID, econCfg, archs, 999, days, players, nil)
	res2, err := engine2.Run(context.Background())
	if err != nil {
		t.Fatalf("Run 2 failed: %v", err)
	}

	if res1.LedgerHash == res2.LedgerHash {
		t.Fatalf("expected different hashes for different seeds, both got %s", res1.LedgerHash)
	}
}

func TestArchetypeSanityGrinderEarnsMoreThanCasual(t *testing.T) {
	econCfg, archs := loadTestConfigs(t)
	runID := uuid.New()
	engine, err := NewEngine(runID, econCfg, archs, 2026, 20, 200, nil)
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}

	_, err = engine.Run(context.Background())
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	var grinderTotal int64 = 0
	var grinderCount int64 = 0
	var casualTotal int64 = 0
	var casualCount int64 = 0

	for _, p := range engine.players {
		bal := engine.book.GetBalance(p.ID, 1) // CurrencyGold = 1
		if p.Archetype == "grinder" {
			grinderTotal += bal
			grinderCount++
		} else if p.Archetype == "casual" {
			casualTotal += bal
			casualCount++
		}
	}

	if grinderCount == 0 || casualCount == 0 {
		t.Fatalf("expected both grinder and casual players in run")
	}

	avgGrinder := grinderTotal / grinderCount
	avgCasual := casualTotal / casualCount

	if avgGrinder <= avgCasual {
		t.Fatalf("archetype sanity violated: avg grinder gold (%d) should exceed avg casual gold (%d)", avgGrinder, avgCasual)
	}
}

func BenchmarkSim10kPlayers30Days(b *testing.B) {
	econPath := filepath.Join("..", "..", "configs", "economy.default.yaml")
	econCfg, err := config.LoadEconomyConfig(econPath)
	if err != nil {
		b.Fatalf("loading economy config: %v", err)
	}
	archPath := filepath.Join("..", "..", "configs", "archetypes.yaml")
	archs, err := config.LoadArchetypes(archPath)
	if err != nil {
		b.Fatalf("loading archetypes: %v", err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		runID := uuid.New()
		engine, err := NewEngine(runID, econCfg, archs, 42, 30, 10000, nil)
		if err != nil {
			b.Fatalf("NewEngine: %v", err)
		}
		_, err = engine.Run(context.Background())
		if err != nil {
			b.Fatalf("Run failed: %v", err)
		}
	}
}
