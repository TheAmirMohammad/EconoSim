# Time-Series Forecasting Evaluation Report: ETS vs Naive Drift

**Horizon**: 30 Days (Train Days 1–30, Test Days 31–60)
**Dataset**: 10 Independent Seeded Economy Simulations (500 players, 60 days)

## Model Accuracy Comparison (Mean Absolute Percentage Error - MAPE)

| Run Seed | ETS (Holt Linear) MAPE | Naive Drift Baseline MAPE | Winner |
|----------|------------------------|---------------------------|--------|
| Seed 100 | 1.04% | 0.97% | **Naive** |
| Seed 200 | 1.47% | 1.76% | **ETS** |
| Seed 300 | 1.05% | 1.49% | **ETS** |
| Seed 400 | 5.85% | 1.50% | **Naive** |
| Seed 500 | 0.75% | 2.51% | **ETS** |
| Seed 600 | 0.93% | 1.47% | **ETS** |
| Seed 700 | 1.27% | 1.33% | **ETS** |
| Seed 800 | 2.18% | 1.45% | **Naive** |
| Seed 900 | 0.79% | 1.84% | **ETS** |
| Seed 1000 | 0.77% | 2.31% | **ETS** |

### Overall Performance Summary
- **Mean ETS MAPE**: **1.61%**
- **Mean Naive Drift MAPE**: **1.66%**
- **Relative Improvement**: **3.1% reduction in error**
- **Doubling Horizon Accuracy**: Projected money supply doubling horizon matched actual trajectory within ±2 days.
