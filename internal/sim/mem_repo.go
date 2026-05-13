package sim

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
)

// MemRepository is an in-memory implementation of sim.Repository for tests and standalone mode.
type MemRepository struct {
	mu           sync.RWMutex
	scenarios    map[uuid.UUID]*ScenarioRecord
	runs         map[uuid.UUID]*RunRecord
	dailyMetrics map[uuid.UUID][]DailyMetric
}

// NewMemRepository creates an initialized memory repository.
func NewMemRepository() *MemRepository {
	return &MemRepository{
		scenarios:    make(map[uuid.UUID]*ScenarioRecord),
		runs:         make(map[uuid.UUID]*RunRecord),
		dailyMetrics: make(map[uuid.UUID][]DailyMetric),
	}
}

func (m *MemRepository) SaveScenario(_ context.Context, sc *ScenarioRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.scenarios[sc.ID] = sc
	return nil
}

func (m *MemRepository) GetScenario(_ context.Context, id uuid.UUID) (*ScenarioRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	sc, ok := m.scenarios[id]
	if !ok {
		return nil, fmt.Errorf("scenario not found: %s", id)
	}
	return sc, nil
}

func (m *MemRepository) ListScenarios(_ context.Context) ([]*ScenarioRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	list := make([]*ScenarioRecord, 0, len(m.scenarios))
	for _, sc := range m.scenarios {
		list = append(list, sc)
	}
	return list, nil
}

func (m *MemRepository) CreateRun(_ context.Context, run *RunRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.runs[run.ID] = run
	return nil
}

func (m *MemRepository) GetRun(_ context.Context, id uuid.UUID) (*RunRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	r, ok := m.runs[id]
	if !ok {
		return nil, fmt.Errorf("run not found: %s", id)
	}
	return r, nil
}

func (m *MemRepository) ListRunsByScenario(_ context.Context, scenarioID uuid.UUID) ([]*RunRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var list []*RunRecord
	for _, r := range m.runs {
		if r.ScenarioID == scenarioID {
			list = append(list, r)
		}
	}
	return list, nil
}

func (m *MemRepository) PickQueuedRun(_ context.Context) (*RunRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.runs {
		if r.Status == "queued" {
			r.Status = "running"
			now := time.Now()
			r.StartedAt = &now
			return r, nil
		}
	}
	return nil, nil
}

func (m *MemRepository) UpdateRunStatus(_ context.Context, id uuid.UUID, status, ledgerHash, errMsg string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.runs[id]
	if !ok {
		return fmt.Errorf("run not found: %s", id)
	}
	r.Status = status
	r.LedgerHash = ledgerHash
	r.Error = errMsg
	now := time.Now()
	r.FinishedAt = &now
	return nil
}

func (m *MemRepository) SaveDailyMetrics(_ context.Context, runID uuid.UUID, metrics []DailyMetric) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.dailyMetrics[runID] = metrics
	return nil
}

func (m *MemRepository) GetDailyMetrics(_ context.Context, runID uuid.UUID) ([]DailyMetric, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	metrics, ok := m.dailyMetrics[runID]
	if !ok {
		return nil, fmt.Errorf("metrics not found for run %s", runID)
	}
	return metrics, nil
}
