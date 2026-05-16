package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/econosim/econosim/internal/config"
	"github.com/econosim/econosim/internal/sim"
	"github.com/google/uuid"
)

func setupTestServer(t *testing.T) (*Server, sim.Repository) {
	t.Helper()
	repo := sim.NewMemRepository()

	archPath := filepath.Join("..", "..", "configs", "archetypes.yaml")
	archs, err := config.LoadArchetypes(archPath)
	if err != nil {
		t.Fatalf("loading archetypes: %v", err)
	}

	econPath := filepath.Join("..", "..", "configs", "economy.default.yaml")
	econCfg, err := config.LoadEconomyConfig(econPath)
	if err != nil {
		t.Fatalf("loading economy config: %v", err)
	}

	hash, _ := econCfg.ConfigHash()
	scID := uuid.New()
	_ = repo.SaveScenario(context.Background(), &sim.ScenarioRecord{
		ID:         scID,
		Name:       "Test Scenario",
		Config:     econCfg,
		ConfigHash: hash,
		CreatedAt:  time.Now(),
	})

	srv := NewServer(Config{Port: "8080"}, repo, archs, nil)
	return srv, repo
}

func TestHealthzEndpoint(t *testing.T) {
	srv, _ := setupTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	w := httptest.NewRecorder()

	srv.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}
	var res map[string]string
	_ = json.Unmarshal(w.Body.Bytes(), &res)
	if res["status"] != "ok" {
		t.Errorf("expected status ok, got %v", res)
	}
}

func TestUIEndpointServesDashboard(t *testing.T) {
	srv, _ := setupTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/ui", nil)
	w := httptest.NewRecorder()

	srv.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}
	if !bytes.Contains(w.Body.Bytes(), []byte("EconoSim")) {
		t.Errorf("dashboard HTML missing expected title")
	}
}

func TestCreateScenarioAndRunLifecycle(t *testing.T) {
	srv, repo := setupTestServer(t)

	// List scenarios
	scList, err := repo.ListScenarios(context.Background())
	if err != nil || len(scList) == 0 {
		t.Fatalf("expected existing test scenario")
	}
	scID := scList[0].ID

	// Run scenario
	runPayload := map[string]interface{}{
		"seed":    42,
		"days":    5,
		"players": 50,
	}
	body, _ := json.Marshal(runPayload)
	req := httptest.NewRequest(http.MethodPost, "/scenarios/"+scID.String()+"/run", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	srv.ServeHTTP(w, req)
	if w.Code != http.StatusAccepted {
		t.Fatalf("expected status 202 Accepted, got %d: %s", w.Code, w.Body.String())
	}

	var runResp map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &runResp)
	runIDStr := runResp["run_id"].(string)
	runID := uuid.MustParse(runIDStr)

	// Wait briefly for synchronous runner wrapper to finish
	time.Sleep(100 * time.Millisecond)

	// GET /runs/{id}
	reqGet := httptest.NewRequest(http.MethodGet, "/runs/"+runID.String(), nil)
	wGet := httptest.NewRecorder()
	srv.ServeHTTP(wGet, reqGet)

	if wGet.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", wGet.Code)
	}

	// GET /scenarios/{id}/health
	reqHealth := httptest.NewRequest(http.MethodGet, "/scenarios/"+scID.String()+"/health?run_id="+runID.String(), nil)
	wHealth := httptest.NewRecorder()
	srv.ServeHTTP(wHealth, reqHealth)

	if wHealth.Code != http.StatusOK {
		t.Fatalf("expected status 200 for health, got %d: %s", wHealth.Code, wHealth.Body.String())
	}
}
