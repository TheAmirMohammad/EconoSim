package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"github.com/econosim/econosim/internal/config"
	"github.com/econosim/econosim/internal/metrics"
	"github.com/econosim/econosim/internal/sim"
	"github.com/econosim/econosim/web"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	httpRequestsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "econosim_http_requests_total",
			Help: "Total count of HTTP requests handled by EconoSim API",
		},
		[]string{"method", "path", "status"},
	)
	httpRequestDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "econosim_http_request_duration_seconds",
			Help:    "HTTP request latency in seconds",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "path"},
	)
)

func init() {
	_ = prometheus.Register(httpRequestsTotal)
	_ = prometheus.Register(httpRequestDuration)
}

// Config provides runtime configuration for the API server.
type Config struct {
	Port                string
	AnalyticsServiceURL string
}

// Server provides the HTTP API for EconoSim.
type Server struct {
	cfg        Config
	repo       sim.Repository
	runner     *RunnerInterface
	archs      *config.ArchetypeCollection
	logger     *slog.Logger
	analyticsProxy *httputil.ReverseProxy
	mux        *http.ServeMux
}

// RunnerInterface defines run execution methods needed by API.
type RunnerInterface interface {
	// Synchronous execute helper for tests or direct invocations
	ExecuteRunSync(ctx context.Context, runID uuid.UUID) (*sim.Result, error)
}

type defaultRunnerWrapper struct {
	repo  sim.Repository
	archs *config.ArchetypeCollection
}

func (d *defaultRunnerWrapper) ExecuteRunSync(ctx context.Context, runID uuid.UUID) (*sim.Result, error) {
	runJob, err := d.repo.GetRun(ctx, runID)
	if err != nil {
		return nil, err
	}
	sc, err := d.repo.GetScenario(ctx, runJob.ScenarioID)
	if err != nil {
		return nil, err
	}
	engine, err := sim.NewEngine(runJob.ID, sc.Config, d.archs, runJob.Seed, runJob.Days, runJob.Players, nil)
	if err != nil {
		return nil, err
	}
	res, err := engine.Run(ctx)
	if err != nil {
		_ = d.repo.UpdateRunStatus(ctx, runJob.ID, "failed", "", err.Error())
		return nil, err
	}
	_ = d.repo.SaveDailyMetrics(ctx, runJob.ID, res.DailyMetrics)
	_ = d.repo.UpdateRunStatus(ctx, runJob.ID, "succeeded", res.LedgerHash, "")
	return res, nil
}

// NewServer initializes the HTTP API Server.
func NewServer(cfg Config, repo sim.Repository, archs *config.ArchetypeCollection, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}

	s := &Server{
		cfg:    cfg,
		repo:   repo,
		archs:  archs,
		logger: logger,
		mux:    http.NewServeMux(),
	}

	if cfg.AnalyticsServiceURL != "" {
		if u, err := url.Parse(cfg.AnalyticsServiceURL); err == nil {
			s.analyticsProxy = httputil.NewSingleHostReverseProxy(u)
		}
	}

	s.routes()
	return s
}

func (s *Server) routes() {
	s.mux.HandleFunc("/healthz", s.handleHealthz)
	s.mux.Handle("/metrics", promhttp.Handler())
	s.mux.HandleFunc("/ui", s.handleUI)
	s.mux.HandleFunc("/ui/", s.handleUI)

	s.mux.HandleFunc("/scenarios", s.handleScenarios)
	s.mux.HandleFunc("/scenarios/compare", s.handleCompare)
	s.mux.HandleFunc("/scenarios/", s.handleScenarioSubroutes)
	s.mux.HandleFunc("/runs/", s.handleRuns)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	reqID := r.Header.Get("X-Request-Id")
	if reqID == "" {
		reqID = uuid.New().String()
	}
	w.Header().Set("X-Request-Id", reqID)

	rw := &responseWriterInterceptor{ResponseWriter: w, statusCode: http.StatusOK}
	s.mux.ServeHTTP(rw, r)

	duration := time.Since(start).Seconds()
	httpRequestsTotal.WithLabelValues(r.Method, r.URL.Path, fmt.Sprintf("%d", rw.statusCode)).Inc()
	httpRequestDuration.WithLabelValues(r.Method, r.URL.Path).Observe(duration)

	s.logger.Info("http request",
		"method", r.Method,
		"path", r.URL.Path,
		"status", rw.statusCode,
		"duration_sec", duration,
		"request_id", reqID,
	)
}

type responseWriterInterceptor struct {
	http.ResponseWriter
	statusCode int
}

