package config

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// CurrencyConfig defines a game currency.
type CurrencyConfig struct {
	MinorUnits  int64  `json:"minor_units" yaml:"minor_units"`
	Description string `json:"description" yaml:"description"`
}

// ItemConfig defines an in-game item and reference prices.
type ItemConfig struct {
	ReferencePrice map[string]int64 `json:"reference_price" yaml:"reference_price"`
}

// DistributionConfig models reward/currency amount distributions.
type DistributionConfig struct {
	Type   string  `json:"type" yaml:"type"` // "fixed", "uniform", "lognormal"
	Amount int64   `json:"amount,omitempty" yaml:"amount,omitempty"`
	Min    int64   `json:"min,omitempty" yaml:"min,omitempty"`
	Max    int64   `json:"max,omitempty" yaml:"max,omitempty"`
	Mean   float64 `json:"mean,omitempty" yaml:"mean,omitempty"`
	Stddev float64 `json:"stddev,omitempty" yaml:"stddev,omitempty"`
}

// SourceConfig models a currency minting source.
type SourceConfig struct {
	Currency     string             `json:"currency" yaml:"currency"`
	Distribution DistributionConfig `json:"distribution" yaml:"distribution"`
	CooldownDays int                `json:"cooldown_days" yaml:"cooldown_days"`
	Eligibility  string             `json:"eligibility" yaml:"eligibility"`
}

// SinkConfig models a currency destruction sink.
type SinkConfig struct {
	Currency    string `json:"currency" yaml:"currency"`
	CostType    string `json:"cost_type" yaml:"cost_type"` // "fixed", "item_price", "basis_points"
	BaseAmount  int64  `json:"base_amount,omitempty" yaml:"base_amount,omitempty"`
	BasisPoints int64  `json:"basis_points,omitempty" yaml:"basis_points,omitempty"`
	Eligibility string `json:"eligibility" yaml:"eligibility"`
}

// RecipeIO defines inputs or outputs of crafting.
type RecipeIO struct {
	Items    map[string]int64 `json:"items,omitempty" yaml:"items,omitempty"`
	Currency map[string]int64 `json:"currency,omitempty" yaml:"currency,omitempty"`
}

// RecipeConfig models item crafting recipes.
type RecipeConfig struct {
	Inputs  RecipeIO `json:"inputs" yaml:"inputs"`
	Outputs RecipeIO `json:"outputs" yaml:"outputs"`
}

// TunableConfig defines parameter bounds and constraints for the advisor.
type TunableConfig struct {
	Default    float64 `json:"default" yaml:"default"`
	Min        float64 `json:"min" yaml:"min"`
	Max        float64 `json:"max" yaml:"max"`
	MaxStepPct float64 `json:"max_step_pct" yaml:"max_step_pct"`
}

// RecipeArbitrageConfig defines an exploit that crafts value exceeding cost.
type RecipeArbitrageConfig struct {
	Enabled   bool   `json:"enabled" yaml:"enabled"`
	Recipe    string `json:"recipe" yaml:"recipe"`
	BonusGold int64  `json:"bonus_gold" yaml:"bonus_gold"`
}

// DropBugConfig defines an exploit with multiplied monster drop amounts.
type DropBugConfig struct {
	Enabled    bool  `json:"enabled" yaml:"enabled"`
	Multiplier int64 `json:"multiplier" yaml:"multiplier"`
	StartDay   int   `json:"start_day" yaml:"start_day"`
}

// SinkBypassConfig defines an exploit where a sink charge is silently zeroed.
type SinkBypassConfig struct {
	Enabled  bool   `json:"enabled" yaml:"enabled"`
	Sink     string `json:"sink" yaml:"sink"`
	StartDay int    `json:"start_day" yaml:"start_day"`
}

// DupeConfig defines an exploit where an item trade duplicates items.
type DupeConfig struct {
	Enabled        bool  `json:"enabled" yaml:"enabled"`
	ProbabilityBps int64 `json:"probability_bps" yaml:"probability_bps"`
	StartDay       int   `json:"start_day" yaml:"start_day"`
}

// ExploitsConfig contains exploit injection controls for testing and evals.
type ExploitsConfig struct {
	Enabled         bool                  `json:"enabled" yaml:"enabled"`
	RecipeArbitrage RecipeArbitrageConfig `json:"recipe_arbitrage" yaml:"recipe_arbitrage"`
	DropBug         DropBugConfig         `json:"drop_bug" yaml:"drop_bug"`
	SinkBypass      SinkBypassConfig      `json:"sink_bypass" yaml:"sink_bypass"`
	Dupe            DupeConfig            `json:"dupe" yaml:"dupe"`
}

