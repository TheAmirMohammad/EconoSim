package config

import (
	"path/filepath"
	"testing"
)

func TestDefaultConfigsLoadAndValidate(t *testing.T) {
	econPath := filepath.Join("..", "..", "configs", "economy.default.yaml")
	econCfg, err := LoadEconomyConfig(econPath)
	if err != nil {
		t.Fatalf("expected default economy config to load, got error: %v", err)
	}
	if len(econCfg.Currencies) == 0 {
		t.Errorf("expected currencies to be defined")
	}

	hash, err := econCfg.ConfigHash()
	if err != nil {
		t.Fatalf("failed to calculate config hash: %v", err)
	}
	if len(hash) != 64 {
		t.Errorf("expected 64-char hex SHA256 hash, got %s", hash)
	}

	archPath := filepath.Join("..", "..", "configs", "archetypes.yaml")
	archs, err := LoadArchetypes(archPath)
	if err != nil {
		t.Fatalf("expected archetypes to load, got error: %v", err)
	}
	if len(archs.Archetypes) != 4 {
		t.Errorf("expected 4 archetypes (casual, grinder, spender, hoarder), got %d", len(archs.Archetypes))
	}
}

func TestConfigValidationRejections(t *testing.T) {
	tests := []struct {
		name    string
		yamlStr string
		errMsg  string
	}{
		{
			name: "undefined currency in item",
			yamlStr: `
currencies:
  gold: { minor_units: 1 }
items:
  sword:
    reference_price:
      ruby: 10
`,
			errMsg: "references undefined currency 'ruby'",
		},
		{
			name: "negative item price",
			yamlStr: `
currencies:
  gold: { minor_units: 1 }
items:
  sword:
    reference_price:
      gold: -10
`,
			errMsg: "cannot be negative",
		},
		{
			name: "undefined item in recipe",
			yamlStr: `
currencies:
  gold: { minor_units: 1 }
items:
  iron: { reference_price: { gold: 10 } }
recipes:
  forge:
    inputs:
      items: { diamond: 1 }
`,
			errMsg: "references undefined item 'diamond'",
		},
		{
			name: "tunable min exceeds max",
			yamlStr: `
currencies:
  gold: { minor_units: 1 }
tunables:
  reward:
    default: 100
    min: 200
    max: 50
    max_step_pct: 20
`,
			errMsg: "min (200.000000) exceeds max (50.000000)",
		},
		{
			name: "tunable default out of range",
			yamlStr: `
currencies:
  gold: { minor_units: 1 }
tunables:
  reward:
    default: 150
    min: 10
    max: 100
    max_step_pct: 20
`,
			errMsg: "must be between min (10.000000) and max (100.000000)",
		},
		{
			name: "invalid basis points in sink",
			yamlStr: `
currencies:
  gold: { minor_units: 1 }
sinks:
  tax:
    currency: gold
    cost_type: basis_points
    basis_points: 12000
`,
			errMsg: "basis_points must be in [0, 10000]",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseEconomyConfigYAML([]byte(tc.yamlStr))
			if err == nil {
				t.Fatalf("expected validation error containing %q, got nil", tc.errMsg)
			}
			if err != nil && tc.errMsg != "" {
				if !contains(err.Error(), tc.errMsg) {
					t.Errorf("expected error to contain %q, got %q", tc.errMsg, err.Error())
				}
			}
		})
	}
}

func TestConfigHashStabilityAcrossKeyOrdering(t *testing.T) {
	yaml1 := `
version: "1.0"
currencies:
  gold: { minor_units: 1 }
  gems: { minor_units: 1 }
items:
  potion: { reference_price: { gold: 50 } }
`
	yaml2 := `
version: "1.0"
items:
  potion: { reference_price: { gold: 50 } }
currencies:
  gems: { minor_units: 1 }
  gold: { minor_units: 1 }
`
	cfg1, err := ParseEconomyConfigYAML([]byte(yaml1))
	if err != nil {
		t.Fatalf("cfg1 parse err: %v", err)
	}
	cfg2, err := ParseEconomyConfigYAML([]byte(yaml2))
	if err != nil {
		t.Fatalf("cfg2 parse err: %v", err)
	}

	hash1, err := cfg1.ConfigHash()
	if err != nil {
		t.Fatalf("hash1 err: %v", err)
	}
	hash2, err := cfg2.ConfigHash()
	if err != nil {
		t.Fatalf("hash2 err: %v", err)
	}

	if hash1 != hash2 {
		t.Errorf("expected hashes to match across key reordering, got %s vs %s", hash1, hash2)
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 || (len(s) > 0 && len(substr) > 0 && searchSubstr(s, substr)))
}

func searchSubstr(s, substr string) bool {
	for i := 0; i+len(substr) <= len(s); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
