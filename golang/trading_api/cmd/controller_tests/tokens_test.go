package controllertests

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
)

const operatorId = "2dc31b11-6266-45b7-a3fa-385afe4ecfa3"

// claims mirrors what the .NET JwtProvider writes into an access token.
func claims(userId string) jwt.MapClaims {
	now := time.Now()
	return jwt.MapClaims{
		"id":             userId,
		"emailCus":       "trader@example.com",
		"firstName":      "Test",
		"lastName":       "Trader",
		"emailConfirmed": "True",
		"type":           "LOGIN",
		"iss":            testJwt.Issuer,
		"aud":            testJwt.Audience,
		"nbf":            now.Add(-time.Minute).Unix(),
		"exp":            now.Add(time.Hour).Unix(),
	}
}

// sign mints an HS256 token with the test secret.
func sign(t *testing.T, c jwt.MapClaims) string {
	t.Helper()
	return signWith(t, jwt.SigningMethodHS256, testJwt.AccessTokenSecretKey, c)
}

func signWith(t *testing.T, method jwt.SigningMethod, secret string, c jwt.MapClaims) string {
	t.Helper()
	token, err := jwt.NewWithClaims(method, c).SignedString([]byte(secret))
	require.NoError(t, err)
	return token
}

func tokenFor(t *testing.T, userId string) string { return sign(t, claims(userId)) }
