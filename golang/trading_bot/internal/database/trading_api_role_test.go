package database_test

import (
	"database/sql"
	"errors"
	"fmt"
	"testing"

	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"trading_bot/tests/testutil"
)

// tradingApiWritable lists the tables trading_api may write. It grows as
// trading_api slices add writes (settings, close requests); everything else is
// the bot's journal and stays read-only to trading_api.
var tradingApiWritable = map[string]bool{}

// asTradingApi runs query as the trading_api role, the role trading_api's
// login user is a member of, and rolls back.
func asTradingApi(t *testing.T, db *sql.DB, query string) error {
	t.Helper()
	tx, err := db.Begin()
	require.NoError(t, err)
	defer tx.Rollback() //nolint:errcheck // always rolled back
	_, err = tx.Exec(`SET LOCAL ROLE trading_api`)
	require.NoError(t, err)
	_, err = tx.Exec(query)
	return err
}

func tables(t *testing.T, db *sql.DB) map[string]string {
	t.Helper()
	rows, err := db.Query(`
		SELECT c.table_name, c.column_name
		FROM information_schema.columns c
		JOIN information_schema.tables t USING (table_schema, table_name)
		WHERE c.table_schema = 'public' AND t.table_type = 'BASE TABLE'
		  AND c.ordinal_position = 1 AND c.table_name <> 'schema_migrations'`)
	require.NoError(t, err)
	defer rows.Close()
	firstColumn := map[string]string{}
	for rows.Next() {
		var table, column string
		require.NoError(t, rows.Scan(&table, &column))
		firstColumn[table] = column
	}
	require.NoError(t, rows.Err())
	require.NotEmpty(t, firstColumn)
	return firstColumn
}

func assertPermissionDenied(t *testing.T, err error, msg string) {
	t.Helper()
	var pqErr *pq.Error
	if assert.True(t, errors.As(err, &pqErr), "%s: want permission denied, got %v", msg, err) {
		assert.Equal(t, pq.ErrorCode("42501"), pqErr.Code, "%s: %v", msg, err)
	}
}

func TestTradingApiRole_ReadsEveryTradingTable(t *testing.T) {
	db := testutil.Postgres(t)

	for table := range tables(t, db) {
		assert.NoError(t, asTradingApi(t, db, `SELECT * FROM `+table+` LIMIT 1`), table)
	}
}

func TestTradingApiRole_CannotWriteTheJournal(t *testing.T) {
	db := testutil.Postgres(t)

	for table, column := range tables(t, db) {
		if tradingApiWritable[table] {
			continue
		}
		for _, write := range []string{
			`INSERT INTO ` + table + ` DEFAULT VALUES`,
			fmt.Sprintf(`UPDATE %s SET %s = %s WHERE false`, table, column, column),
			`DELETE FROM ` + table + ` WHERE false`,
			`TRUNCATE ` + table,
		} {
			assertPermissionDenied(t, asTradingApi(t, db, write), write)
		}
	}
}

// A table added by a later migration is readable without a new grant.
func TestTradingApiRole_ReadsTablesCreatedLater(t *testing.T) {
	db := testutil.Postgres(t)
	_, err := db.Exec(`CREATE TABLE created_later (id INT)`)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = db.Exec(`DROP TABLE created_later`) })

	assert.NoError(t, asTradingApi(t, db, `SELECT * FROM created_later`))
}
