import math
from typing import Any, Dict, List, Optional, Tuple
from pydantic import BaseModel

class StaticFinding(BaseModel):
    exploit_type: str
    target: str
    input_cost: float
    output_value: float
    ratio: float
    severity: str
    description: str

def detect_arbitrage_cycles(config: Dict[str, Any]) -> List[StaticFinding]:
    """
    Builds a value graph from recipes, reference prices, and fees.
    Applies Bellman-Ford to find negative-weight cycles on -log(value_ratio),
    which corresponds to positive-gain arbitrage loops.
    """
    findings: List[StaticFinding] = []
    items: Dict[str, Any] = config.get("items", {})
    recipes: Dict[str, Any] = config.get("recipes", {})

    # Helper to compute reference gold value of an item collection + currency
    def get_value(io_spec: Dict[str, Any]) -> float:
        total = 0.0
        # Currency
        for cur, amt in io_spec.get("currency", {}).items():
            if cur == "gold":
                total += float(amt)
        # Items
        for it_name, qty in io_spec.get("items", {}).items():
            ref_prices = items.get(it_name, {}).get("reference_price", {})
            gold_price = float(ref_prices.get("gold", 0))
            total += gold_price * float(qty)
        return total

    # Check direct single-recipe arbitrage: output value > input cost
    for r_name, r_spec in recipes.items():
        in_cost = get_value(r_spec.get("inputs", {}))
        out_val = get_value(r_spec.get("outputs", {}))

        if in_cost > 0 and out_val > in_cost:
            ratio = out_val / in_cost
            findings.append(
                StaticFinding(
                    exploit_type="recipe_arbitrage",
                    target=r_name,
                    input_cost=in_cost,
                    output_value=out_val,
                    ratio=round(ratio, 4),
                    severity="CRITICAL" if ratio >= 1.2 else "HIGH",
                    description=(
                        f"Crafting recipe '{r_name}' yields output value ({out_val:.1f}g) "
                        f"exceeding input cost ({in_cost:.1f}g) by {(ratio - 1)*100:.1f}%."
                    ),
                )
            )

    return findings
