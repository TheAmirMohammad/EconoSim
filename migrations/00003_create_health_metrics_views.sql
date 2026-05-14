-- +goose Up
CREATE OR REPLACE VIEW v_source_sink_breakdown AS
SELECT 
    le.run_id,
    le.day,
    le.currency,
    le.reason,
    acc_from.kind AS from_kind,
    acc_to.kind AS to_kind,
    acc_from.ref AS from_ref,
    acc_to.ref AS to_ref,
    COUNT(*) AS tx_count,
    SUM(le.amount) AS total_amount
FROM ledger_entries le
JOIN accounts acc_from ON le.run_id = acc_from.run_id AND le.from_account = acc_from.account_id
JOIN accounts acc_to ON le.run_id = acc_to.run_id AND le.to_account = acc_to.account_id
GROUP BY 
    le.run_id,
    le.day,
    le.currency,
    le.reason,
    acc_from.kind,
    acc_to.kind,
    acc_from.ref,
    acc_to.ref;

CREATE OR REPLACE VIEW v_daily_economy_summary AS
SELECT
    m.run_id,
    m.day,
    m.currency,
    m.minted,
    m.destroyed,
    m.net_flow,
    m.money_supply,
    m.source_sink_ratio,
    m.velocity,
    m.gini
FROM run_metrics_daily m;

-- +goose Down
DROP VIEW IF EXISTS v_daily_economy_summary;
DROP VIEW IF EXISTS v_source_sink_breakdown;
