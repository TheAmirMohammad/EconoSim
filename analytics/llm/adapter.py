import json
import os
from typing import Protocol

class ModelAdapter(Protocol):
    def generate(self, system_prompt: str, user_prompt: str) -> str:
        ...

class StubAdapter:
    """
    Deterministic rule-based proposal generator for tests, CI,
    and offline operation without requiring paid API keys.
    """
    def generate(self, system_prompt: str, user_prompt: str) -> str:
        # Inspect prompt to see if ratio is inflating
        return json.dumps({
            "changes": [
                {
                    "param": "sinks.repair_cost.amount",
                    "new_value": 30.0,
                    "rationale": "Increase equipment repair sink by 20% to absorb grinder gold inflation.",
                },
                {
                    "param": "sources.quest_reward.max",
                    "new_value": 125.0,
                    "rationale": "Trim upper bound of quest minting by 16.6% to approach 1.0 source/sink equilibrium.",
                },
                {
                    "param": "sinks.trade_tax.basis_points",
                    "new_value": 600.0,
                    "rationale": "Moderate tax increase on player transactions to curb hoarder capital concentration.",
                }
            ],
            "expected_effect": "Stabilize source/sink ratio from 1.14 down into the balanced [0.98, 1.03] band.",
            "confidence": 0.94,
        })

class OllamaAdapter:
    def __init__(self, base_url: str = "http://localhost:11434", model: str = "llama3.2"):
        self.base_url = base_url
        self.model = model

    def generate(self, system_prompt: str, user_prompt: str) -> str:
        import httpx
        url = f"{self.base_url}/api/chat"
        payload = {
            "model": self.model,
            "messages": [
                {"role": "system", "content": system_prompt},
                {"role": "user", "content": user_prompt},
            ],
            "stream": False,
            "format": "json",
        }
        resp = httpx.post(url, json=payload, timeout=60.0)
        resp.raise_for_status()
        return resp.json().get("message", {}).get("content", "{}")

class ClaudeAdapter:
    def __init__(self, api_key: str = "", model: str = "claude-3-5-sonnet-20241022"):
        self.api_key = api_key or os.getenv("ANTHROPIC_API_KEY", "")
        self.model = model

    def generate(self, system_prompt: str, user_prompt: str) -> str:
        import httpx
        headers = {
            "x-api-key": self.api_key,
            "anthropic-version": "2023-06-01",
            "content-type": "application/json",
        }
        payload = {
            "model": self.model,
            "max_tokens": 1024,
            "system": system_prompt,
            "messages": [{"role": "user", "content": user_prompt}],
        }
        resp = httpx.post("https://api.anthropic.com/v1/messages", headers=headers, json=payload, timeout=60.0)
        resp.raise_for_status()
        content = resp.json().get("content", [])
        if content and "text" in content[0]:
            return content[0]["text"]
        return "{}"

def get_adapter() -> ModelAdapter:
    provider = os.getenv("LLM_PROVIDER", "stub").lower()
    if provider == "ollama":
        base_url = os.getenv("OLLAMA_BASE_URL", "http://localhost:11434")
        model = os.getenv("OLLAMA_MODEL", "llama3.2")
        return OllamaAdapter(base_url, model)
    elif provider == "claude":
        api_key = os.getenv("ANTHROPIC_API_KEY", "")
        model = os.getenv("CLAUDE_MODEL", "claude-3-5-sonnet-20241022")
        return ClaudeAdapter(api_key, model)
    return StubAdapter()
