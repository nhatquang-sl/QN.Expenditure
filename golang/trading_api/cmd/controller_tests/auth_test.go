package controllertests

import (
	"net/http"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"trading_bot/tests/testutil"
)

const accountPath = "/settings/account"

func TestAuth_NoCookie_Returns401(t *testing.T) {
	h, _ := newServer(t)

	rec := send(t, h, request{path: accountPath})

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.JSONEq(t, `{"message":"Unauthorized"}`, rec.Body.String())
}

func TestAccount_ValidTokenWithoutAccount_Returns404(t *testing.T) {
	h, _ := newServer(t)

	rec := send(t, h, request{path: accountPath, cookie: cookie(tokenFor(t, operatorId))})

	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.JSONEq(t, `{"message":"account not set up"}`, rec.Body.String())
}

func TestAuth_RejectedTokens_Return401(t *testing.T) {
	now := time.Now()
	with := func(key string, value any) jwt.MapClaims {
		c := claims(operatorId)
		c[key] = value
		return c
	}
	without := func(key string) jwt.MapClaims {
		c := claims(operatorId)
		delete(c, key)
		return c
	}
	noneToken := func(t *testing.T) string {
		token, err := jwt.NewWithClaims(jwt.SigningMethodNone, claims(operatorId)).SignedString(jwt.UnsafeAllowNoneSignatureType)
		require.NoError(t, err)
		return token
	}

	cases := map[string]func(t *testing.T) string{
		"expired beyond the 5 minute skew": func(t *testing.T) string { return sign(t, with("exp", now.Add(-6*time.Minute).Unix())) },
		"not valid yet beyond the skew":    func(t *testing.T) string { return sign(t, with("nbf", now.Add(6*time.Minute).Unix())) },
		"no expiry":                        func(t *testing.T) string { return sign(t, without("exp")) },
		"wrong secret": func(t *testing.T) string {
			return signWith(t, jwt.SigningMethodHS256, "another-secret-that-is-also-32-bytes-long", claims(operatorId))
		},
		"alg none": noneToken,
		"HS384": func(t *testing.T) string {
			return signWith(t, jwt.SigningMethodHS384, testJwt.AccessTokenSecretKey, claims(operatorId))
		},
		"HS512": func(t *testing.T) string {
			return signWith(t, jwt.SigningMethodHS512, testJwt.AccessTokenSecretKey, claims(operatorId))
		},
		"wrong issuer":   func(t *testing.T) string { return sign(t, with("iss", "someone-else")) },
		"wrong audience": func(t *testing.T) string { return sign(t, with("aud", "someone-else")) },
		"empty id":       func(t *testing.T) string { return sign(t, with("id", "")) },
		"no id":          func(t *testing.T) string { return sign(t, without("id")) },
		"not a token":    func(*testing.T) string { return "not-a-token" },
	}
	for name, token := range cases {
		t.Run(name, func(t *testing.T) {
			h, _ := newServer(t, at(now))

			rec := send(t, h, request{path: accountPath, cookie: cookie(token(t))})

			assert.Equal(t, http.StatusUnauthorized, rec.Code)
			assert.JSONEq(t, `{"message":"Unauthorized"}`, rec.Body.String())
		})
	}
}

func TestAuth_ExpiredWithinTheSkew_IsAccepted(t *testing.T) {
	now := time.Now()
	h, db := newServer(t, at(now))
	testutil.SeedAccount(t, db, testutil.AccountSeed{UserId: operatorId})
	c := claims(operatorId)
	c["exp"] = now.Add(-4 * time.Minute).Unix()

	rec := send(t, h, request{path: accountPath, cookie: cookie(sign(t, c))})

	assert.Equal(t, http.StatusOK, rec.Code, "matches .NET's 5 minute clock skew")
}

func TestAuth_UnconfirmedEmail_Returns403(t *testing.T) {
	h, db := newServer(t)
	testutil.SeedAccount(t, db, testutil.AccountSeed{UserId: operatorId})
	c := claims(operatorId)
	c["type"] = "NEED_ACTIVATE"
	c["emailConfirmed"] = "False"

	rec := send(t, h, request{path: accountPath, cookie: cookie(sign(t, c))})

	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.JSONEq(t, `{"message":"email not confirmed"}`, rec.Body.String())
}

// The token is read from the accessToken cookie only, as the WebAPI reads it.
func TestAuth_BearerHeaderWithoutCookie_Returns401(t *testing.T) {
	h, db := newServer(t)
	testutil.SeedAccount(t, db, testutil.AccountSeed{UserId: operatorId})

	rec := send(t, h, request{path: accountPath, headers: bearer(tokenFor(t, operatorId))})

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}
