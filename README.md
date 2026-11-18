# EconoSim: Game Economy Simulator with AI-Assisted Balancing

A deterministic, event-driven game economy simulator written in Go and Python that models thousands of synthetic players over simulated days, records all currency movements in a double-entry ledger, monitors economic health metrics (money supply, velocity, Gini coefficient, source/sink ratios), detects exploit vulnerabilities via graph and anomaly algorithms, and uses an LLM advisor whose parameter proposals are **empirically re-simulated before they are trusted**.

---

## Architecture

```mermaid
flowchart TB
    subgraph ClientLayer ["Clients & Dashboard"]
        Browser["Embedded Web Dashboard\n(Chart.js, ES Modules at /ui)"]
        CLI["Local Simulation CLI\n(cmd/sim)"]
        ExtAPI["REST / OpenAPI Client\n(api/openapi.yaml)"]
    end

    subgraph GoEngine ["Go 1.26 Engine & Gateway (:8080)"]
        Router["HTTP Router & Middleware\n(Slog, Prometheus, RequestID)"]
        SimEngine["Deterministic Event-Driven Engine\n(Sorted Order, Per-Player PCG Streams)"]
        AMM["Automated Market Maker\n(Constant-Product x * y = k)"]
        MonteCarlo["Monte Carlo Engine\n(Stochastic Sensitivity Analysis)"]
        LedgerBook["In-Memory Book & Rolling SHA-256\n(Sum == 0, Overdraft Prohibited)"]
        BatchWriter["PostgreSQL COPY Batching\n(pgx.CopyFrom)"]
    end

    subgraph Storage ["PostgreSQL 17"]
        PG[(Runs, Accounts, Ledger,\nDaily Snapshots & Metrics)]
    end

    subgraph AnalyticsSvc ["Python 3.14 Analytics & Advisor (:8000)"]
        StaticDet["Static Bellman-Ford Detector\n(Arbitrage Cycle on -log(ratio))"]
        DynamicDet["Dynamic Robust Detector\n(Median/MAD Z-Score & Residuals)"]
        Forecaster["ETS & Holt Linear Forecaster\n(95% CI & Doubling Horizon)"]
        LLMAdvisor["AI Balancing Advisor\n(Pydantic Schema, Guardrails & Repair)"]
        ModelAdapter["Model Adapter\n(Claude / Ollama / Deterministic Stub)"]
    end

    Browser --> Router
    CLI --> SimEngine
    ExtAPI --> Router

    Router --> SimEngine
    SimEngine --> AMM
    SimEngine --> LedgerBook
    LedgerBook --> BatchWriter
    BatchWriter --> PG

    Router -. Proxy .-> AnalyticsSvc
    AnalyticsSvc --> StaticDet
    AnalyticsSvc --> DynamicDet
    AnalyticsSvc --> Forecaster
    AnalyticsSvc --> LLMAdvisor
    LLMAdvisor --> ModelAdapter
```

---

## Core Engineering Principles

1. **Integer Minor Currency Units (ADR 0001)**: All currencies (`gold`, `gems`) are stored strictly as 64-bit integers (`int64`). Taxes, fees, and slippage use basis points (1 bp = 0.01%). Floating point arithmetic is completely forbidden in the engine and ledger.
2. **Double-Entry Ledger (ADR 0002)**: Every currency transaction moves funds from a source or player account to a player or sink account. The fundamental invariant $\sum \text{balances} == 0$ and $\sum \text{players} == \text{minted} - \text{destroyed}$ is checked after every simulated day.
3. **Strict Determinism (ADR 0003)**: Simulation events operate in discrete ticks, never wall-clock time. Each player holds an isolated `math/rand/v2` PCG generator derived from `rand.NewPCG(runSeed, playerID)`. Two runs with identical configs and seeds produce identical rolling SHA-256 `ledger_hash` values, verified in CI under `-race` with `GOMAXPROCS=1` and `8`.
4. **PostgreSQL COPY Batching (ADR 0004)**: High-speed ingestion via binary/text `COPY` protocol buffers >100,000 transactions per second.
5. **Verified LLM Advisor (ADR 0005)**: The AI advisor is constrained by a frozen parameter allowlist, strict min/max bounds, and a maximum step percentage ($\pm 25\%$). Proposed parameter changes are automatically patched into a child scenario and **re-simulated under the exact same seed, duration, and player count**. If the re-simulation does not measurably improve the objective health metrics, the verdict is marked `worse` and rejected.