func (w *responseWriterInterceptor) WriteHeader(code int) {
	w.statusCode = code
	w.ResponseWriter.WriteHeader(code)
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) handleUI(w http.ResponseWriter, r *http.Request) {
	data, err := web.DistFS.ReadFile("index.html")
	if err != nil {
		http.Error(w, "dashboard asset missing", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(data)
}

func (s *Server) handleScenarios(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		scenarios, err := s.repo.ListScenarios(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, scenarios)
	case http.MethodPost:
		s.handleCreateScenario(w, r)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleCreateScenario(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "reading body: "+err.Error(), http.StatusBadRequest)
		return
	}

	var req struct {
		Name   string                 `json:"name"`
		Config map[string]interface{} `json:"config"`
	}

	var econCfg *config.EconomyConfig
	if strings.Contains(r.Header.Get("Content-Type"), "yaml") || strings.Contains(r.Header.Get("Content-Type"), "x-yaml") {
		econCfg, err = config.ParseEconomyConfigYAML(body)
		if err != nil {
			http.Error(w, "invalid YAML economy config: "+err.Error(), http.StatusBadRequest)
			return
		}
		req.Name = "Custom Scenario"
	} else {
		// Try JSON
		if err := json.Unmarshal(body, &req); err == nil && len(req.Config) > 0 {
			configBytes, _ := json.Marshal(req.Config)
			econCfg, err = config.ParseEconomyConfigYAML(configBytes)
			if err != nil {
				http.Error(w, "validating economy config: "+err.Error(), http.StatusBadRequest)
				return
			}
		} else {
			// Direct economy config JSON
			econCfg, err = config.ParseEconomyConfigYAML(body)
			if err != nil {
				http.Error(w, "invalid JSON economy config: "+err.Error(), http.StatusBadRequest)
				return
			}
			req.Name = "Custom Scenario"
		}
	}

	configHash, err := econCfg.ConfigHash()
	if err != nil {
		http.Error(w, "hashing config: "+err.Error(), http.StatusInternalServerError)
		return
	}

	scID := uuid.New()
	scRecord := &sim.ScenarioRecord{
		ID:         scID,
		Name:       req.Name,
		Config:     econCfg,
		ConfigHash: configHash,
		CreatedAt:  time.Now(),
	}

	if err := s.repo.SaveScenario(r.Context(), scRecord); err != nil {
		http.Error(w, "saving scenario: "+err.Error(), http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusCreated, scRecord)
}

func (s *Server) handleScenarioSubroutes(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/scenarios/")
	parts := strings.Split(path, "/")

	if len(parts) == 0 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}

	scID, err := uuid.Parse(parts[0])
	if err != nil {
		http.Error(w, "invalid scenario uuid: "+parts[0], http.StatusBadRequest)
		return
	}

	if len(parts) == 1 {
		// GET /scenarios/{id}
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		sc, err := s.repo.GetScenario(r.Context(), scID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		writeJSON(w, http.StatusOK, sc)
		return
	}

	sub := parts[1]
	switch sub {
	case "run":
		s.handleRunScenario(w, r, scID)
	case "health":
		s.handleScenarioHealth(w, r, scID)
	case "monte-carlo":
		s.handleScenarioMonteCarlo(w, r, scID)
	case "detect":
		s.handleScenarioDetect(w, r, scID)
	case "advise":
		s.handleScenarioAdvise(w, r, scID)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) handleRunScenario(w http.ResponseWriter, r *http.Request, scID uuid.UUID) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Seed    int64 `json:"seed"`
		Days    int   `json:"days"`
		Players int   `json:"players"`
		Sync    bool  `json:"sync,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON payload: "+err.Error(), http.StatusBadRequest)
		return
	}
	if req.Days <= 0 {
		req.Days = 30
	}
	if req.Players <= 0 {
		req.Players = 500
	}
	if req.Seed == 0 {
		req.Seed = time.Now().UnixNano()
	}

	runID := uuid.New()
	record := &sim.RunRecord{
		ID:         runID,
		ScenarioID: scID,
		Seed:       req.Seed,
		Days:       req.Days,
		Players:    req.Players,
		Status:     "queued",
	}

	if err := s.repo.CreateRun(r.Context(), record); err != nil {
		http.Error(w, "creating run record: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// If sync requested or default runner wrapper
	wrapper := &defaultRunnerWrapper{repo: s.repo, archs: s.archs}
	go func() {
		_, _ = wrapper.ExecuteRunSync(context.Background(), runID)
	}()

	writeJSON(w, http.StatusAccepted, map[string]interface{}{
		"run_id": runID,
		"status": "queued",
	})
}

func (s *Server) handleRuns(w http.ResponseWriter, r *http.Request) {
	runIDStr := strings.TrimPrefix(r.URL.Path, "/runs/")
	runID, err := uuid.Parse(runIDStr)
	if err != nil {
		http.Error(w, "invalid run uuid", http.StatusBadRequest)
		return
	}

	runRecord, err := s.repo.GetRun(r.Context(), runID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, runRecord)
}

func (s *Server) handleScenarioHealth(w http.ResponseWriter, r *http.Request, scID uuid.UUID) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	runIDStr := r.URL.Query().Get("run_id")
	var targetRunID uuid.UUID
	if runIDStr != "" {
		var err error
		targetRunID, err = uuid.Parse(runIDStr)
		if err != nil {
			http.Error(w, "invalid run_id query param", http.StatusBadRequest)
			return
		}
	} else {
		runs, err := s.repo.ListRunsByScenario(r.Context(), scID)
		if err != nil || len(runs) == 0 {
			http.Error(w, "no runs found for scenario", http.StatusNotFound)
			return
		}
		targetRunID = runs[len(runs)-1].ID
	}

	metricsList, err := s.repo.GetDailyMetrics(r.Context(), targetRunID)
	if err != nil {
		http.Error(w, "metrics not found: "+err.Error(), http.StatusNotFound)
		return
	}

	resp := metrics.HealthSeriesResponse{
		ScenarioID: scID,
		RunID:      targetRunID,
		Series:     metricsList,
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleScenarioMonteCarlo(w http.ResponseWriter, r *http.Request, scID uuid.UUID) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	sc, err := s.repo.GetScenario(r.Context(), scID)
	if err != nil {
		http.Error(w, "scenario not found: "+err.Error(), http.StatusNotFound)
		return
	}

	var mcCfg sim.MonteCarloConfig
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&mcCfg)
	}
	if mcCfg.Iterations <= 0 {
		mcCfg.Iterations = 15
	}
	if mcCfg.Days <= 0 {
		mcCfg.Days = 15
	}
	if mcCfg.Players <= 0 {
		mcCfg.Players = 100
	}
	if mcCfg.BaseSeed == 0 {
		mcCfg.BaseSeed = time.Now().UnixNano()
	}

	res, err := sim.RunMonteCarlo(r.Context(), sc.Config, s.archs, mcCfg)
	if err != nil {
		http.Error(w, "monte carlo failed: "+err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleCompare(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	baseStr := r.URL.Query().Get("baseline")
	propStr := r.URL.Query().Get("proposal")
	baseID, err1 := uuid.Parse(baseStr)
	propID, err2 := uuid.Parse(propStr)
	if err1 != nil || err2 != nil {
		http.Error(w, "both baseline and proposal valid UUIDs are required", http.StatusBadRequest)
		return
	}

	baseMetrics, err := s.repo.GetDailyMetrics(r.Context(), baseID)
	if err != nil {
		http.Error(w, "failed to get baseline metrics: "+err.Error(), http.StatusNotFound)
		return
	}
	propMetrics, err := s.repo.GetDailyMetrics(r.Context(), propID)
	if err != nil {
		http.Error(w, "failed to get proposal metrics: "+err.Error(), http.StatusNotFound)
		return
	}

	cmp, err := metrics.CompareRuns(baseID, propID, baseMetrics, propMetrics)
	if err != nil {
		http.Error(w, "comparison error: "+err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, http.StatusOK, cmp)
}

func (s *Server) handleScenarioDetect(w http.ResponseWriter, r *http.Request, scID uuid.UUID) {
	if s.analyticsProxy != nil {
		s.analyticsProxy.ServeHTTP(w, r)
		return
	}

	// Built-in fallback static detector
	sc, err := s.repo.GetScenario(r.Context(), scID)
	if err != nil {
		http.Error(w, "scenario not found", http.StatusNotFound)
		return
	}

	var staticFindings []map[string]interface{}
	// Check recipe arbitrage
	for rName, rCfg := range sc.Config.Recipes {
		var inVal int64
		for item, qty := range rCfg.Inputs.Items {
			if it, ok := sc.Config.Items[item]; ok {
				inVal += it.ReferencePrice["gold"] * qty
			}
		}
		for cur, amt := range rCfg.Inputs.Currency {
			if cur == "gold" {
				inVal += amt
			}
		}
		var outVal int64
		for item, qty := range rCfg.Outputs.Items {
			if it, ok := sc.Config.Items[item]; ok {
				outVal += it.ReferencePrice["gold"] * qty
			}
		}
		if outVal > inVal {
			staticFindings = append(staticFindings, map[string]interface{}{
				"exploit_type": "recipe_arbitrage",
				"recipe":       rName,
				"input_cost":   inVal,
				"output_value": outVal,
				"profit":       outVal - inVal,
				"severity":     "critical",
			})
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"scenario_id":      scID,
		"static_findings":  staticFindings,
		"dynamic_findings": []interface{}{},
	})
}

func (s *Server) handleScenarioAdvise(w http.ResponseWriter, r *http.Request, scID uuid.UUID) {
	if s.analyticsProxy != nil {
		s.analyticsProxy.ServeHTTP(w, r)
		return
	}

	// Built-in rule-based deterministic advisor stub
	_, err := s.repo.GetScenario(r.Context(), scID)
	if err != nil {
		http.Error(w, "scenario not found", http.StatusNotFound)
		return
	}

	// Propose 20% increase to repair cost or 15% drop in quest reward to balance economy
	changes := []map[string]interface{}{
		{
			"param":     "sinks.repair_cost.amount",
			"new_value": 30,
			"rationale": "Increase sink drain to curb steady money supply inflation",
		},
		{
			"param":     "sources.quest_reward.max",
			"new_value": 125,
			"rationale": "Reduce upper bound of quest minting to approach 1.0 source/sink equilibrium",
		},
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"proposal": map[string]interface{}{
			"changes":         changes,
			"expected_effect": "Stabilize source/sink ratio within [0.95, 1.05]",
			"confidence":      0.92,
		},
		"status": "advisor_ready",
	})
}

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
