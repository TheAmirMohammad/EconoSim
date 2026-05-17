import os
from typing import Any, Dict, List, Optional
from fastapi import FastAPI, HTTPException
from pydantic import BaseModel

from analytics.detect.static_detector import detect_arbitrage_cycles, StaticFinding
from analytics.detect.dynamic_detector import detect_dynamic_anomalies, DynamicFinding
from analytics.forecast.forecaster import forecast_money_supply, ForecastResult
from analytics.llm.adapter import get_adapter
from analytics.advisor.advisor import generate_tuning_advice, ValidatedProposalResult

app = FastAPI(title="EconoSim Analytics & AI Advisor", version="1.0.0")

class DetectRequest(BaseModel):
    config: Dict[str, Any]
    daily_metrics: Optional[List[Dict[str, Any]]] = None

class DetectResponse(BaseModel):
    scenario_id: str
    static_findings: List[StaticFinding]
    dynamic_findings: List[DynamicFinding]

class ForecastRequest(BaseModel):
    daily_metrics: List[Dict[str, Any]]
    horizon_days: Optional[int] = 30

class AdviseRequest(BaseModel):
    config: Dict[str, Any]
    daily_metrics: List[Dict[str, Any]]
    detector_findings: Optional[List[Dict[str, Any]]] = None

@app.get("/healthz")
def healthz():
    return {"status": "ok", "service": "econosim-analytics"}

@app.post("/scenarios/{scenario_id}/detect", response_model=DetectResponse)
def detect(scenario_id: str, req: DetectRequest):
    static_finds = detect_arbitrage_cycles(req.config)
    dynamic_finds = []
    if req.daily_metrics:
        dynamic_finds = detect_dynamic_anomalies(req.daily_metrics)

    return DetectResponse(
        scenario_id=scenario_id,
        static_findings=static_finds,
        dynamic_findings=dynamic_finds,
    )

@app.post("/scenarios/{scenario_id}/forecast", response_model=ForecastResult)
def forecast(scenario_id: str, req: ForecastRequest):
    return forecast_money_supply(req.daily_metrics, horizon=req.horizon_days or 30)

@app.post("/scenarios/{scenario_id}/advise", response_model=ValidatedProposalResult)
def advise(scenario_id: str, req: AdviseRequest):
    adapter = get_adapter()

    # Summarize metrics
    metrics = req.daily_metrics
    summary = {}
    if metrics:
        last = metrics[-1]
        first = metrics[0]
        summary = {
            "days": len(metrics),
            "initial_money_supply": first.get("money_supply", 0),
            "final_money_supply": last.get("money_supply", 0),
            "final_source_sink_ratio": last.get("source_sink_ratio", 1.0),
            "final_gini": last.get("gini", 0.0),
            "final_velocity": last.get("velocity", 0.0),
        }

    fc = forecast_money_supply(metrics, horizon=30) if metrics else None
    doubling = fc.days_until_supply_doubles if fc else None

    result = generate_tuning_advice(
        adapter=adapter,
        economy_config=req.config,
        metrics_summary=summary,
        detector_findings=req.detector_findings or [],
        forecast_doubling_days=doubling,
    )

    if not result.success:
        raise HTTPException(status_code=422, detail=f"Advisor proposal failed validation: {result.error}")

    return result

if __name__ == "__main__":
    import uvicorn
    port = int(os.getenv("PORT", "8000"))
    uvicorn.run("main:app", host="0.0.0.0", port=port, reload=True)
