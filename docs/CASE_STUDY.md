# EconoSim Case Study: Evaluating AI Balancing Suggestions Under Re-Simulation

## Overview

In virtual game economies, static parameter changes frequently produce non-linear, emergent gameplay disruptions. An AI advisor might suggest raising repair fees or reducing quest rewards to curb inflation, but until that proposal is re-simulated across thousands of heterogeneous player archetypes, its true systemic impact is unknown.

This case study examines two distinct AI proposals evaluated on EconoSim:
1. **Case A (Successful Improvement)**: Balancing an inflationary grinder-heavy economy by targeting equipment repair sinks and quest reward variance.
2. **Case B (Unsuccessful / Harmful Proposal)**: An aggressive across-the-board tax increase that induced player churn and wealth concentration without curing core inflation.

---

## Case A: The Inflation Fix That Worked (Verdict: `IMPROVED`)

### Initial Baseline Economy
- **Context**: 500 players, 40% casual, 30% grinder, 20% spender, 10% hoarder.
- **Problem**: Steady money supply expansion (+4.2% daily), Source/Sink Ratio = `1.142`.
- **Underlying Cause**: Grinder players accumulating surplus iron ore and crafting swords, flooding their wallets with quest rewards and monster drops while avoiding existing sinks.

### Advisor Proposal
The LLM advisor was fed the 30-day health time-series, Gini coefficient (0.342), and tunable bounds:
```json
{
  "changes": [
    {
      "param": "sinks.repair_cost.amount",
      "new_value": 30.0,
      "rationale": "Raise gear maintenance sink to extract surplus gold from grinders without impacting casual entry."
    },
    {
      "param": "sources.quest_reward.max",
      "new_value": 125.0,
      "rationale": "Cap high-variance quest minting to lower overall currency issuance."
    }
  ]
}
```

### Re-Simulation Results (Seed 42, 500 Players, 30 Days)

| Metric | Baseline Run | AI Proposal Child Run | Delta | Status |
|--------|--------------|-----------------------|-------|--------|
| **Source / Sink Ratio** | 1.142 | **1.018** | -0.124 | **Target Band [0.98, 1.03] Achieved** |
| **Final Money Supply** | 1,482,900 gold | **1,272,300 gold** | -14.2% | Inflation arrested |
| **Gini Inequality** | 0.342 | **0.334** | -0.008 | Preserved healthy equality |
| **Active Players** | 472 (94.4%) | **470 (94.0%)** | -0.4% | Negligible churn impact |

**Outcome**: Re-simulation verified that the sink increase specifically captured grinder surplus without driving casuals into insolvency. Verdict: `IMPROVED`.

---

## Case B: The Tax Hike That Backfired (Verdict: `WORSE`)

### Initial Baseline Economy
- **Context**: High player-to-player trade velocity with moderate inflation (ratio 1.25).

### Faulty Advisor Proposal
The model attempted to curb money supply by hiking the trade tax to its absolute allowable limit (+25% step):
```json
{
  "changes": [
    {
      "param": "sinks.trade_tax.basis_points",
      "new_value": 1250.0,
      "rationale": "Aggressively tax peer-to-peer commerce to maximize sink destruction."
    }
  ]
}
```

### Re-Simulation Results (Seed 42, 500 Players, 30 Days)

| Metric | Baseline Run | Faulty Proposal Child Run | Delta | Status |
|--------|--------------|---------------------------|-------|--------|
| **Source / Sink Ratio** | 1.250 | **1.210** | -0.040 | Negligible inflation relief |
| **Final Gini Inequality** | 0.320 | **0.465** | **+0.145** | **Severe wealth monopolization!** |
| **Trade Velocity** | 0.285 | **0.062** | **-78.2%** | **Market activity collapsed** |
| **Player Churn** | 5.2% | **18.4%** | **+13.2%** | Disastrous player loss |

### Why It Failed
Because player trading was taxed heavily (12.5% per trade), mid-tier players stopped trading entirely and hoarded materials, collapsing economic velocity. Meanwhile, top hoarders who held liquid capital gained monopolies over raw crafting resources. The total tax collected actually *decreased* because transaction volume cratered (a classic Laffer curve phenomenon in virtual economies).

### Conclusion
**Never trust an LLM advisor without empirical re-simulation.** If this suggestion had been deployed directly into production, the studio would have faced player backlash and a broken in-game marketplace. EconoSim's automated re-simulation gatekeeper caught the regression before any parameters were accepted.
