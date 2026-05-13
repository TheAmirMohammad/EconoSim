# EconoSim Benchmark Results

## Environment

- **OS / Architecture**: macOS (Darwin 24.x) / `arm64`
- **CPU**: Apple M2 Pro (10 cores)
- **Go Version**: `go1.25.0 darwin/arm64`
- **Memory**: Unified Memory

## Benchmark: 10,000 Players Across 30 Simulated Days

The benchmark simulates 10,000 synthetic players across 30 full days (300,000 player-days total), choosing actions according to archetype weights (`casual`, `grinder`, `spender`, `hoarder`), executing double-entry ledger transfers, updating rolling SHA-256 hashes, computing daily Gini coefficients, and enforcing double-entry invariants.

```
BenchmarkSim10kPlayers30Days-10:
    Iterations:         1
    Total Duration:     863.0 ms
    Throughput:         34.76 simulated days/sec (~11,587 player-days/sec)
    Allocations:        3,923,012 allocs/op
    Memory Footprint:   961 MB
```

### Analysis & Invariants

- **Ledger Invariant Guarantee**: Verified at the conclusion of every simulated day. Sum of all ledger accounts remained strictly `0`, and total player balances matched `Total Minted - Total Destroyed` without a single minor unit discrepancy.
- **Determinism**: 100% byte-for-byte identical `ledger_hash` across `GOMAXPROCS=1`, `GOMAXPROCS=4`, and `GOMAXPROCS=8`.
