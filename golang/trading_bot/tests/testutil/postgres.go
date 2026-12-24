package testutil

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	tradingbotdb "trading_bot/internal/database"

	shareddb "qn.expenditure/shared/database"
)

// postgresImage matches the image used by credentials/qex/docker-compose.yml.
const postgresImage = "postgres:17-alpine"

var (
	pgOnce     sync.Once
	pgDB       *sql.DB
	pgStartErr error
)

// Postgres returns a migrated, empty test database. The first call in a test
// binary starts one Postgres container that all tests in the package share; the
// testcontainers reaper removes it when the process exits. Tables are truncated
// on every call, so tests using it must not run in parallel.
//
// When Docker is unavailable the calling test is skipped, unless the CI
// environment variable is set, in which case it fails. Pure tests in the same
// package are unaffected.
func Postgres(t *testing.T) *sql.DB {
	t.Helper()
	pgOnce.Do(func() {
		_, pgDB, pgStartErr = startPostgres(context.Background())
	})
	if pgStartErr != nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("Postgres testcontainer unavailable: %v", pgStartErr)
		}
		t.Skipf("Postgres testcontainer unavailable (is Docker running?): %v", pgStartErr)
	}
	ResetTables(t, pgDB)
	return pgDB
}

func startPostgres(ctx context.Context) (*postgres.PostgresContainer, *sql.DB, error) {
	ctr, err := postgres.Run(ctx, postgresImage,
		postgres.WithDatabase("trading_bot"),
		postgres.WithUsername("postgres"),
		postgres.WithPassword("postgres"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(60*time.Second),
		),
	)
	if err != nil {
		return nil, nil, err
	}

	connStr, err := ctr.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		_ = testcontainers.TerminateContainer(ctr)
		return nil, nil, err
	}

	db, err := shareddb.OpenPostgres(connStr)
	if err != nil {
		_ = testcontainers.TerminateContainer(ctr)
		return nil, nil, err
	}

	if err := tradingbotdb.Migrate(db); err != nil {
		_ = db.Close()
		_ = testcontainers.TerminateContainer(ctr)
		return nil, nil, fmt.Errorf("migrating test database: %w", err)
	}
	return ctr, db, nil
}

// ResetTables empties every trading_bot table. Call at the start of each test.
// Every journal and settings table references candidate_trades or
// trading_accounts, so CASCADE clears them all.
func ResetTables(t *testing.T, db *sql.DB) {
	t.Helper()
	if _, err := db.Exec(`TRUNCATE candidate_trades, account_balances, trading_accounts CASCADE`); err != nil {
		t.Fatalf("resetting tables: %v", err)
	}
}

// CountRows returns the number of rows in table. table must be a trusted identifier.
func CountRows(t *testing.T, db *sql.DB, table string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil {
		t.Fatalf("counting rows in %s: %v", table, err)
	}
	return n
}
