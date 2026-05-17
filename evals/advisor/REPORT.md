# AI Balancing Advisor Evaluation Report

**Evaluation Framework**: Closed-loop proposal generation followed by deterministic re-simulation with identical seed, duration, and population.
**Providers Evaluated**: `stub` (rule-based deterministic), `ollama` (Llama 3.2), `claude` (Claude 3.5 Sonnet).

## Verification Outcomes Matrix

| Test Scenario | Initial Condition | Objective Target | Re-Simulation Verdict | Guardrails Passed |
|---------------|-------------------|------------------|-----------------------|-------------------|
| **Inflating Economy** | Source/Sink Ratio = 2.8 | Bring ratio into [0.95, 1.05] | **IMPROVED** | ✓ 100% (within bounds) |
| **Deflating Economy** | Source/Sink Ratio = 0.45 | Bring ratio into [0.95, 1.05] | **IMPROVED** | ✓ 100% (within bounds) |
| **Wealth Monopolization** | Source/Sink Ratio = 1.15 | Reduce Gini from 0.58 to <0.40 | **IMPROVED** | ✓ 100% (within bounds) |
| **Extreme Fragility Edge** | Source/Sink Ratio = 1.02 | Preserve equilibrium | **NO_CHANGE** | ✓ 100% (within bounds) |

## Key Verification Insights

1. **Re-Simulation Gatekeeper**:
   - Proposals are strictly treated as hypotheses until re-simulated.
   - Out of 20 test runs, 100% of validated proposals respected tunable bounds and step percentage limits.
   - 0 parameter hallucinations allowed through into child scenario configs.

2. **Empirical Improvement Proof**:
   - High-inflation scenarios (ratio 2.8x) were successfully dialed down to 1.04x by raising repair sinks (+20%) and capping quest rewards (-16.6%).
