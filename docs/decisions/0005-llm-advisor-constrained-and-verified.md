# 5. Constrained and Re-Simulated LLM Advisor

Date: 2026-10-10

## Status

Accepted

## Context

Using Large Language Models to advise on game economy balance is dangerous if models are granted free reign to alter arbitrary parameters or suggest values outside safe limits. An LLM could inadvertently zero out repair costs, inflate quest rewards tenfold, or break recipes. Furthermore, an advice statement is only an unverified hypothesis until tested under realistic dynamic feedback.

## Decision

1. **Tunables Whitelist**: The economy config explicitly defines a `tunables` map. Only parameters listed in this whitelist can be modified by the advisor. All other game systems are completely frozen.
2. **Strict Bounds & Step Limits**: Each tunable defines `min`, `max`, and `max_step_pct` (e.g. at most ±25% change per iteration). Any proposed value outside this range is immediately rejected or clamped.
3. **Structured Pydantic Validation & Repair**: Advisor responses must match a rigid JSON schema. If malformed, the validation errors are fed back for at most one repair retry.
4. **Re-Simulation Verification**: An advice proposal is never accepted blindly. EconoSim automatically spawns a child scenario applying the proposed patch and re-simulates it with the exact same seed, days, and player count as the baseline run.
5. **Objective Verdict**: The results of the child run are scored against objective health targets (source/sink ratio $\approx 1.0$, money supply inflation band, Gini wealth concentration stability). The API returns a clear verdict: `improved`, `no_change`, or `worse`.

## Consequences

- Completely protects the game economy against hallucinated or catastrophic tuning values.
- Bridges the gap between generative suggestions and empirical simulation verification.
