package sim

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"sort"

	"github.com/econosim/econosim/internal/config"
	"github.com/econosim/econosim/internal/ledger"
	"github.com/google/uuid"
)

// DailyMetric captures economy health metrics at the end of a simulated day.
type DailyMetric struct {
	Day             int32   `json:"day"`
	Currency        int16   `json:"currency"`
	Minted          int64   `json:"minted"`
	Destroyed       int64   `json:"destroyed"`
	NetFlow         int64   `json:"net_flow"`
	MoneySupply     int64   `json:"money_supply"`
	SourceSinkRatio float64 `json:"source_sink_ratio"`
	Velocity        float64 `json:"velocity"`
	Gini            float64 `json:"gini"`
	ActivePlayers   int     `json:"active_players"`
}

// Player represents an active simulated actor.
type Player struct {
	ID        int32
	Archetype string
	Items     map[string]int64
	Cooldowns map[string]int32
	Churned   bool
	prng      *rand.Rand
}

// Result holds the output of a completed simulation run.
type Result struct {
	RunID             uuid.UUID
	Seed              int64
	Days              int
	PlayerCount       int
	LedgerHash        string
	DailyMetrics      []DailyMetric
	PlayerBalances    []ledger.DailyBalance
	TotalEntriesCount int
}

// Engine executes deterministic, event-driven economy simulations.
type Engine struct {
	config     *config.EconomyConfig
	archetypes *config.ArchetypeCollection
	runID      uuid.UUID
	seed       int64
	days       int
	playerCnt  int
	book       *ledger.Book
	writer     ledger.Writer
	queue      *EventQueue
	players    []*Player

	// Account ID mapping
	sourceAccounts map[string]int32
	sinkAccounts   map[string]int32

	dailyMetrics []DailyMetric
}

// NewEngine constructs a deterministic simulation engine.
func NewEngine(
	runID uuid.UUID,
	cfg *config.EconomyConfig,
	archs *config.ArchetypeCollection,
	seed int64,
	days int,
	playerCount int,
	writer ledger.Writer,
) (*Engine, error) {
	if playerCount <= 0 {
		return nil, fmt.Errorf("player count must be positive, got %d", playerCount)
	}
	if days <= 0 {
		return nil, fmt.Errorf("days must be positive, got %d", days)
	}

	book := ledger.NewBook(runID)
	engine := &Engine{
		config:         cfg,
		archetypes:     archs,
		runID:          runID,
		seed:           seed,
		days:           days,
		playerCnt:      playerCount,
		book:           book,
		writer:         writer,
		queue:          NewEventQueue(),
		players:        make([]*Player, 0, playerCount),
		sourceAccounts: make(map[string]int32),
		sinkAccounts:   make(map[string]int32),
		dailyMetrics:   make([]DailyMetric, 0, days),
	}

	engine.initAccounts()
	engine.initPlayers()
	return engine, nil
}

func (e *Engine) initAccounts() {
	var nextAcctID int32 = 1

	// Register source system accounts
	sourceNames := make([]string, 0, len(e.config.Sources))
	for name := range e.config.Sources {
		sourceNames = append(sourceNames, name)
	}
	sort.Strings(sourceNames)
	for _, name := range sourceNames {
		id := nextAcctID
		nextAcctID++
		e.sourceAccounts[name] = id
		e.book.RegisterAccount(id, ledger.KindSource, name, "")
	}

	// Register sink system accounts
	sinkNames := make([]string, 0, len(e.config.Sinks))
	for name := range e.config.Sinks {
		sinkNames = append(sinkNames, name)
	}
	sort.Strings(sinkNames)
	for _, name := range sinkNames {
		id := nextAcctID
		nextAcctID++
		e.sinkAccounts[name] = id
		e.book.RegisterAccount(id, ledger.KindSink, name, "")
	}
}

func (e *Engine) initPlayers() {
	archetypeNames := []string{"casual", "grinder", "spender", "hoarder"}
	// Distribution: 40% casual, 30% grinder, 20% spender, 10% hoarder
	weights := []int{40, 30, 20, 10}

	for i := 0; i < e.playerCnt; i++ {
		playerID := int32(1000 + i)

		// Deterministic archetype assignment
		bucket := (i * 100) / e.playerCnt
		var archName string
		cum := 0
		for idx, w := range weights {
			cum += w
			if bucket < cum || idx == len(weights)-1 {
				archName = archetypeNames[idx]
				break
			}
		}

		// Independent, deterministic PRNG stream derived from run seed and playerID
		pcg := rand.New(rand.NewPCG(uint64(e.seed), uint64(playerID)))

		player := &Player{
			ID:        playerID,
			Archetype: archName,
			Items:     make(map[string]int64),
			Cooldowns: make(map[string]int32),
			Churned:   false,
			prng:      pcg,
		}
		e.players = append(e.players, player)
		e.book.RegisterAccount(playerID, ledger.KindPlayer, fmt.Sprintf("player_%d", playerID), archName)
	}

	// Ensure players are in stable sorted order by ID
	sort.Slice(e.players, func(i, j int) bool {
		return e.players[i].ID < e.players[j].ID
	})
}

