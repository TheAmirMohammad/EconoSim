package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/econosim/econosim/internal/config"
	"github.com/econosim/econosim/internal/sim"
	"github.com/google/uuid"
)

func main() {
	configPath := flag.String("config", "configs/economy.default.yaml", "Path to economy YAML config")
	archPath := flag.String("archetypes", "configs/archetypes.yaml", "Path to archetypes YAML config")
	seed := flag.Int64("seed", 42, "PRNG run seed")
	days := flag.Int("days", 30, "Simulated days")
	players := flag.Int("players", 500, "Simulated player count")
	flag.Parse()

	fmt.Printf("==> EconoSim: Initializing simulation (Seed=%d, Days=%d, Players=%d)...\n", *seed, *days, *players)

	econCfg, err := config.LoadEconomyConfig(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading economy config: %v\n", err)
		os.Exit(1)
	}

	archs, err := config.LoadArchetypes(*archPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading archetypes: %v\n", err)
		os.Exit(1)
	}

	runID := uuid.New()
	start := time.Now()

	engine, err := sim.NewEngine(runID, econCfg, archs, *seed, *days, *players, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error creating engine: %v\n", err)
		os.Exit(1)
	}

	res, err := engine.Run(context.Background())
	if err != nil {
		fmt.Fprintf(os.Stderr, "Simulation failed: %v\n", err)
		os.Exit(1)
	}

	elapsed := time.Since(start)
	lastMetric := res.DailyMetrics[len(res.DailyMetrics)-1]

	fmt.Println("\n=======================================================")
	fmt.Println("              ECONOSIM RUN SUMMARY                    ")
	fmt.Println("=======================================================")
	fmt.Printf("Run ID:             %s\n", res.RunID)
	fmt.Printf("Ledger Hash:        %s\n", res.LedgerHash)
	fmt.Printf("Simulated Days:     %d\n", res.Days)
	fmt.Printf("Player Count:       %d\n", res.PlayerCount)
	fmt.Printf("Execution Time:     %v (%.1f sim-days/sec)\n", elapsed, float64(res.Days)/elapsed.Seconds())
	fmt.Printf("Final Money Supply: %d gold\n", lastMetric.MoneySupply)
	fmt.Printf("Total Minted:       %d gold\n", lastMetric.Minted)
	fmt.Printf("Total Destroyed:    %d gold\n", lastMetric.Destroyed)
	fmt.Printf("Net Flow:           %d gold\n", lastMetric.NetFlow)
	fmt.Printf("Source/Sink Ratio:  %.3f\n", lastMetric.SourceSinkRatio)
	fmt.Printf("Final Gini:         %.4f\n", lastMetric.Gini)
	fmt.Printf("Velocity:           %.4f\n", lastMetric.Velocity)
	fmt.Println("=======================================================")
}
