package ledger

import (
	"context"
	"fmt"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Writer persists ledger entries and balances.
type Writer interface {
	WriteAccounts(ctx context.Context, accounts []Account) error
	WriteEntries(ctx context.Context, entries []Entry) error
	WriteBalances(ctx context.Context, balances []DailyBalance) error
	Flush(ctx context.Context) error
}

// MemoryWriter stores writes in memory for local execution and unit tests.
type MemoryWriter struct {
	mu       sync.Mutex
	Accounts []Account
	Entries  []Entry
	Balances []DailyBalance
}

// NewMemoryWriter creates an in-memory writer.
func NewMemoryWriter() *MemoryWriter {
	return &MemoryWriter{
		Accounts: make([]Account, 0),
		Entries:  make([]Entry, 0),
		Balances: make([]DailyBalance, 0),
	}
}

func (m *MemoryWriter) WriteAccounts(_ context.Context, accounts []Account) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Accounts = append(m.Accounts, accounts...)
	return nil
}

func (m *MemoryWriter) WriteEntries(_ context.Context, entries []Entry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Entries = append(m.Entries, entries...)
	return nil
}

func (m *MemoryWriter) WriteBalances(_ context.Context, balances []DailyBalance) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Balances = append(m.Balances, balances...)
	return nil
}

func (m *MemoryWriter) Flush(_ context.Context) error {
	return nil
}

// PostgresWriter flushes batches into Postgres via COPY protocol.
type PostgresWriter struct {
	pool      *pgxpool.Pool
	batchSize int
	buffer    []Entry
	mu        sync.Mutex
}

// NewPostgresWriter creates a writer backed by PostgreSQL.
func NewPostgresWriter(pool *pgxpool.Pool, batchSize int) *PostgresWriter {
	if batchSize <= 0 {
		batchSize = 25000
	}
	return &PostgresWriter{
		pool:      pool,
		batchSize: batchSize,
		buffer:    make([]Entry, 0, batchSize),
	}
}

func (pw *PostgresWriter) WriteAccounts(ctx context.Context, accounts []Account) error {
	if len(accounts) == 0 || pw.pool == nil {
		return nil
	}

	rows := make([][]interface{}, len(accounts))
	for i, acct := range accounts {
		rows[i] = []interface{}{
			acct.ID,
			acct.Kind.String(),
			acct.Ref,
			acct.Archetype,
		}
	}

	_, err := pw.pool.CopyFrom(
		ctx,
		pgx.Identifier{"accounts"},
		[]string{"account_id", "kind", "ref", "archetype"},
		pgx.CopyFromRows(rows),
	)
	if err != nil {
		return fmt.Errorf("copying accounts to postgres: %w", err)
	}
	return nil
}

func (pw *PostgresWriter) WriteEntries(ctx context.Context, entries []Entry) error {
	pw.mu.Lock()
	defer pw.mu.Unlock()

	pw.buffer = append(pw.buffer, entries...)
	if len(pw.buffer) >= pw.batchSize {
		return pw.flushLocked(ctx)
	}
	return nil
}

func (pw *PostgresWriter) WriteBalances(ctx context.Context, balances []DailyBalance) error {
	if len(balances) == 0 || pw.pool == nil {
		return nil
	}

	rows := make([][]interface{}, len(balances))
	for i, b := range balances {
		rows[i] = []interface{}{
			b.RunID,
			b.Day,
			b.AccountID,
			int16(b.Currency),
			b.Balance,
		}
	}

	_, err := pw.pool.CopyFrom(
		ctx,
		pgx.Identifier{"balances_daily"},
		[]string{"run_id", "day", "account_id", "currency", "balance"},
		pgx.CopyFromRows(rows),
	)
	if err != nil {
		return fmt.Errorf("copying balances to postgres: %w", err)
	}
	return nil
}

func (pw *PostgresWriter) Flush(ctx context.Context) error {
	pw.mu.Lock()
	defer pw.mu.Unlock()
	return pw.flushLocked(ctx)
}

func (pw *PostgresWriter) flushLocked(ctx context.Context) error {
	if len(pw.buffer) == 0 || pw.pool == nil {
		return nil
	}

	rows := make([][]interface{}, len(pw.buffer))
	for i, e := range pw.buffer {
		rows[i] = []interface{}{
			e.RunID,
			e.Seq,
			e.Day,
			e.FromAccount,
			e.ToAccount,
			int16(e.Currency),
			e.Amount,
			int16(e.Reason),
			e.RefID,
		}
	}

	_, err := pw.pool.CopyFrom(
		ctx,
		pgx.Identifier{"ledger_entries"},
		[]string{"run_id", "seq", "day", "from_account", "to_account", "currency", "amount", "reason", "ref_id"},
		pgx.CopyFromRows(rows),
	)
	if err != nil {
		return fmt.Errorf("copying ledger entries to postgres: %w", err)
	}

	pw.buffer = pw.buffer[:0]
	return nil
}