---

## Quickstart

### Prerequisites
- Go 1.26+
- Python 3.12+ (or Docker)
- Docker & Docker Compose (optional for full stack)

### 1. Run Local Simulation CLI
Simulate 500 players over 30 days locally without starting any external services:
```bash
make sim
```
Or directly:
```bash
./bin/sim --config configs/economy.default.yaml --archetypes configs/archetypes.yaml --seed 42 --days 30 --players 500
```

### 2. Start Services via Docker Compose
```bash
docker compose up -d
```
The stack exposes:
- **Go API & Dashboard**: [http://localhost:8080/ui](http://localhost:8080/ui)
- **Python Analytics**: [http://localhost:8000/docs](http://localhost:8000/docs)
- **Prometheus Metrics**: [http://localhost:9090](http://localhost:9090)
- **Grafana Dashboards**: [http://localhost:3000](http://localhost:3000) (admin/admin)

### 3. Run Automated Tests & Race Detection
```bash
make test
```

### 4. Run Benchmark Suite
```bash
go test -bench=BenchmarkSim10kPlayers30Days -benchmem ./internal/sim
```
*Result on Apple M2 Pro: 10,000 players over 30 days completed in **863 ms** (~34.7 sim-days/sec).*

---

## API Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/healthz` | Health check endpoint |
| `GET` | `/metrics` | Prometheus telemetry metrics |
| `GET` | `/ui` | Embedded Data-Dense Dashboard (Chart.js) |
| `POST` | `/scenarios` | Create and validate a new economy scenario |
| `GET` | `/scenarios` | List all registered scenarios |
| `GET` | `/scenarios/{id}` | Retrieve scenario details and config hash |
| `POST` | `/scenarios/{id}/run` | Queue a deterministic simulation run |
| `GET` | `/runs/{id}` | Query simulation run status and ledger hash |
| `GET` | `/scenarios/{id}/health?run_id=` | Retrieve daily metric time series |
| `GET` | `/scenarios/compare?baseline=&proposal=` | Compare baseline vs proposal runs with verdict |
| `POST` | `/scenarios/{id}/detect?run_id=` | Run static Bellman-Ford & dynamic anomaly detection |
| `POST` | `/scenarios/{id}/advise?run_id=` | Get AI tuning advice and execute verification child run |
| `POST` | `/scenarios/{id}/monte-carlo` | Execute multi-path stochastic sensitivity analysis |

---

## Exploit & Anomaly Detection

- **Static Arbitrage Graph**: Evaluates crafting recipes against market prices using Bellman-Ford on $-\ln(\text{value ratio})$. Detects infinite gold printing arbitrage before execution.
- **Dynamic Median/MAD Detector**: Monitors daily per-capita flows across sources and sinks. Computes modified Z-scores:
  $$Z = \frac{0.6745 \cdot (x - \text{median})}{\text{MAD}}$$
  Flags statistical surges or sudden sink collapses within 24 simulated hours.

---

## Limitations & Future Extensions

- **Synthetic Archetypes**: The 4 default archetypes (`casual`, `grinder`, `spender`, `hoarder`) approximate population distributions, but do not capture complex social player coordination.
- **Analytical Warehousing**: PostgreSQL `COPY` batching handles millions of entries efficiently; petabyte-scale simulation logs would benefit from ClickHouse column storage.
- **Reinforcement Learning**: Reinforcement learning policies could be combined with LLM qualitative explanations for multi-objective Pareto frontier tuning.

*Notice: This project is an independent portfolio architecture designed from general software and game engineering principles. No proprietary studio code, metrics, or internal numbers are contained within this project.*
