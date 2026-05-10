# 4. PostgreSQL COPY Batching

Date: 2026-10-10

## Status

Accepted

## Context

Simulating 10,000 players over 30 or 60 days produces millions of ledger entries. Individual row `INSERT` statements or even multi-row `INSERT VALUES (...)` generate excessive network roundtrips, WAL pressure, and transaction overhead, slowing simulation speeds by orders of magnitude. ClickHouse was considered as an alternative analytical warehouse, but adds operational complexity for initial deployments.

## Decision

1. In-memory ledger buffer accumulates transactions during simulation steps.
2. The ledger writer flushes buffered entries into PostgreSQL using `pgx.CopyFrom` (Postgres binary/text `COPY` protocol) either at the end of each simulated day or when buffer size exceeds the threshold (e.g., 25,000 entries).
3. The `ledger_entries` and `item_entries` tables are partitioned by `LIST(run_id)` or hash, allowing historical runs to be analyzed with index separation and dropped instantly via `DROP TABLE` without generating massive table fragmentation or VACUUM load.
4. ClickHouse remains a candidate for future petabyte-scale simulation extensions.

## Consequences

- Ingestion throughput achieves >100,000 entries per second into PostgreSQL.
- Database partitions remain compact and individually drop-able.
