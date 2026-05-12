package ledger

import "github.com/google/uuid"

// AccountKind distinguishes players from system sources and sinks.
type AccountKind int8

const (
	KindPlayer AccountKind = 1
	KindSource AccountKind = 2
	KindSink   AccountKind = 3
)

func (k AccountKind) String() string {
	switch k {
	case KindPlayer:
		return "player"
	case KindSource:
		return "source"
	case KindSink:
		return "sink"
	default:
		return "unknown"
	}
}

// Currency identifies in-game currencies.
type Currency int16

const (
	CurrencyGold Currency = 1
	CurrencyGems Currency = 2
)

// Reason distinguishes reasons for currency transfers.
type Reason int16

const (
	ReasonUnknown       Reason = 0
	ReasonDailyLogin    Reason = 1
	ReasonQuestReward   Reason = 2
	ReasonMonsterDrop   Reason = 3
	ReasonAchievement   Reason = 4
	ReasonShopPurchase  Reason = 5
	ReasonCraftingFee   Reason = 6
	ReasonRepairCost    Reason = 7
	ReasonTradeTax      Reason = 8
	ReasonPlayerTrade   Reason = 9
	ReasonExploit       Reason = 10
)

// Account represents a ledger account.
type Account struct {
	ID        int32
	Kind      AccountKind
	Ref       string // source or sink name, or player UUID
	Archetype string // only for players
}

// Entry is a single double-entry ledger movement.
type Entry struct {
	RunID       uuid.UUID
	Seq         int64
	Day         int32
	FromAccount int32
	ToAccount   int32
	Currency    Currency
	Amount      int64
	Reason      Reason
	RefID       int32
}

// ItemEntry records item transactions between accounts.
type ItemEntry struct {
	RunID       uuid.UUID
	Seq         int64
	Day         int32
	FromAccount int32
	ToAccount   int32
	ItemID      int32
	Quantity    int64
	Reason      Reason
	RefID       int32
}

// DailyBalance snapshot for an account.
type DailyBalance struct {
	RunID     uuid.UUID
	Day       int32
	AccountID int32
	Currency  Currency
	Balance   int64
}
