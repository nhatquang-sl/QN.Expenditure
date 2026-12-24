package accountbootstrap_test

import (
	"bytes"
	"context"
	"database/sql"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	accountbootstrap "trading_bot/internal/application/account/bootstrap"
	riskevaluate "trading_bot/internal/application/risk/evaluate"
	"trading_bot/pkg/credentials"
	"trading_bot/tests/testutil"

	app "qn.expenditure/shared/app"
)

func testCipher(t *testing.T) *credentials.Cipher {
	t.Helper()
	c, err := credentials.NewCipher(bytes.Repeat([]byte{3}, 32), 1)
	require.NoError(t, err)
	return c
}

func newHandler(t *testing.T) (app.Handler[accountbootstrap.Command, accountbootstrap.Result], *sql.DB) {
	t.Helper()
	db := testutil.Postgres(t)
	return accountbootstrap.NewHandler(db, testCipher(t), slog.New(slog.NewTextHandler(io.Discard, nil))), db
}

func command() accountbootstrap.Command {
	limits := riskevaluate.DefaultLimits()
	limits.OrderSizeUsdt = 250
	return accountbootstrap.Command{
		UserId:       "operator",
		StartingCash: 5_000,
		Limits:       limits,
		Symbols:      []string{"BTCUSDT", "ETHUSDT"},
		Timeframes:   []string{"15min", "1hour"},
	}
}

func TestHandle_NoAccount_CreatesAccountLimitsAndSubscriptions(t *testing.T) {
	h, db := newHandler(t)

	result, err := h.Handle(context.Background(), command())

	require.NoError(t, err)
	assert.True(t, result.Created)
	var cash, orderSize float64
	var enabled bool
	require.NoError(t, db.QueryRow(`
		SELECT ta.starting_cash_usdt, ta.trading_enabled, rl.order_size_usdt
		FROM trading_accounts ta JOIN risk_limits rl ON rl.user_id = ta.user_id
		WHERE ta.user_id = 'operator'`).Scan(&cash, &enabled, &orderSize))
	assert.Equal(t, 5_000.0, cash)
	assert.True(t, enabled)
	assert.Equal(t, 250.0, orderSize)
	assert.Equal(t, 4, testutil.CountRows(t, db, "symbol_subscriptions"), "2 symbols × 2 timeframes")
}

// The bootstrap only seeds: once the account exists, trading_api owns it.
func TestHandle_ExistingAccount_IsLeftUntouched(t *testing.T) {
	h, db := newHandler(t)
	testutil.SeedAccount(t, db, testutil.AccountSeed{UserId: "operator", StartingCash: 777, TradingDisabled: true})
	testutil.SeedSubscription(t, db, "operator", "SOLUSDT", "4hour", time.Now().UTC())

	result, err := h.Handle(context.Background(), command())

	require.NoError(t, err)
	assert.False(t, result.Created)
	var cash float64
	var enabled bool
	require.NoError(t, db.QueryRow(`SELECT starting_cash_usdt, trading_enabled FROM trading_accounts WHERE user_id = 'operator'`).
		Scan(&cash, &enabled))
	assert.Equal(t, 777.0, cash)
	assert.False(t, enabled)
	assert.Equal(t, 1, testutil.CountRows(t, db, "symbol_subscriptions"))
}

func TestHandle_InvalidLimits_ReturnsErrorAndCreatesNothing(t *testing.T) {
	h, db := newHandler(t)
	cmd := command()
	cmd.Limits.OrderSizeUsdt = 1 // below MinOrderSizeUsdt

	_, err := h.Handle(context.Background(), cmd)

	assert.Error(t, err)
	assert.Equal(t, 0, testutil.CountRows(t, db, "trading_accounts"))
}

// The operator's KuCoin keys from config become their encrypted credentials, so
// balance journalling carries on after the move to per-user sync.
func TestHandle_WithExchangeKeys_StoresThemEncrypted(t *testing.T) {
	h, db := newHandler(t)
	cmd := command()
	keys := credentials.Keys{APIKey: "key", APISecret: "secret", Passphrase: "pass"}
	cmd.Credentials = &keys

	_, err := h.Handle(context.Background(), cmd)

	require.NoError(t, err)
	var sealed credentials.SealedKeys
	require.NoError(t, db.QueryRow(`
		SELECT api_key_enc, api_secret_enc, passphrase_enc, key_version FROM exchange_credentials WHERE user_id = 'operator'`).
		Scan(&sealed.APIKey, &sealed.APISecret, &sealed.Passphrase, &sealed.KeyVersion))
	opened, err := testCipher(t).OpenKeys(sealed)
	require.NoError(t, err)
	assert.Equal(t, keys, opened)
}

// Without TRADING_CREDENTIALS_KEY the keys cannot be stored safely, but the
// operator still gets an account to paper trade with.
func TestHandle_WithExchangeKeysButNoCipher_CreatesTheAccountWithoutCredentials(t *testing.T) {
	db := testutil.Postgres(t)
	h := accountbootstrap.NewHandler(db, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	cmd := command()
	cmd.Credentials = &credentials.Keys{APIKey: "key", APISecret: "secret", Passphrase: "pass"}

	result, err := h.Handle(context.Background(), cmd)

	require.NoError(t, err)
	assert.True(t, result.Created)
	assert.Equal(t, 0, testutil.CountRows(t, db, "exchange_credentials"))
}

func TestHandle_WithoutExchangeKeys_StoresNoCredentials(t *testing.T) {
	h, db := newHandler(t)

	_, err := h.Handle(context.Background(), command())

	require.NoError(t, err)
	assert.Equal(t, 0, testutil.CountRows(t, db, "exchange_credentials"))
}
