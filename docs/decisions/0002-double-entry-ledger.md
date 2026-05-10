# 2. Double-Entry Ledger Architecture

Date: 2026-10-10

## Status

Accepted

## Context

Virtual games frequently model currency by directly mutating integer counters on user rows (`UPDATE players SET gold = gold + 50`). This makes post-hoc auditing, exploit detection, inflation tracing, and money velocity computation nearly impossible without ad-hoc logging tables that inevitably fall out of sync with actual balances.

## Decision

Every currency movement in EconoSim is modeled as a transfer between two accounts within a double-entry ledger:
1. `from_account` and `to_account`.
2. System accounts represent all minting sources (e.g., Quest Rewards, Monster Drops) and destruction sinks (e.g., Shop Purchases, Crafting Taxes).
3. Player accounts represent individual player wallets.
4. Source accounts are allowed to go negative (a negative balance represents total currency minted from the void). Sink accounts accumulate positive balances (representing currency permanently removed from circulation).
5. Player accounts can never overdraft (`balance >= 0`).
6. Core Invariant: Across all accounts for any currency at any tick:
   $$\sum \text{balances} == 0$$
   and:
   $$\sum \text{player balances} == \text{Total Minted} - \text{Total Destroyed}$$

## Consequences

- Full traceability for every unit of currency.
- Instant mathematical proof of ledger integrity after every run.
- Zero possibility of invisible dupe exploits going unnoticed.
