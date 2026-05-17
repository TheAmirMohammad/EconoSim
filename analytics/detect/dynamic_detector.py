import math
from typing import Any, Dict, List
import numpy as np
from pydantic import BaseModel

class DynamicFinding(BaseModel):
    day: int
    target: str
    metric: str
    observed_value: float
    baseline_median: float
    score: float
    severity: str
    description: str

def detect_dynamic_anomalies(
    daily_metrics: List[Dict[str, Any]],
    z_threshold: float = 3.5,
    trailing_window: int = 7,
) -> List[DynamicFinding]:
    """
    Detects dynamic runtime exploits (e.g., sudden drop multiplier surges, sink bypasses)
    using robust rolling Z-scores based on median and Median Absolute Deviation (MAD).
    """
    findings: List[DynamicFinding] = []
    if len(daily_metrics) < 4:
        return findings

    # Extract series
    days = [int(m.get("day", i + 1)) for i, m in enumerate(daily_metrics)]
    minted = [float(m.get("minted", 0)) for m in daily_metrics]
    destroyed = [float(m.get("destroyed", 0)) for m in daily_metrics]
    active_players = [max(1, int(m.get("active_players", 1))) for m in daily_metrics]

    # Normalize per player
    minted_per_capita = [m / p for m, p in zip(minted, active_players)]
    destroyed_per_capita = [d / p for d, p in zip(destroyed, active_players)]

    def evaluate_series(values: List[float], label: str):
        for i in range(trailing_window, len(values)):
            window = values[max(0, i - trailing_window) : i]
            win_arr = np.array(window, dtype=float)
            median_val = float(np.median(win_arr))
            mad = float(np.median(np.abs(win_arr - median_val)))
            if mad < 1e-6:
                mad = 1.0  # Avoid zero-division

            current_val = values[i]
            # Modified Z-Score
            z_score = 0.6745 * (current_val - median_val) / mad

            if abs(z_score) >= z_threshold:
                sev = "CRITICAL" if abs(z_score) >= 10.0 else "HIGH"
                desc = (
                    f"Day {days[i]}: {label} per capita surged to {current_val:.1f} "
                    f"vs trailing median {median_val:.1f} (robust Z-score={z_score:.2f})."
                )
                if z_score < -z_threshold:
                    desc = (
                        f"Day {days[i]}: {label} collapsed to {current_val:.1f} "
                        f"vs trailing median {median_val:.1f} (possible sink bypass or disabled sink)."
                    )

                findings.append(
                    DynamicFinding(
                        day=days[i],
                        target=label,
                        metric="per_capita_flow",
                        observed_value=round(current_val, 2),
                        baseline_median=round(median_val, 2),
                        score=round(z_score, 2),
                        severity=sev,
                        description=desc,
                    )
                )

    evaluate_series(minted_per_capita, "minted_flow")
    evaluate_series(destroyed_per_capita, "destroyed_flow")

    return findings
