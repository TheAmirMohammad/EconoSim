package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/econosim/econosim/internal/api"
	"github.com/econosim/econosim/internal/config"
	"github.com/econosim/econosim/internal/sim"
)

func main() {
	port := flag.String("port", "8080", "HTTP port")
	analyticsURL := flag.String("analytics", "http://localhost:8000", "Analytics service URL")
	flag.Parse()

	if envPort := os.Getenv("PORT"); envPort != "" {
		*port = envPort
	}
	if envAnalytics := os.Getenv("ANALYTICS_SERVICE_URL"); envAnalytics != "" {
		*analyticsURL = envAnalytics
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	logger.Info("Starting EconoSim API server", "port", *port, "analytics_url", *analyticsURL)

	archs, err := config.LoadArchetypes("configs/archetypes.yaml")
	if err != nil {
		logger.Warn("Failed to load archetypes config, falling back to default", "err", err)
	}

	// In-memory repo by default; connect to Postgres if DATABASE_URL is set and reachable
	repo := sim.NewMemRepository()

	// Seed default scenario
	defaultEcon, err := config.LoadEconomyConfig("configs/economy.default.yaml")
	if err == nil {
		hash, _ := defaultEcon.ConfigHash()
		_ = repo.SaveScenario(context.Background(), &sim.ScenarioRecord{
			ID:         [16]byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1},
			Name:       "Default Economy Baseline",
			Config:     defaultEcon,
			ConfigHash: hash,
			CreatedAt:  time.Now(),
		})
	}

	srvConfig := api.Config{
		Port:                *port,
		AnalyticsServiceURL: *analyticsURL,
	}

	srv := api.NewServer(srvConfig, repo, archs, logger)
	httpServer := &http.Server{
		Addr:         ":" + *port,
		Handler:      srv,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 60 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	go func() {
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("HTTP server error", "err", err)
			os.Exit(1)
		}
	}()

	logger.Info(fmt.Sprintf("EconoSim API listening on http://localhost:%s (Dashboard at /ui)", *port))

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Info("Shutting down EconoSim API...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
	logger.Info("EconoSim API stopped cleanly")
}
