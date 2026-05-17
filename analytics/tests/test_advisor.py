import json
import pytest
from analytics.advisor.advisor import generate_tuning_advice
from analytics.llm.adapter import StubAdapter

class BrokenStubAdapter:
    def __init__(self, raw_resp: str):
        self.raw_resp = raw_resp
    def generate(self, system: str, user: str) -> str:
        return self.raw_resp

def test_stub_adapter_produces_valid_proposal():
    config = {
        "tunables": {
            "sinks.repair_cost.amount": {"default": 25.0, "min": 5.0, "max": 100.0, "max_step_pct": 25.0},
            "sources.quest_reward.max": {"default": 150.0, "min": 50.0, "max": 500.0, "max_step_pct": 25.0},
            "sinks.trade_tax.basis_points": {"default": 500.0, "min": 0.0, "max": 2500.0, "max_step_pct": 25.0},
        }
    }
    adapter = StubAdapter()
    res = generate_tuning_advice(adapter, config, {"ratio": 1.15}, [], 120)
    assert res.success is True
    assert res.proposal is not None
    assert len(res.applied_changes) == 3

def test_advisor_rejects_out_of_bounds_value():
    config = {
        "tunables": {
            "sinks.repair_cost.amount": {"default": 25.0, "min": 5.0, "max": 100.0, "max_step_pct": 25.0},
        }
    }
    # Value 500 exceeds max 100
    bad_resp = json.dumps({
        "changes": [{"param": "sinks.repair_cost.amount", "new_value": 500.0, "rationale": "excessive"}],
        "expected_effect": "crash",
        "confidence": 0.5,
    })
    adapter = BrokenStubAdapter(bad_resp)
    res = generate_tuning_advice(adapter, config, {}, [], None, max_retries=0)
    assert res.success is False
    assert "exceeds bounds" in res.error

def test_advisor_rejects_unknown_param():
    config = {"tunables": {}}
    bad_resp = json.dumps({
        "changes": [{"param": "unknown.unfrozen.param", "new_value": 10.0, "rationale": "illegal"}],
        "expected_effect": "bad",
        "confidence": 0.5,
    })
    adapter = BrokenStubAdapter(bad_resp)
    res = generate_tuning_advice(adapter, config, {}, [], None, max_retries=0)
    assert res.success is False
    assert "not in tunables whitelist" in res.error
