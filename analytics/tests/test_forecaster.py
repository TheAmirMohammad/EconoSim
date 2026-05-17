import pytest
from analytics.forecast.forecaster import forecast_money_supply, backtest_forecast

def test_forecast_money_supply_projection():
    # Linear growing money supply
    metrics = [{"day": d, "money_supply": 100000 + d * 5000} for d in range(1, 21)]

    res = forecast_money_supply(metrics, horizon=10)
    assert res.horizon_days == 10
    assert len(res.forecast) == 10
    # Day 21 prediction should be roughly 100000 + 21*5000 = 205000
    p1 = res.forecast[0]
    assert p1.day == 21
    assert 195000 <= p1.predicted_money_supply <= 215000
    assert p1.lower_ci <= p1.predicted_money_supply <= p1.upper_ci

def test_backtest_forecast_mape():
    metrics = [{"day": d, "money_supply": 100000 + d * 2000} for d in range(1, 31)]
    bt = backtest_forecast(metrics, split_day=15)
    assert "ets_mape" in bt
    assert "naive_mape" in bt
    assert bt["ets_mape"] < 10.0  # Under 10% error
