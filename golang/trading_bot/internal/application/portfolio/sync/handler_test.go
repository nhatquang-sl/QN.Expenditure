package syncportfolio_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	syncportfolio "trading_bot/internal/application/portfolio/sync"
	"trading_bot/internal/services/kucoin"
	"trading_bot/pkg/credentials"
	"trading_bot/tests/testutil"
)

const userB = "user-b"

func newCipher(t *testing.T, version int) *credentials.Cipher {
	t.Helper()
	c, err := credentials.NewCipher(bytes.Repeat([]byte{9}, 32), version)
	require.NoError(t, err)
	return c
}

// exchange is a fake KuCoin keyed by API key: each user's credentials reach
// their own account.
type exchange map[string]account

type account struct {
	balances []kucoin.Balance
	err      error
}

func (e exchange) source(keys credentials.Keys) syncportfolio.ExchangeAccount {
	return e[keys.APIKey]
}

func (a account) GetBalances(context.Context) ([]kucoin.Balance, error) { return a.balances, a.err }
func (a account) GetOpenOrders(context.Context) ([]kucoin.OpenOrder, error) {
	return nil, nil
}

func run(t *testing.T, db *sql.DB, cipher *credentials.Cipher, ex exchange) syncportfolio.Result {
	t.Helper()
	h := syncportfolio.NewHandler(db, cipher, ex.source, slog.New(slog.NewTextHandler(io.Discard, nil)))
	result, err := h.Handle(context.Background(), syncportfolio.Command{})
	require.NoError(t, err)
	return result
}

func balancesOf(t *testing.T, db *sql.DB, userId string) map[string]float64 {
	t.Helper()
	rows, err := db.Query(`SELECT asset, total FROM account_balances WHERE user_id = $1`, userId)
	require.NoError(t, err)
	defer rows.Close()
	got := map[string]float64{}
	for rows.Next() {
		var asset string
		var total float64
		require.NoError(t, rows.Scan(&asset, &total))
		got[asset] = total
	}
	return got
}

func credentialsOf(t *testing.T, db *sql.DB, userId string) (lastUsed sql.NullTime, lastError sql.NullString) {
	t.Helper()
	require.NoError(t, db.QueryRow(`SELECT last_used_at, last_error FROM exchange_credentials WHERE user_id = $1`, userId).
		Scan(&lastUsed, &lastError))
	return lastUsed, lastError
}

func TestHandle_EachUserWithCredentials_JournalsTheirOwnBalances(t *testing.T) {
	db := testutil.Postgres(t)
	cipher := newCipher(t, 1)
	testutil.SeedCredentials(t, db, cipher, testutil.DefaultUserId, "key-a")
	testutil.SeedCredentials(t, db, cipher, userB, "key-b")
	testutil.SeedBalance(t, db, testutil.DefaultUserId, "BTC", 9) // sold since the last sync
	ex := exchange{
		"key-a": {balances: []kucoin.Balance{{Asset: "USDT", Total: 100, Available: 100}}},
		"key-b": {balances: []kucoin.Balance{{Asset: "USDT", Total: 7, Available: 7}, {Asset: "ETH", Total: 2, Available: 2}}},
	}

	result := run(t, db, cipher, ex)

	assert.Equal(t, syncportfolio.Result{UsersSynced: 2, BalancesSynced: 3}, result)
	assert.Equal(t, map[string]float64{"USDT": 100}, balancesOf(t, db, testutil.DefaultUserId), "replaced, not merged")
	assert.Equal(t, map[string]float64{"USDT": 7, "ETH": 2}, balancesOf(t, db, userB))
	lastUsed, lastError := credentialsOf(t, db, testutil.DefaultUserId)
	assert.True(t, lastUsed.Valid)
	assert.False(t, lastError.Valid)
}

// One user's broken credentials never stop another user's sync.
func TestHandle_OneUserFails_OthersStillSyncAndTheErrorIsRecorded(t *testing.T) {
	db := testutil.Postgres(t)
	cipher := newCipher(t, 1)
	testutil.SeedCredentials(t, db, cipher, testutil.DefaultUserId, "key-a")
	testutil.SeedCredentials(t, db, cipher, userB, "key-b")
	testutil.SeedBalance(t, db, userB, "USDT", 50)
	ex := exchange{
		"key-a": {balances: []kucoin.Balance{{Asset: "USDT", Total: 100, Available: 100}}},
		"key-b": {err: errors.New("kucoin: GET https://api.kucoin.com/api/v1/accounts: 401 invalid KC-API-KEY")},
	}

	result := run(t, db, cipher, ex)

	assert.Equal(t, syncportfolio.Result{UsersSynced: 1, UsersFailed: 1, BalancesSynced: 1}, result)
	assert.Equal(t, map[string]float64{"USDT": 100}, balancesOf(t, db, testutil.DefaultUserId))
	assert.Equal(t, map[string]float64{"USDT": 50}, balancesOf(t, db, userB), "a failed sync keeps the last known balances")
	_, lastError := credentialsOf(t, db, userB)
	assert.Equal(t, "KuCoin rejected the request or could not be reached; check your API key", lastError.String,
		"users see last_error, so it never carries raw exchange errors")
}

func TestHandle_CredentialsSealedWithAnotherKeyVersion_FailForThatUser(t *testing.T) {
	db := testutil.Postgres(t)
	testutil.SeedCredentials(t, db, newCipher(t, 1), testutil.DefaultUserId, "key-a")

	result := run(t, db, newCipher(t, 2), exchange{})

	assert.Equal(t, syncportfolio.Result{UsersFailed: 1}, result)
	_, lastError := credentialsOf(t, db, testutil.DefaultUserId)
	assert.Equal(t, "stored API keys could not be read; enter them again", lastError.String)
}
