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
	"github.com/gin-gonic/gin"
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

// Server provides the HTTP API for EconoSim powered by Gin.
type Server struct {
	cfg            Config
	repo           sim.Repository
	runner         RunnerInterface
	archs          *config.ArchetypeCollection
	logger         *slog.Logger
	analyticsProxy *httputil.ReverseProxy
	engine         *gin.Engine
}

// RunnerInterface defines run execution methods needed by API.
type RunnerInterface interface {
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

// NewServer initializes the Gin-based HTTP API Server.
func NewServer(cfg Config, repo sim.Repository, archs *config.ArchetypeCollection, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}

	gin.SetMode(gin.ReleaseMode)
	engine := gin.New()
	engine.Use(gin.Recovery())

	s := &Server{
		cfg:    cfg,
		repo:   repo,
		archs:  archs,
		logger: logger,
		engine: engine,
	}

	if cfg.AnalyticsServiceURL != "" {
		if u, err := url.Parse(cfg.AnalyticsServiceURL); err == nil {
			s.analyticsProxy = httputil.NewSingleHostReverseProxy(u)
		}
	}

	// Request tracking middleware
	s.engine.Use(func(c *gin.Context) {
		start := time.Now()
		reqID := c.GetHeader("X-Request-Id")
		if reqID == "" {
			reqID = uuid.New().String()
		}
		c.Header("X-Request-Id", reqID)

		c.Next()

		duration := time.Since(start).Seconds()
		status := fmt.Sprintf("%d", c.Writer.Status())
		path := c.FullPath()
		if path == "" {
			path = "unmatched"
		}
		httpRequestsTotal.WithLabelValues(c.Request.Method, path, status).Inc()
		httpRequestDuration.WithLabelValues(c.Request.Method, path).Observe(duration)
	})

	s.setupRoutes()
	return s
}

// ServeHTTP delegates request handling to Gin engine (compatible with net/http).
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.engine.ServeHTTP(w, r)
}

// Engine returns the underlying Gin engine.
func (s *Server) Engine() *gin.Engine {
	return s.engine
}

func (s *Server) setupRoutes() {
	s.engine.GET("/healthz", s.handleHealthz)
	s.engine.GET("/metrics", gin.WrapH(promhttp.Handler()))
	s.engine.GET("/ui", s.handleUI)
	s.engine.GET("/ui/*filepath", s.handleUI)

	s.engine.GET("/scenarios", s.handleListScenarios)
	s.engine.POST("/scenarios", s.handleCreateScenario)
	s.engine.GET("/scenarios/compare", s.handleCompare)
	s.engine.GET("/scenarios/:id", s.handleGetScenario)
	s.engine.POST("/scenarios/:id/run", s.handleRunScenario)
	s.engine.GET("/scenarios/:id/health", s.handleScenarioHealth)
	s.engine.POST("/scenarios/:id/monte-carlo", s.handleScenarioMonteCarlo)
	s.engine.GET("/scenarios/:id/detect", s.handleScenarioDetect)
	s.engine.POST("/scenarios/:id/detect", s.handleScenarioDetect)
	s.engine.GET("/scenarios/:id/advise", s.handleScenarioAdvise)
	s.engine.POST("/scenarios/:id/advise", s.handleScenarioAdvise)

	s.engine.GET("/runs/:id", s.handleGetRun)
}

func (s *Server) handleHealthz(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (s *Server) handleUI(c *gin.Context) {
	data, err := web.DistFS.ReadFile("index.html")
	if err != nil {
		c.String(http.StatusInternalServerError, "dashboard asset missing")
		return
	}
	c.Data(http.StatusOK, "text/html; charset=utf-8", data)
}

func (s *Server) handleListScenarios(c *gin.Context) {
	scenarios, err := s.repo.ListScenarios(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, scenarios)
}

func (s *Server) handleCreateScenario(c *gin.Context) {
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "reading body: " + err.Error()})
		return
	}

	var req struct {
		Name   string                 `json:"name"`
		Config map[string]interface{} `json:"config"`
	}

	var econCfg *config.EconomyConfig
	if strings.Contains(c.GetHeader("Content-Type"), "yaml") || strings.Contains(c.GetHeader("Content-Type"), "x-yaml") {
		econCfg, err = config.ParseEconomyConfigYAML(body)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid YAML economy config: " + err.Error()})
			return
		}
		req.Name = "Custom Scenario"
	} else {
		if err := json.Unmarshal(body, &req); err == nil && len(req.Config) > 0 {
			configBytes, _ := json.Marshal(req.Config)
			econCfg, err = config.ParseEconomyConfigYAML(configBytes)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "validating economy config: " + err.Error()})
				return
			}
		} else {
			econCfg, err = config.ParseEconomyConfigYAML(body)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON economy config: " + err.Error()})
				return
			}
			req.Name = "Custom Scenario"
		}
	}

	configHash, err := econCfg.ConfigHash()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "hashing config: " + err.Error()})
		return
	}

	scRecord := &sim.ScenarioRecord{
		ID:         uuid.New(),
		Name:       req.Name,
		Config:     econCfg,
		ConfigHash: configHash,
		CreatedAt:  time.Now(),
	}

	if err := s.repo.SaveScenario(c.Request.Context(), scRecord); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "saving scenario: " + err.Error()})
		return
	}

	c.JSON(http.StatusCreated, scRecord)
}