// EconomyConfig represents the entire game economy definition.
type EconomyConfig struct {
	Version    string                   `json:"version" yaml:"version"`
	Currencies map[string]CurrencyConfig `json:"currencies" yaml:"currencies"`
	Items      map[string]ItemConfig     `json:"items" yaml:"items"`
	Sources    map[string]SourceConfig   `json:"sources" yaml:"sources"`
	Sinks      map[string]SinkConfig     `json:"sinks" yaml:"sinks"`
	Recipes    map[string]RecipeConfig   `json:"recipes" yaml:"recipes"`
	Tunables   map[string]TunableConfig  `json:"tunables" yaml:"tunables"`
	Exploits   ExploitsConfig           `json:"exploits" yaml:"exploits"`
}

// RangeConfig is an integer [min, max] range.
type RangeConfig struct {
	Min int `json:"min" yaml:"min"`
	Max int `json:"max" yaml:"max"`
}

// ArchetypeConfig defines behavioral parameters for a player archetype.
type ArchetypeConfig struct {
	Description       string             `json:"description" yaml:"description"`
	SessionsPerDay    RangeConfig        `json:"sessions_per_day" yaml:"sessions_per_day"`
	SpendPropensity   float64            `json:"spend_propensity" yaml:"spend_propensity"`
	SavingsTargetGold int64              `json:"savings_target_gold" yaml:"savings_target_gold"`
	ChurnProbability  float64            `json:"churn_probability" yaml:"churn_probability"`
	ActionWeights     map[string]float64 `json:"action_weights" yaml:"action_weights"`
}

// ArchetypeCollection stores the set of archetypes.
type ArchetypeCollection struct {
	Version    string                     `json:"version" yaml:"version"`
	Archetypes map[string]ArchetypeConfig `json:"archetypes" yaml:"archetypes"`
}

// LoadEconomyConfig loads and validates economy config from a YAML file.
func LoadEconomyConfig(filePath string) (*EconomyConfig, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("reading economy config file: %w", err)
	}
	return ParseEconomyConfigYAML(data)
}

// ParseEconomyConfigYAML parses and validates economy config bytes.
func ParseEconomyConfigYAML(data []byte) (*EconomyConfig, error) {
	var cfg EconomyConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("unmarshaling economy config YAML: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("validating economy config: %w", err)
	}
	return &cfg, nil
}

// LoadArchetypes loads and validates archetypes from a YAML file.
func LoadArchetypes(filePath string) (*ArchetypeCollection, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("reading archetypes file: %w", err)
	}
	var archs ArchetypeCollection
	if err := yaml.Unmarshal(data, &archs); err != nil {
		return nil, fmt.Errorf("unmarshaling archetypes YAML: %w", err)
	}
	if err := archs.Validate(); err != nil {
		return nil, fmt.Errorf("validating archetypes: %w", err)
	}
	return &archs, nil
}

// Validate checks internal consistency and rules.
func (c *EconomyConfig) Validate() error {
	if len(c.Currencies) == 0 {
		return fmt.Errorf("at least one currency must be defined")
	}

	for curName, cur := range c.Currencies {
		if cur.MinorUnits <= 0 {
			return fmt.Errorf("currency '%s' minor_units must be positive, got %d", curName, cur.MinorUnits)
		}
	}

	for itemName, item := range c.Items {
		for cur, price := range item.ReferencePrice {
			if _, exists := c.Currencies[cur]; !exists {
				return fmt.Errorf("item '%s' references undefined currency '%s'", itemName, cur)
			}
			if price < 0 {
				return fmt.Errorf("item '%s' price for currency '%s' cannot be negative (%d)", itemName, cur, price)
			}
		}
	}

	for srcName, src := range c.Sources {
		if _, exists := c.Currencies[src.Currency]; !exists {
			return fmt.Errorf("source '%s' references undefined currency '%s'", srcName, src.Currency)
		}
		if src.CooldownDays < 0 {
			return fmt.Errorf("source '%s' cooldown_days cannot be negative", srcName)
		}
		switch src.Distribution.Type {
		case "fixed":
			if src.Distribution.Amount < 0 {
				return fmt.Errorf("source '%s' fixed amount cannot be negative", srcName)
			}
		case "uniform":
			if src.Distribution.Min < 0 || src.Distribution.Max < src.Distribution.Min {
				return fmt.Errorf("source '%s' uniform distribution invalid [min=%d, max=%d]", srcName, src.Distribution.Min, src.Distribution.Max)
			}
		case "lognormal":
			if src.Distribution.Mean <= 0 {
				return fmt.Errorf("source '%s' lognormal mean must be positive", srcName)
			}
		default:
			return fmt.Errorf("source '%s' unknown distribution type '%s'", srcName, src.Distribution.Type)
		}
	}

	for sinkName, sink := range c.Sinks {
		if _, exists := c.Currencies[sink.Currency]; !exists {
			return fmt.Errorf("sink '%s' references undefined currency '%s'", sinkName, sink.Currency)
		}
		if sink.BaseAmount < 0 {
			return fmt.Errorf("sink '%s' base_amount cannot be negative", sinkName)
		}
		if sink.BasisPoints < 0 || sink.BasisPoints > 10000 {
			return fmt.Errorf("sink '%s' basis_points must be in [0, 10000], got %d", sinkName, sink.BasisPoints)
		}
	}

	for recipeName, recipe := range c.Recipes {
		for item := range recipe.Inputs.Items {
			if _, exists := c.Items[item]; !exists {
				return fmt.Errorf("recipe '%s' input references undefined item '%s'", recipeName, item)
			}
		}
		for cur, amt := range recipe.Inputs.Currency {
			if _, exists := c.Currencies[cur]; !exists {
				return fmt.Errorf("recipe '%s' input references undefined currency '%s'", recipeName, cur)
			}
			if amt < 0 {
				return fmt.Errorf("recipe '%s' input currency '%s' cannot be negative (%d)", recipeName, cur, amt)
			}
		}
		for item := range recipe.Outputs.Items {
			if _, exists := c.Items[item]; !exists {
				return fmt.Errorf("recipe '%s' output references undefined item '%s'", recipeName, item)
			}
		}
		for cur, amt := range recipe.Outputs.Currency {
			if _, exists := c.Currencies[cur]; !exists {
				return fmt.Errorf("recipe '%s' output references undefined currency '%s'", recipeName, cur)
			}
			if amt < 0 {
				return fmt.Errorf("recipe '%s' output currency '%s' cannot be negative (%d)", recipeName, cur, amt)
			}
		}
	}

	for tunableKey, tunable := range c.Tunables {
		if tunable.Min > tunable.Max {
			return fmt.Errorf("tunable '%s' min (%f) exceeds max (%f)", tunableKey, tunable.Min, tunable.Max)
		}
		if tunable.Default < tunable.Min || tunable.Default > tunable.Max {
			return fmt.Errorf("tunable '%s' default (%f) must be between min (%f) and max (%f)", tunableKey, tunable.Default, tunable.Min, tunable.Max)
		}
		if tunable.MaxStepPct <= 0 || tunable.MaxStepPct > 100 {
			return fmt.Errorf("tunable '%s' max_step_pct must be between 0 and 100, got %f", tunableKey, tunable.MaxStepPct)
		}
	}

	return nil
}

