-- +goose Up
DO $$ BEGIN
    CREATE TYPE account_kind AS ENUM ('player', 'source', 'sink');
EXCEPTION
    WHEN duplicate_object THEN null;
END $$;

CREATE TABLE IF NOT EXISTS accounts (
    run_id UUID NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
    account_id INT NOT NULL,
    kind account_kind NOT NULL,
    ref TEXT NOT NULL,
    archetype TEXT,
    PRIMARY KEY (run_id, account_id)
);

CREATE TABLE IF NOT EXISTS ledger_entries (
    run_id UUID NOT NULL,
    seq BIGINT NOT NULL,
    day INT NOT NULL,
    from_account INT NOT NULL,
    to_account INT NOT NULL,
    currency SMALLINT NOT NULL,
    amount BIGINT NOT NULL CHECK (amount > 0),
    reason SMALLINT NOT NULL,
    ref_id INT NOT NULL DEFAULT 0,
    PRIMARY KEY (run_id, seq)
);

CREATE INDEX IF NOT EXISTS idx_ledger_entries_run_day ON ledger_entries(run_id, day);

CREATE TABLE IF NOT EXISTS item_entries (
    run_id UUID NOT NULL,
    seq BIGINT NOT NULL,
    day INT NOT NULL,
    from_account INT NOT NULL,
    to_account INT NOT NULL,
    item_id INT NOT NULL,
    quantity BIGINT NOT NULL CHECK (quantity > 0),
    reason SMALLINT NOT NULL,
    ref_id INT NOT NULL DEFAULT 0,
    PRIMARY KEY (run_id, seq)
);

CREATE TABLE IF NOT EXISTS balances_daily (
    run_id UUID NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
    day INT NOT NULL,
    account_id INT NOT NULL,
    currency SMALLINT NOT NULL,
    balance BIGINT NOT NULL,
    PRIMARY KEY (run_id, day, account_id, currency)
);

CREATE TABLE IF NOT EXISTS run_metrics_daily (
    run_id UUID NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
    day INT NOT NULL,
    currency SMALLINT NOT NULL,
    minted BIGINT NOT NULL,
    destroyed BIGINT NOT NULL,
    net_flow BIGINT NOT NULL,
    money_supply BIGINT NOT NULL,
    source_sink_ratio DOUBLE PRECISION NOT NULL,
    velocity DOUBLE PRECISION NOT NULL,
    gini DOUBLE PRECISION NOT NULL,
    PRIMARY KEY (run_id, day, currency)
);

CREATE TABLE IF NOT EXISTS run_exploits (
    id UUID PRIMARY KEY,
    run_id UUID NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
    exploit_id TEXT NOT NULL,
    start_day INT NOT NULL,
    detected BOOLEAN NOT NULL DEFAULT FALSE,
    detected_day INT
);

CREATE TABLE IF NOT EXISTS advisor_runs (
    id UUID PRIMARY KEY,
    scenario_id UUID NOT NULL REFERENCES scenarios(id) ON DELETE CASCADE,
    run_id UUID NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
    provider TEXT NOT NULL,
    model TEXT NOT NULL,
    prompt_hash TEXT NOT NULL,
    raw_response TEXT NOT NULL,
    validated_changes JSONB NOT NULL,
    child_scenario_id UUID REFERENCES scenarios(id) ON DELETE SET NULL,
    child_run_id UUID REFERENCES runs(id) ON DELETE SET NULL,
    verdict TEXT,
    status TEXT NOT NULL
);

-- +goose Down
DROP TABLE IF EXISTS advisor_runs;
DROP TABLE IF EXISTS run_exploits;
DROP TABLE IF EXISTS run_metrics_daily;
DROP TABLE IF EXISTS balances_daily;
DROP TABLE IF EXISTS item_entries;
DROP TABLE IF EXISTS ledger_entries;
DROP TABLE IF EXISTS accounts;
DROP TYPE IF EXISTS account_kind;
