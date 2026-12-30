package controllertests

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"trading_bot/tests/testutil"
)

func TestAccount_ValidToken_ReturnsTheCallersAccount(t *testing.T) {
	h, db := newServer(t)
	testutil.SeedAccount(t, db, testutil.AccountSeed{UserId: operatorId, StartingCash: 25_000, TradingDisabled: true})
	testutil.SeedAccount(t, db, testutil.AccountSeed{UserId: "someone-else", StartingCash: 1})

	rec := send(t, h, request{path: accountPath, cookie: cookie(tokenFor(t, operatorId))})

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"startingCashUsdt":25000,"tradingEnabled":false}`, rec.Body.String())
}