// Validate checks archetype sanity.
func (a *ArchetypeCollection) Validate() error {
	if len(a.Archetypes) == 0 {
		return fmt.Errorf("at least one archetype must be defined")
	}
	for name, arch := range a.Archetypes {
		if arch.SessionsPerDay.Min <= 0 || arch.SessionsPerDay.Max < arch.SessionsPerDay.Min {
			return fmt.Errorf("archetype '%s' invalid sessions_per_day range [%d, %d]", name, arch.SessionsPerDay.Min, arch.SessionsPerDay.Max)
		}
		if arch.SpendPropensity < 0 || arch.SpendPropensity > 1 {
			return fmt.Errorf("archetype '%s' spend_propensity must be in [0, 1], got %f", name, arch.SpendPropensity)
		}
		if arch.ChurnProbability < 0 || arch.ChurnProbability > 1 {
			return fmt.Errorf("archetype '%s' churn_probability must be in [0, 1], got %f", name, arch.ChurnProbability)
		}
	}
	return nil
}

// CanonicalJSON produces deterministic JSON with sorted keys.
func (c *EconomyConfig) CanonicalJSON() ([]byte, error) {
	raw, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	var data interface{}
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	return marshalCanonical(data)
}

// ConfigHash computes a stable SHA-256 hash of canonical JSON.
func (c *EconomyConfig) ConfigHash() (string, error) {
	canonicalBytes, err := c.CanonicalJSON()
	if err != nil {
		return "", fmt.Errorf("generating canonical JSON for config hash: %w", err)
	}
	h := sha256.Sum256(canonicalBytes)
	return hex.EncodeToString(h[:]), nil
}

func marshalCanonical(v interface{}) ([]byte, error) {
	switch val := v.(type) {
	case map[string]interface{}:
		keys := make([]string, 0, len(val))
		for k := range val {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var b strings.Builder
		b.WriteString("{")
		for i, k := range keys {
			if i > 0 {
				b.WriteString(",")
			}
			keyBytes, err := json.Marshal(k)
			if err != nil {
				return nil, err
			}
			b.Write(keyBytes)
			b.WriteString(":")
			valBytes, err := marshalCanonical(val[k])
			if err != nil {
				return nil, err
			}
			b.Write(valBytes)
		}
		b.WriteString("}")
		return []byte(b.String()), nil
	case []interface{}:
		var b strings.Builder
		b.WriteString("[")
		for i, elem := range val {
			if i > 0 {
				b.WriteString(",")
			}
			elemBytes, err := marshalCanonical(elem)
			if err != nil {
				return nil, err
			}
			b.Write(elemBytes)
		}
		b.WriteString("]")
		return []byte(b.String()), nil
	default:
		return json.Marshal(v)
	}
}
