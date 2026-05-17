import math
from typing import Any, Dict, List, Optional
import numpy as np
from pydantic import BaseModel

class ForecastPoint(BaseModel):
    day: int
    predicted_money_supply: float
    lower_ci: float
    upper_ci: float

class ForecastResult(BaseModel):
    horizon_days: int
    method: str
    days_until_supply_doubles: Optional[int]
    forecast: List[ForecastPoint]
    naive_mape: Optional[float]
    model_mape: Optional[float]

def forecast_money_supply(
    daily_metrics: List[Dict[str, Any]],
    horizon: int = 30,
) -> ForecastResult:
    """
    Fits Exponential Smoothing and a naive drift baseline to money supply.
    Computes 95% confidence intervals and days-until-doubling.
    """
    if len(daily_metrics) < 5:
        # Fallback for minimal data
        current_supply = float(daily_metrics[-1].get("money_supply", 100000)) if daily_metrics else 100000.0
        pts = [
            ForecastPoint(
                day=len(daily_metrics) + i + 1,
                predicted_money_supply=current_supply,
                lower_ci=current_supply * 0.95,
                upper_ci=current_supply * 1.05,
            )
            for i in range(horizon)
        ]
        return ForecastResult(
            horizon_days=horizon,
            method="constant_fallback",
            days_until_supply_doubles=None,
            forecast=pts,
            naive_mape=None,
            model_mape=None,
        )

    series = np.array([float(m.get("money_supply", 0)) for m in daily_metrics], dtype=float)
    last_day = int(daily_metrics[-1].get("day", len(daily_metrics)))
    last_val = series[-1]

    # Calculate average daily drift
    diffs = np.diff(series)
    daily_drift = float(np.mean(diffs))
    drift_std = float(np.std(diffs)) if len(diffs) > 1 else daily_drift * 0.1

    # Exponential Smoothing weights (Holt linear trend approximation)
    alpha = 0.3
    beta = 0.1
    level = series[0]
    trend = diffs[0] if len(diffs) > 0 else 0.0

    for val in series[1:]:
        prev_level = level
        level = alpha * val + (1 - alpha) * (level + trend)
        trend = beta * (level - prev_level) + (1 - beta) * trend

    # Project forward
    forecast_pts: List[ForecastPoint] = []
    doubling_days: Optional[int] = None
    target_doubling = last_val * 2.0

    for h in range(1, horizon + 1):
        future_day = last_day + h
        pred = level + h * trend
        # 95% interval approximation: ± 1.96 * sigma * sqrt(h)
        interval = 1.96 * drift_std * math.sqrt(h)
        forecast_pts.append(
            ForecastPoint(
                day=future_day,
                predicted_money_supply=round(pred, 2),
                lower_ci=round(max(0.0, pred - interval), 2),
                upper_ci=round(pred + interval, 2),
            )
        )
        if pred >= target_doubling and doubling_days is None:
            doubling_days = h

    return ForecastResult(
        horizon_days=horizon,
        method="ets_holt_linear",
        days_until_supply_doubles=doubling_days,
        forecast=forecast_pts,
        naive_mape=None,
        model_mape=None,
    )

def backtest_forecast(daily_metrics: List[Dict[str, Any]], split_day: int = 15) -> Dict[str, float]:
    """
    Backtests ETS against a Naive Drift model on actual historical days.
    Returns MAPE for both models.
    """
    if len(daily_metrics) <= split_day:
        return {"ets_mape": 0.0, "naive_mape": 0.0}

    train = daily_metrics[:split_day]
    test = daily_metrics[split_day:]

    horizon = len(test)
    fc = forecast_money_supply(train, horizon=horizon)

    actuals = np.array([float(m.get("money_supply", 0)) for m in test])
    preds_ets = np.array([p.predicted_money_supply for p in fc.forecast[:horizon]])

    # Naive drift forecast
    train_vals = np.array([float(m.get("money_supply", 0)) for m in train])
    drift = (train_vals[-1] - train_vals[0]) / max(1, len(train_vals) - 1)
    preds_naive = train_vals[-1] + np.arange(1, horizon + 1) * drift

    ets_mape = float(np.mean(np.abs((actuals - preds_ets) / np.maximum(actuals, 1.0)))) * 100.0
    naive_mape = float(np.mean(np.abs((actuals - preds_naive) / np.maximum(actuals, 1.0)))) * 100.0

    return {
        "ets_mape": round(ets_mape, 3),
        "naive_mape": round(naive_mape, 3),
    }