// Run executes the complete multi-day simulation loop deterministically.
func (e *Engine) Run(ctx context.Context) (*Result, error) {
	for day := int32(1); day <= int32(e.days); day++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		e.simulateDay(day)

		// End-of-day: Invariant check
		ok, playerTotal, minted, destroyed, invErr := e.book.Invariant(ledger.CurrencyGold)
		if !ok || invErr != nil {
			return nil, fmt.Errorf("ledger invariant broken on day %d: %w", day, invErr)
		}

		// Snapshot balances
		snaps := e.book.DailySnapshots(day, ledger.CurrencyGold)
		if e.writer != nil {
			_ = e.writer.WriteBalances(ctx, snaps)
			_ = e.writer.WriteEntries(ctx, e.book.DrainEntries())
		}

		// Calculate Daily Metrics
		netFlow := minted - destroyed
		moneySupply := playerTotal
		var ratio float64
		if destroyed > 0 {
			ratio = float64(minted) / float64(destroyed)
		} else {
			ratio = float64(minted)
		}

		activeCount := 0
		balances := make([]int64, 0, len(e.players))
		for _, p := range e.players {
			if !p.Churned {
				activeCount++
			}
			balances = append(balances, e.book.GetBalance(p.ID, ledger.CurrencyGold))
		}

		gini := calculateGini(balances)
		velocity := calculateVelocity(moneySupply, destroyed)

		metric := DailyMetric{
			Day:             day,
			Currency:        int16(ledger.CurrencyGold),
			Minted:          minted,
			Destroyed:       destroyed,
			NetFlow:         netFlow,
			MoneySupply:     moneySupply,
			SourceSinkRatio: ratio,
			Velocity:        velocity,
			Gini:            gini,
			ActivePlayers:   activeCount,
		}
		e.dailyMetrics = append(e.dailyMetrics, metric)
	}

	if e.writer != nil {
		_ = e.writer.Flush(ctx)
	}

	ledgerHash := e.book.LedgerHash()
	return &Result{
		RunID:             e.runID,
		Seed:              e.seed,
		Days:              e.days,
		PlayerCount:       e.playerCnt,
		LedgerHash:        ledgerHash,
		DailyMetrics:      e.dailyMetrics,
		TotalEntriesCount: int(e.book.SeqCount()),
	}, nil
}

func (e *Engine) simulateDay(day int32) {
	for _, p := range e.players {
		if p.Churned {
			continue
		}

		archCfg, exists := e.archetypes.Archetypes[p.Archetype]
		if !exists {
			continue
		}

		// Churn check
		if p.prng.Float64() < archCfg.ChurnProbability {
			p.Churned = true
			continue
		}

		// Sessions per day
		minSessions := archCfg.SessionsPerDay.Min
		maxSessions := archCfg.SessionsPerDay.Max
		numSessions := minSessions
		if maxSessions > minSessions {
			numSessions += p.prng.IntN(maxSessions - minSessions + 1)
		}

		for s := 0; s < numSessions; s++ {
			e.simulatePlayerSession(day, p, archCfg)
		}
	}
}

