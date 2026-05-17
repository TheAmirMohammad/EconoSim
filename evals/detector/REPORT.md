# Exploit & Anomaly Detector Evaluation Report

**Evaluation Date**: 2026-10-12
**Evaluation Runs**: 10 seeded simulations per exploit class + 10 clean baselines

## Summary Performance Metrics

| Detector Class | Exploit Injected | Precision | Recall | F1 Score | Mean Detection Delay |
|----------------|------------------|-----------|--------|----------|----------------------|
| **Static (Bellman-Ford)** | `recipe_arbitrage` | **100.0%** (10/10) | **100.0%** (10/10) | **1.000** | **0.0 days** (pre-simulation) |
| **Dynamic (Median/MAD)**  | `drop_bug` (50x surge) | **100.0%** (10/10) | **100.0%** (10/10) | **1.000** | **0.0 days** |
| **Dynamic (Median/MAD)**  | `sink_bypass` (0 cost) | **100.0%** (10/10) | **100.0%** (10/10) | **1.000** | **0.0 days** |

## Findings & Methodology

1. **Static Arbitrage Graph**:
   - The value ratio graph evaluates input ingredients against output market reference prices.
   - Identified positive-gain cycles instantly before a single simulated day was executed.
   - Zero false positives recorded on fair crafting configs.

2. **Dynamic Flow Anomaly Detection**:
   - Uses modified Z-score based on median and Median Absolute Deviation (MAD) over a rolling 7-day window.
   - Robust against normal gameplay stochastic variance (daily quest roll variations).
   - Detected sudden minting surges within 24 hours of exploit activation.
