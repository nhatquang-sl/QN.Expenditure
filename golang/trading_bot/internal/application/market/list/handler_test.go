package marketlist_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	marketlist "trading_bot/internal/application/market/list"
	"trading_bot/internal/database/generated"
	"trading_bot/tests/testutil"
)

// Each market is listed once however many users subscribe, and only markets an
// active user subscribes to are scanned.
func TestHandle_ListsEachSubscribedMarketOnceForActiveUsers(t *testing.T) {
	db := testutil.Postgres(t)
	now := time.Now().UTC()
	testutil.SeedSubscription(t, db, testutil.DefaultUserId, "BTCUSDT", "15min", now)
	testutil.SeedSubscription(t, db, testutil.DefaultUserId, "ETHUSDT", "1hour", now)
	testutil.SeedAccount(t, db, testutil.AccountSeed{UserId: "user-b"})
	testutil.SeedSubscription(t, db, "user-b", "BTCUSDT", "15min", now)
	testutil.SeedAccount(t, db, testutil.AccountSeed{UserId: "user-paused", TradingDisabled: true})
	testutil.SeedSubscription(t, db, "user-paused", "SOLUSDT", "4hour", now)

	h := marketlist.NewHandler(generated.New(db), slog.New(slog.NewTextHandler(io.Discard, nil)))
	result, err := h.Handle(context.Background(), marketlist.Command{})

	require.NoError(t, err)
	assert.Equal(t, []marketlist.Market{
		{Symbol: "BTCUSDT", Timeframe: "15min"},
		{Symbol: "ETHUSDT", Timeframe: "1hour"},
	}, result.Markets)
}
