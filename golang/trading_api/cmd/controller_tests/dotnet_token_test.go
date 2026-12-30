package controllertests

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"trading_bot/tests/testutil"
)

// The .NET test JwtProviderFixtureTests (Auth.Infrastructure.IntegrationTests)
// writes these tokens with the real JwtProvider and testJwt's settings.
// Regenerate them with: dotnet test --filter JwtProviderFixtureTests
const dotnetFixtureUserId = "dotnet-fixture-user"

// dotnetToken reads a fixture and returns it with a clock inside its validity
// window, so the fixture never expires.
func dotnetToken(t *testing.T, name string) (string, time.Time) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(t, err, "fixture missing: run the .NET JwtProviderFixtureTests")
	token := strings.TrimSpace(string(raw))
	var c jwt.RegisteredClaims
	_, _, err = jwt.NewParser().ParseUnverified(token, &c)
	require.NoError(t, err)
	require.NotNil(t, c.ExpiresAt)
	return token, c.ExpiresAt.Add(-time.Hour)
}

func TestAuth_DotnetConfirmedToken_IsAcceptedAsItsUser(t *testing.T) {
	token, now := dotnetToken(t, "dotnet_confirmed.jwt")
	h, db := newServer(t, at(now))
	testutil.SeedAccount(t, db, testutil.AccountSeed{UserId: dotnetFixtureUserId, StartingCash: 1234})

	rec := send(t, h, request{path: accountPath, cookie: cookie(token)})

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"startingCashUsdt":1234,"tradingEnabled":true}`, rec.Body.String())
}

func TestAuth_DotnetUnconfirmedToken_Returns403(t *testing.T) {
	token, now := dotnetToken(t, "dotnet_unconfirmed.jwt")
	h, _ := newServer(t, at(now))

	rec := send(t, h, request{path: accountPath, cookie: cookie(token)})

	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.JSONEq(t, `{"message":"email not confirmed"}`, rec.Body.String())
}
