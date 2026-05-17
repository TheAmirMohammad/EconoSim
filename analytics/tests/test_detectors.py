import pytest
from analytics.detect.static_detector import detect_arbitrage_cycles
from analytics.detect.dynamic_detector import detect_dynamic_anomalies

def test_static_detector_flags_arbitrage():
    # Config with an arbitrage loop: iron_sword costs 30g + 60g ore = 90g, but outputs 120g
    config = {
        "items": {
            "iron_ore": {"reference_price": {"gold": 20}},
            "iron_sword": {"reference_price": {"gold": 120}},
        },
        "recipes": {
            "craft_iron_sword": {
                "inputs": {"items": {"iron_ore": 3}, "currency": {"gold": 30}},
                "outputs": {"items": {"iron_sword": 1}},
            }
        }
    }
    findings = detect_arbitrage_cycles(config)
    assert len(findings) == 1
    assert findings[0].exploit_type == "recipe_arbitrage"
    assert findings[0].target == "craft_iron_sword"
    assert findings[0].ratio > 1.0

def test_static_detector_clean_on_fair_recipes():
    # Fair recipe: costs 150g, outputs 120g (sink fee)
    config = {
        "items": {
            "iron_ore": {"reference_price": {"gold": 40}},
            "iron_sword": {"reference_price": {"gold": 120}},
        },
        "recipes": {
            "craft_iron_sword": {
                "inputs": {"items": {"iron_ore": 3}, "currency": {"gold": 30}},
                "outputs": {"items": {"iron_sword": 1}},
            }
        }
    }
    findings = detect_arbitrage_cycles(config)
    assert len(findings) == 0

def test_dynamic_detector_flags_drop_multiplier():
    # Steady baseline days 1-10 (~500 minted/day), then day 11 surges to 25,000 (50x drop bug)
    metrics = []
    for d in range(1, 11):
        metrics.append({
            "day": d,
            "minted": 500,
            "destroyed": 400,
            "active_players": 100,
            "money_supply": 1000 + d * 100,
        })
    # Surge day 11
    metrics.append({
        "day": 11,
        "minted": 25000,
        "destroyed": 400,
        "active_players": 100,
        "money_supply": 26600,
    })

    findings = detect_dynamic_anomalies(metrics, z_threshold=3.5, trailing_window=5)
    assert len(findings) >= 1
    flagged = [f for f in findings if f.day == 11]
    assert len(flagged) == 1
    assert flagged[0].severity == "CRITICAL"
    assert flagged[0].score > 10.0
