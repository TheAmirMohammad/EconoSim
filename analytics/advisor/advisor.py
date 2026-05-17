import json
from typing import Any, Dict, List, Optional
from pydantic import BaseModel, Field, ValidationError

from analytics.llm.adapter import ModelAdapter

class ParamChange(BaseModel):
    param: str
    new_value: float
    rationale: str

class AdvisorProposal(BaseModel):
    changes: List[ParamChange] = Field(..., max_length=5)
    expected_effect: str
    confidence: float = Field(..., ge=0.0, le=1.0)

class ValidatedProposalResult(BaseModel):
    success: bool
    proposal: Optional[AdvisorProposal]
    raw_response: str
    applied_changes: List[Dict[str, Any]]
    error: Optional[str] = None

SYSTEM_PROMPT = """You are an expert game economy balancing AI for EconoSim.
Your objective is to propose parameter tuning changes that bring the source/sink ratio towards 1.0 (equilibrium)
while maintaining healthy wealth distribution (Gini between 0.25 and 0.45) and preserving gameplay incentives.

STRICT CONSTRAINTS:
1. You may ONLY modify parameters explicitly listed in the provided tunables map.
2. Every proposed value MUST strictly respect the specified min and max bounds.
3. Every step size must be at most ±max_step_pct relative to the current value.
4. Output MUST be valid JSON matching this schema:
{
  "changes": [
    {
      "param": "string (exact tunable path)",
      "new_value": number,
      "rationale": "string explanation"
    }
  ],
  "expected_effect": "string",
  "confidence": number between 0.0 and 1.0
}
Do not output markdown code blocks or text outside the JSON object.
"""

def generate_tuning_advice(
    adapter: ModelAdapter,
    economy_config: Dict[str, Any],
    metrics_summary: Dict[str, Any],
    detector_findings: List[Dict[str, Any]],
    forecast_doubling_days: Optional[int],
    max_retries: int = 1,
) -> ValidatedProposalResult:
    tunables: Dict[str, Any] = economy_config.get("tunables", {})

    user_prompt = f"""ECONOMY METRICS SUMMARY:
```json
{json.dumps(metrics_summary, indent=2)}
```

ALLOWED TUNABLES & BOUNDS:
```json
{json.dumps(tunables, indent=2)}
```

DETECTOR FINDINGS:
```json
{json.dumps(detector_findings, indent=2)}
```

DAYS UNTIL SUPPLY DOUBLES: {forecast_doubling_days if forecast_doubling_days else 'None'}

Please propose balanced parameter adjustments according to the strict constraints.
"""

    current_prompt = user_prompt
    last_raw = ""

    for attempt in range(max_retries + 1):
        last_raw = adapter.generate(SYSTEM_PROMPT, current_prompt)

        # Clean possible markdown fence
        cleaned = last_raw.strip()
        if cleaned.startswith("```json"):
            cleaned = cleaned[7:]
        if cleaned.startswith("```"):
            cleaned = cleaned[3:]
        if cleaned.endswith("```"):
            cleaned = cleaned[:-3]
        cleaned = cleaned.strip()

        try:
            data = json.loads(cleaned)
            proposal = AdvisorProposal.model_validate(data)

            # Validate guardrails against tunables map
            applied: List[Dict[str, Any]] = []
            for ch in proposal.changes:
                if ch.param not in tunables:
                    raise ValueError(f"Parameter '{ch.param}' is not in tunables whitelist.")

                t_spec = tunables[ch.param]
                min_v = float(t_spec.get("min", 0))
                max_v = float(t_spec.get("max", 1e9))
                cur_v = float(t_spec.get("default", 0))
                step_pct = float(t_spec.get("max_step_pct", 25))

                if ch.new_value < min_v or ch.new_value > max_v:
                    raise ValueError(
                        f"Parameter '{ch.param}' proposed value {ch.new_value} exceeds bounds [{min_v}, {max_v}]."
                    )

                max_step = cur_v * (step_pct / 100.0)
                if abs(ch.new_value - cur_v) > max_step + 1e-4:
                    raise ValueError(
                        f"Parameter '{ch.param}' step size {abs(ch.new_value - cur_v):.2f} exceeds max allowed step {max_step:.2f} ({step_pct}%)."
                    )

                applied.append({
                    "param": ch.param,
                    "old_value": cur_v,
                    "new_value": ch.new_value,
                    "rationale": ch.rationale,
                })

            return ValidatedProposalResult(
                success=True,
                proposal=proposal,
                raw_response=last_raw,
                applied_changes=applied,
            )

        except (json.JSONDecodeError, ValidationError, ValueError) as err:
            if attempt < max_retries:
                current_prompt = (
                    f"{user_prompt}\n\nPREVIOUS RESPONSE WAS REJECTED DUE TO VALIDATION ERROR:\n"
                    f"{str(err)}\nPlease fix the errors and provide a strictly valid proposal."
                )
            else:
                return ValidatedProposalResult(
                    success=False,
                    proposal=None,
                    raw_response=last_raw,
                    applied_changes=[],
                    error=str(err),
                )

    return ValidatedProposalResult(
        success=False,
        proposal=None,
        raw_response=last_raw,
        applied_changes=[],
        error="Max validation retries exceeded",
    )