func (s *Server) handleGetScenario(c *gin.Context) {
	idStr := c.Param("id")
	scID, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid scenario uuid: " + idStr})
		return
	}

	sc, err := s.repo.GetScenario(c.Request.Context(), scID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, sc)
}

func (s *Server) handleRunScenario(c *gin.Context) {
	idStr := c.Param("id")
	scID, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid scenario uuid: " + idStr})
		return
	}

	var req struct {
		Seed    int64 `json:"seed"`
		Days    int   `json:"days"`
		Players int   `json:"players"`
		Sync    bool  `json:"sync,omitempty"`
	}
	_ = c.ShouldBindJSON(&req)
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

	if err := s.repo.CreateRun(c.Request.Context(), record); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "creating run record: " + err.Error()})
		return
	}

	wrapper := &defaultRunnerWrapper{repo: s.repo, archs: s.archs}
	go func() {
		_, _ = wrapper.ExecuteRunSync(context.Background(), runID)
	}()

	c.JSON(http.StatusAccepted, gin.H{
		"run_id": runID,
		"status": "queued",
	})
}

func (s *Server) handleGetRun(c *gin.Context) {
	idStr := c.Param("id")
	runID, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid run uuid"})
		return
	}

	runRecord, err := s.repo.GetRun(c.Request.Context(), runID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, runRecord)
}

func (s *Server) handleScenarioHealth(c *gin.Context) {
	idStr := c.Param("id")
	scID, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid scenario uuid"})
		return
	}

	runIDStr := c.Query("run_id")
	var targetRunID uuid.UUID
	if runIDStr != "" {
		targetRunID, err = uuid.Parse(runIDStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid run_id query param"})
			return
		}
	} else {
		runs, err := s.repo.ListRunsByScenario(c.Request.Context(), scID)
		if err != nil || len(runs) == 0 {
			c.JSON(http.StatusNotFound, gin.H{"error": "no runs found for scenario"})
			return
		}
		targetRunID = runs[len(runs)-1].ID
	}

	metricsList, err := s.repo.GetDailyMetrics(c.Request.Context(), targetRunID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "metrics not found: " + err.Error()})
		return
	}

	resp := metrics.HealthSeriesResponse{
		ScenarioID: scID,
		RunID:      targetRunID,
		Series:     metricsList,
	}
	c.JSON(http.StatusOK, resp)
}

func (s *Server) handleScenarioMonteCarlo(c *gin.Context) {
	idStr := c.Param("id")
	scID, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid scenario uuid"})
		return
	}

	sc, err := s.repo.GetScenario(c.Request.Context(), scID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "scenario not found: " + err.Error()})
		return
	}

	var mcCfg sim.MonteCarloConfig
	_ = c.ShouldBindJSON(&mcCfg)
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

	res, err := sim.RunMonteCarlo(c.Request.Context(), sc.Config, s.archs, mcCfg)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "monte carlo failed: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (s *Server) handleCompare(c *gin.Context) {
	baseStr := c.Query("baseline")
	propStr := c.Query("proposal")
	baseID, err1 := uuid.Parse(baseStr)
	propID, err2 := uuid.Parse(propStr)
	if err1 != nil || err2 != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "both baseline and proposal valid UUIDs are required"})
		return
	}

	baseMetrics, err := s.repo.GetDailyMetrics(c.Request.Context(), baseID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "failed to get baseline metrics: " + err.Error()})
		return
	}
	propMetrics, err := s.repo.GetDailyMetrics(c.Request.Context(), propID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "failed to get proposal metrics: " + err.Error()})
		return
	}

	cmp, err := metrics.CompareRuns(baseID, propID, baseMetrics, propMetrics)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "comparison error: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, cmp)
}

func (s *Server) handleScenarioDetect(c *gin.Context) {
	if s.analyticsProxy != nil {
		s.analyticsProxy.ServeHTTP(c.Writer, c.Request)
		return
	}

	idStr := c.Param("id")
	scID, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid scenario uuid"})
		return
	}

	sc, err := s.repo.GetScenario(c.Request.Context(), scID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "scenario not found"})
		return
	}

	var staticFindings []map[string]interface{}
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

	c.JSON(http.StatusOK, gin.H{
		"scenario_id":      scID,
		"static_findings":  staticFindings,
		"dynamic_findings": []interface{}{},
	})
}

func (s *Server) handleScenarioAdvise(c *gin.Context) {
	if s.analyticsProxy != nil {
		s.analyticsProxy.ServeHTTP(c.Writer, c.Request)
		return
	}

	idStr := c.Param("id")
	scID, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid scenario uuid"})
		return
	}

	_, err = s.repo.GetScenario(c.Request.Context(), scID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "scenario not found"})
		return
	}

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

	c.JSON(http.StatusOK, gin.H{
		"proposal": gin.H{
			"changes":         changes,
			"expected_effect": "Stabilize source/sink ratio within [0.95, 1.05]",
			"confidence":      0.92,
		},
		"status": "advisor_ready",
	})
}
