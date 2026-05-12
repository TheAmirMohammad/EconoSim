-- +goose Up
CREATE TABLE IF NOT EXISTS scenarios (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    config JSONB NOT NULL,
    config_hash TEXT NOT NULL,
    parent_scenario_id UUID REFERENCES scenarios(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

DO $$ BEGIN
    CREATE TYPE run_status AS ENUM ('queued', 'running', 'succeeded', 'failed');
EXCEPTION
    WHEN duplicate_object THEN null;
END $$;

CREATE TABLE IF NOT EXISTS runs (
    id UUID PRIMARY KEY,
    scenario_id UUID NOT NULL REFERENCES scenarios(id) ON DELETE CASCADE,
    seed BIGINT NOT NULL,
    days INT NOT NULL,
    players INT NOT NULL,
    status run_status NOT NULL DEFAULT 'queued',
    ledger_hash TEXT NOT NULL DEFAULT '',
    error TEXT,
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_runs_scenario_id ON runs(scenario_id);
CREATE INDEX IF NOT EXISTS idx_runs_status ON runs(status);

-- +goose Down
DROP TABLE IF EXISTS runs;
DROP TYPE IF EXISTS run_status;
DROP TABLE IF EXISTS scenarios;
