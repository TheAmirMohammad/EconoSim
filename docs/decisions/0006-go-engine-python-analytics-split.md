# 6. Go Simulation Engine and Python Analytics Split

Date: 2026-10-10

## Status

Accepted

## Context

The core simulation loop requires maximum raw throughput, high concurrency, predictable memory allocation, and deterministic execution across tens of thousands of agents and millions of events. Go is extraordinarily well-suited for this engine and for building lightweight, robust HTTP APIs. 

Conversely, advanced anomaly detection, graph cycle algorithms, time-series forecasting (ETS via `statsmodels`), and structured LLM tool calling/prompting benefit substantially from the mature Python data science ecosystem (`pandas`, `statsmodels`, `pydantic v2`, Anthropic/Ollama SDKs).

## Decision

1. EconoSim adopts a dual-service architecture:
   - **Go Engine & API Gateway**: Owns scenarios, runs, ledger storage, deterministic worker execution, health metric aggregations, and serves the web UI. Serves as the single public gateway on port 8080.
   - **Python Analytics & Advisor Service**: Owns graph-based exploit detection (Bellman-Ford on recipe value ratios), statistical anomaly detection (z-score/MAD and STL residuals), time-series forecasting (ETS), and LLM advisor integration.
2. The Go API proxies analytics and advisor calls internally to the Python service.
3. For local CLI and lightweight testing without Python running, a deterministic stub fallback mode is supported directly.

## Consequences

- Optimal performance where speed matters (Go engine) without sacrificing high-level statistical and ML tooling (Python analytics).
- Clear separation of concerns and independent scalability.
