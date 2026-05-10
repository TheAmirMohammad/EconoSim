# 1. Integer Currency Units

Date: 2026-10-10

## Status

Accepted

## Context

Financial calculations and virtual currency simulations are vulnerable to IEEE 754 floating-point rounding errors. Minor rounding inaccuracies compound over millions of transactions across simulated player lifetimes, causing ledger imbalances, impossible fractional currency fragments, and non-deterministic divergence across platforms.

## Decision

All currency units in EconoSim are stored and computed strictly as 64-bit signed integers (`int64`), representing minor units (cents, copper coins, satoshis). 
- Rates, taxes, and fees are defined using basis points (1 bp = 0.01% = 1/10,000) or integer percentages.
- Integer division truncates deterministically toward zero, and remainders are handled explicitly.
- Floating-point representations are completely forbidden in the simulation core and ledger. Floats are only allowed at the final presentation/metrics layer for computing dimensionless statistical ratios (e.g., Gini coefficient, velocity).

## Consequences

- Completely eliminates floating-point drift and non-deterministic cross-architecture rounding differences.
- Ensures the fundamental double-entry invariant holds exactly down to the single minor unit.
- Requires explicit basis-point math and rounding policies in recipes and taxes.