func (e *Engine) simulatePlayerSession(day int32, p *Player, arch config.ArchetypeConfig) {
	// 1. Daily Login
	if day >= p.Cooldowns["daily_login"] {
		if srcCfg, ok := e.config.Sources["daily_login"]; ok {
			amt := e.sampleAmount(srcCfg.Distribution, p.prng)
			srcAcct := e.sourceAccounts["daily_login"]
			_, _ = e.book.Transfer(day, srcAcct, p.ID, ledger.CurrencyGold, amt, ledger.ReasonDailyLogin, 0)
			cooldown := int32(srcCfg.CooldownDays)
			if cooldown <= 0 {
				cooldown = 1
			}
			p.Cooldowns["daily_login"] = day + cooldown
		}
	}

	// 2. Quest
	if p.prng.Float64() < arch.ActionWeights["quest"] {
		if srcCfg, ok := e.config.Sources["quest_reward"]; ok {
			amt := e.sampleAmount(srcCfg.Distribution, p.prng)
			srcAcct := e.sourceAccounts["quest_reward"]
			_, _ = e.book.Transfer(day, srcAcct, p.ID, ledger.CurrencyGold, amt, ledger.ReasonQuestReward, 0)
		}
	}

	// 3. Monster Hunt
	if p.prng.Float64() < arch.ActionWeights["monster_hunt"] {
		if srcCfg, ok := e.config.Sources["monster_drop"]; ok {
			amt := e.sampleAmount(srcCfg.Distribution, p.prng)

			// Exploit check: drop_bug
			if e.config.Exploits.Enabled && e.config.Exploits.DropBug.Enabled {
				if int(day) >= e.config.Exploits.DropBug.StartDay {
					mult := e.config.Exploits.DropBug.Multiplier
					if mult > 1 {
						amt *= mult
					}
				}
			}

			srcAcct := e.sourceAccounts["monster_drop"]
			_, _ = e.book.Transfer(day, srcAcct, p.ID, ledger.CurrencyGold, amt, ledger.ReasonMonsterDrop, 0)

			// Grinders harvest iron_ore
			p.Items["iron_ore"] += 1
		}
	}

	// 4. Shop Purchases
	currentGold := e.book.GetBalance(p.ID, ledger.CurrencyGold)
	if currentGold > 100 && p.prng.Float64() < arch.SpendPropensity {
		potionPrice := int64(50)
		if item, ok := e.config.Items["health_potion"]; ok {
			if gp, exists := item.ReferencePrice["gold"]; exists {
				potionPrice = gp
			}
		}
		if currentGold >= potionPrice {
			sinkAcct := e.sinkAccounts["shop_purchase"]
			_, err := e.book.Transfer(day, p.ID, sinkAcct, ledger.CurrencyGold, potionPrice, ledger.ReasonShopPurchase, 0)
			if err == nil {
				p.Items["health_potion"] += 1
			}
		}
	}

	// 5. Crafting
	if p.Items["iron_ore"] >= 3 {
		craftFee := int64(30)
		if sink, ok := e.config.Sinks["crafting_fee"]; ok {
			if sink.BaseAmount > 0 {
				craftFee = sink.BaseAmount
			}
		}

		if e.book.GetBalance(p.ID, ledger.CurrencyGold) >= craftFee {
			sinkAcct := e.sinkAccounts["crafting_fee"]
			_, err := e.book.Transfer(day, p.ID, sinkAcct, ledger.CurrencyGold, craftFee, ledger.ReasonCraftingFee, 0)
			if err == nil {
				p.Items["iron_ore"] -= 3
				p.Items["iron_sword"] += 1

				// Exploit check: recipe_arbitrage
				if e.config.Exploits.Enabled && e.config.Exploits.RecipeArbitrage.Enabled {
					if e.config.Exploits.RecipeArbitrage.BonusGold > 0 {
						srcAcct := e.sourceAccounts["daily_login"]
						bonus := e.config.Exploits.RecipeArbitrage.BonusGold
						_, _ = e.book.Transfer(day, srcAcct, p.ID, ledger.CurrencyGold, bonus, ledger.ReasonExploit, 0)
					}
				}
			}
		}
	}

	// 6. Repair Costs
	if p.Items["iron_sword"] > 0 && p.prng.Float64() < arch.ActionWeights["repair"] {
		repairFee := int64(25)
		if sink, ok := e.config.Sinks["repair_cost"]; ok {
			if sink.BaseAmount > 0 {
				repairFee = sink.BaseAmount
			}
		}

		// Exploit check: sink_bypass
		if e.config.Exploits.Enabled && e.config.Exploits.SinkBypass.Enabled {
			if int(day) >= e.config.Exploits.SinkBypass.StartDay {
				repairFee = 0
			}
		}

		if repairFee > 0 && e.book.GetBalance(p.ID, ledger.CurrencyGold) >= repairFee {
			sinkAcct := e.sinkAccounts["repair_cost"]
			_, _ = e.book.Transfer(day, p.ID, sinkAcct, ledger.CurrencyGold, repairFee, ledger.ReasonRepairCost, 0)
		}
	}
}

func (e *Engine) sampleAmount(dist config.DistributionConfig, prng *rand.Rand) int64 {
	switch dist.Type {
	case "fixed":
		if dist.Amount <= 0 {
			return 1
		}
		return dist.Amount
	case "uniform":
		minVal := dist.Min
		maxVal := dist.Max
		if maxVal <= minVal {
			return minVal
		}
		return minVal + prng.Int64N(maxVal-minVal+1)
	case "lognormal":
		mean := dist.Mean
		stddev := dist.Stddev
		if stddev <= 0 {
			stddev = mean * 0.25
		}
		val := math.Exp(prng.NormFloat64()*0.4 + math.Log(mean))
		if val < 1 {
			val = 1
		}
		return int64(math.Round(val))
	default:
		return 10
	}
}

// calculateGini computes the Gini inequality coefficient using sorted integer accumulation.
func calculateGini(balances []int64) float64 {
	n := len(balances)
	if n <= 1 {
		return 0.0
	}

	sorted := make([]int64, n)
	copy(sorted, balances)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })

	var totalSum int64 = 0
	var weightedSum int64 = 0

	for i, b := range sorted {
		if b < 0 {
			b = 0
		}
		totalSum += b
		weightedSum += int64(i+1) * b
	}

	if totalSum == 0 {
		return 0.0
	}

	// G = (2 * \sum (i * y_i) - (n + 1) * \sum y_i) / (n * \sum y_i)
	num := float64(2*weightedSum - int64(n+1)*totalSum)
	den := float64(int64(n) * totalSum)
	gini := num / den
	if gini < 0 {
		return 0.0
	}
	if gini > 1.0 {
		return 1.0
	}
	return gini
}

// calculateVelocity computes currency turnover velocity.
func calculateVelocity(moneySupply, destroyed int64) float64 {
	if moneySupply <= 0 {
		return 0.0
	}
	return float64(destroyed) / float64(moneySupply)
}
