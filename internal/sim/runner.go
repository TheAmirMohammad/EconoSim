package sim

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/econosim/econosim/internal/config"
	"github.com/google/uuid"
)

// RunRecord represents a simulation run job in storage.
type RunRecord struct {
	ID          uuid.UUID
	ScenarioID  uuid.UUID
	Seed        int64
	Days        int
	Players     int
	Status      string
	LedgerHash  string
	Error       string
	StartedAt   *time.Time
	FinishedAt  *time.Time
}

// ScenarioRecord stores scenario definition.
type ScenarioRecord struct {
	ID               uuid.UUID
	Name             string
	Config           *config.EconomyConfig
	ConfigHash       string
	ParentScenarioID *uuid.UUID
	CreatedAt        time.Time
}

// Repository abstracts scenario and run persistence.
type Repository interface {
	SaveScenario(ctx context.Context, sc *ScenarioRecord) error
	GetScenario(ctx context.Context, id uuid.UUID) (*ScenarioRecord, error)
	ListScenarios(ctx context.Context) ([]*ScenarioRecord, error)
	CreateRun(ctx context.Context, run *RunRecord) error
	GetRun(ctx context.Context, id uuid.UUID) (*RunRecord, error)
	ListRunsByScenario(ctx context.Context, scenarioID uuid.UUID) ([]*RunRecord, error)
	PickQueuedRun(ctx context.Context) (*RunRecord, error)
	UpdateRunStatus(ctx context.Context, id uuid.UUID, status, ledgerHash, errMsg string) error
	SaveDailyMetrics(ctx context.Context, runID uuid.UUID, metrics []DailyMetric) error
	GetDailyMetrics(ctx context.Context, runID uuid.UUID) ([]DailyMetric, error)
}

// Runner manages worker pools processing queued simulation runs.
type Runner struct {
	repo       Repository
	archetypes *config.ArchetypeCollection
	workers    int
	stopCh     chan struct{}
	wg         sync.WaitGroup
}

// NewRunner creates a worker pool runner.
func NewRunner(repo Repository, archs *config.ArchetypeCollection, workers int) *Runner {
	if workers <= 0 {
		workers = 4
	}
	return &Runner{
		repo:       repo,
		archetypes: archs,
		workers:    workers,
		stopCh:     make(chan struct{}),
	}
}

// Start launches background workers.
func (r *Runner) Start(ctx context.Context) {
	for i := 0; i < r.workers; i++ {
		r.wg.Add(1)
		go r.workerLoop(ctx)
	}
}

// Stop gracefully terminates workers.
func (r *Runner) Stop() {
	close(r.stopCh)
	r.wg.Wait()
}

func (r *Runner) workerLoop(ctx context.Context) {
	defer r.wg.Done()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-r.stopCh:
			return
		case <-ctx.Done():
			return
		case <-ticker.C:
			runJob, err := r.repo.PickQueuedRun(ctx)
			if err != nil || runJob == nil {
				continue
			}
			r.executeRun(ctx, runJob)
		}
	}
}

func (r *Runner) executeRun(ctx context.Context, runJob *RunRecord) {
	sc, err := r.repo.GetScenario(ctx, runJob.ScenarioID)
	if err != nil {
		_ = r.repo.UpdateRunStatus(ctx, runJob.ID, "failed", "", fmt.Sprintf("get scenario failed: %v", err))
		return
	}

	engine, err := NewEngine(runJob.ID, sc.Config, r.archetypes, runJob.Seed, runJob.Days, runJob.Players, nil)
	if err != nil {
		_ = r.repo.UpdateRunStatus(ctx, runJob.ID, "failed", "", fmt.Sprintf("create engine failed: %v", err))
		return
	}

	result, err := engine.Run(ctx)
	if err != nil {
		_ = r.repo.UpdateRunStatus(ctx, runJob.ID, "failed", "", fmt.Sprintf("simulation failed: %v", err))
		return
	}

	_ = r.repo.SaveDailyMetrics(ctx, runJob.ID, result.DailyMetrics)
	_ = r.repo.UpdateRunStatus(ctx, runJob.ID, "succeeded", result.LedgerHash, "")
}
