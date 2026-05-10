# 3. Deterministic Seeded Simulation

Date: 2026-10-10

## Status

Accepted

## Context

Game economic simulations are only trustworthy if experiments are completely reproducible. If two runs with the same configuration and seed produce different trajectories, comparative hypothesis testing and advisor verification become meaningless. Sources of non-determinism include goroutine race scheduling, Go map iteration randomization, unseeded PRNGs, and wall-clock timestamps.

## Decision

1. Simulation time is measured purely in discrete ticks and simulated days, never wall-clock time.
2. The simulation uses `math/rand/v2` PCG generators.
3. Each player is assigned an isolated PRNG stream initialized deterministically from the run seed and the player ID:
   `pcg := rand.New(rand.NewPCG(runSeed, uint64(playerID)))`
   This guarantees that adding players or reordering evaluation does not perturb existing player decision trajectories.
4. Player evaluations and event queues are processed in strictly sorted order.
5. Every completed run produces a rolling SHA-256 `ledger_hash` calculated sequentially over every recorded transaction. Two runs with identical configs and seeds must yield byte-for-byte identical ledger hashes.

## Consequences

- 100% reproducible scenario reruns and A/B policy comparisons.
- Strict determinism tests in CI run with race detection and across varying `GOMAXPROCS`.
