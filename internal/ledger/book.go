package ledger

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"hash"
	"sync"

	"github.com/google/uuid"
)

// ErrOverdraft is returned when an account would have a negative balance where prohibited.
var ErrOverdraft = fmt.Errorf("insufficient funds: overdraft prohibited")

// ErrInvalidAmount is returned when an amount is non-positive.
var ErrInvalidAmount = fmt.Errorf("transfer amount must be strictly positive")

// ErrAccountNotFound is returned when an account ID has not been registered.
var ErrAccountNotFound = fmt.Errorf("account not found")

// Book represents the in-memory double-entry ledger for a simulation run.
type Book struct {
	mu          sync.RWMutex
	runID       uuid.UUID
	accounts    map[int32]Account
	balances    map[int32]map[Currency]int64
	entries     []Entry
	seqCounter  int64
	hasher      hash.Hash
	ledgerHash  string
}

// NewBook creates an initialized in-memory ledger book.
func NewBook(runID uuid.UUID) *Book {
	return &Book{
		runID:      runID,
		accounts:   make(map[int32]Account),
		balances:   make(map[int32]map[Currency]int64),
		entries:    make([]Entry, 0, 1024),
		seqCounter: 0,
		hasher:     sha256.New(),
	}
}

// RegisterAccount adds an account to the ledger book.
func (b *Book) RegisterAccount(id int32, kind AccountKind, ref string, archetype string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.accounts[id] = Account{
		ID:        id,
		Kind:      kind,
		Ref:       ref,
		Archetype: archetype,
	}
	if _, ok := b.balances[id]; !ok {
		b.balances[id] = make(map[Currency]int64)
	}
}

// GetAccount returns account details.
func (b *Book) GetAccount(id int32) (Account, bool) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	acct, ok := b.accounts[id]
	return acct, ok
}

// GetBalance returns the balance for a specific account and currency.
func (b *Book) GetBalance(id int32, currency Currency) int64 {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if curMap, ok := b.balances[id]; ok {
		return curMap[currency]
	}
	return 0
}

// Transfer moves funds atomically from one account to another.
func (b *Book) Transfer(day int32, fromID, toID int32, currency Currency, amount int64, reason Reason, refID int32) (*Entry, error) {
	if amount <= 0 {
		return nil, fmt.Errorf("%w: requested %d", ErrInvalidAmount, amount)
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	fromAcct, ok := b.accounts[fromID]
	if !ok {
		return nil, fmt.Errorf("%w: from account %d", ErrAccountNotFound, fromID)
	}
	_, ok = b.accounts[toID]
	if !ok {
		return nil, fmt.Errorf("%w: to account %d", ErrAccountNotFound, toID)
	}

	// Player accounts cannot overdraft.
	if fromAcct.Kind == KindPlayer {
		currentFrom := b.balances[fromID][currency]
		if currentFrom < amount {
			return nil, fmt.Errorf("%w: player %d has %d, attempted to transfer %d", ErrOverdraft, fromID, currentFrom, amount)
		}
	}

	// Update balances
	b.balances[fromID][currency] -= amount
	b.balances[toID][currency] += amount

	b.seqCounter++
	entry := Entry{
		RunID:       b.runID,
		Seq:         b.seqCounter,
		Day:         day,
		FromAccount: fromID,
		ToAccount:   toID,
		Currency:    currency,
		Amount:      amount,
		Reason:      reason,
		RefID:       refID,
	}
	b.entries = append(b.entries, entry)

	// Update rolling SHA-256 hash
	var buf [40]byte
	binary.BigEndian.PutUint64(buf[0:8], uint64(entry.Seq))
	binary.BigEndian.PutUint32(buf[8:12], uint32(entry.Day))
	binary.BigEndian.PutUint32(buf[12:16], uint32(entry.FromAccount))
	binary.BigEndian.PutUint32(buf[16:20], uint32(entry.ToAccount))
	binary.BigEndian.PutUint16(buf[20:22], uint16(entry.Currency))
	binary.BigEndian.PutUint64(buf[22:30], uint64(entry.Amount))
	binary.BigEndian.PutUint16(buf[30:32], uint16(entry.Reason))
	binary.BigEndian.PutUint32(buf[32:36], uint32(entry.RefID))
	b.hasher.Write(buf[:36])

	return &entry, nil
}

// Invariant checks that sum of all balances == 0 and sum(player) == minted - destroyed.
func (b *Book) Invariant(currency Currency) (bool, int64, int64, int64, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	var sumTotal int64 = 0
	var playerTotal int64 = 0
	var mintedTotal int64 = 0
	var destroyedTotal int64 = 0

	for acctID, acct := range b.accounts {
		bal := b.balances[acctID][currency]
		sumTotal += bal

		switch acct.Kind {
		case KindPlayer:
			if bal < 0 {
				return false, 0, 0, 0, fmt.Errorf("invariant broken: player %d balance is negative (%d)", acctID, bal)
			}
			playerTotal += bal
		case KindSource:
			// Minted currency is negative balance on source account
			if bal > 0 {
				return false, 0, 0, 0, fmt.Errorf("invariant broken: source %d balance is positive (%d)", acctID, bal)
			}
			mintedTotal += (-bal)
		case KindSink:
			// Destroyed currency is positive balance on sink account
			if bal < 0 {
				return false, 0, 0, 0, fmt.Errorf("invariant broken: sink %d balance is negative (%d)", acctID, bal)
			}
			destroyedTotal += bal
		}
	}

	if sumTotal != 0 {
		return false, playerTotal, mintedTotal, destroyedTotal, fmt.Errorf("invariant broken: sum of all balances is %d != 0", sumTotal)
	}

	expectedPlayerTotal := mintedTotal - destroyedTotal
	if playerTotal != expectedPlayerTotal {
		return false, playerTotal, mintedTotal, destroyedTotal, fmt.Errorf("invariant broken: player total (%d) != minted - destroyed (%d - %d = %d)", playerTotal, mintedTotal, destroyedTotal, expectedPlayerTotal)
	}

	return true, playerTotal, mintedTotal, destroyedTotal, nil
}

// LedgerHash computes and returns the rolling SHA-256 hash.
func (b *Book) LedgerHash() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.ledgerHash == "" {
		sum := b.hasher.Sum(nil)
		b.ledgerHash = hex.EncodeToString(sum)
	}
	return b.ledgerHash
}

// DailySnapshots returns player balances at the end of a day.
func (b *Book) DailySnapshots(day int32, currency Currency) []DailyBalance {
	b.mu.RLock()
	defer b.mu.RUnlock()

	snapshots := make([]DailyBalance, 0, len(b.accounts))
	for acctID, acct := range b.accounts {
		if acct.Kind == KindPlayer {
			snapshots = append(snapshots, DailyBalance{
				RunID:     b.runID,
				Day:       day,
				AccountID: acctID,
				Currency:  currency,
				Balance:   b.balances[acctID][currency],
			})
		}
	}
	return snapshots
}

// Entries returns all recorded entries.
func (b *Book) Entries() []Entry {
	b.mu.RLock()
	defer b.mu.RUnlock()
	res := make([]Entry, len(b.entries))
	copy(res, b.entries)
	return res
}

// DrainEntries removes and returns buffered entries.
func (b *Book) DrainEntries() []Entry {
	b.mu.Lock()
	defer b.mu.Unlock()
	res := b.entries
	b.entries = make([]Entry, 0, 1024)
	return res
}

// SeqCount returns the total number of entries recorded across the lifecycle of the book.
func (b *Book) SeqCount() int64 {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.seqCounter
}

