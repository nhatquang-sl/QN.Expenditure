package middleware

import (
	"context"
	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"trading_api/internal/config"

	"qn.expenditure/shared/httpx"
)

const (
	tokenCookie = "accessToken"
	// needActivate is the .NET TokenType for a user whose email is unconfirmed.
	needActivate = "NEED_ACTIVATE"
	// clockSkew matches .NET's default TokenValidationParameters.ClockSkew.
	clockSkew = 5 * time.Minute
)

type userIdKey struct{}

// UserId returns the caller's user Id, set by RequireUser.
func UserId(ctx context.Context) string {
	id, _ := ctx.Value(userIdKey{}).(string)
	return id
}

type tokenClaims struct {
	Id   string `json:"id"`
	Type string `json:"type"`
	jwt.RegisteredClaims
}

// RequireUser validates the access token the .NET WebAPI issued, read from the
// accessToken cookie only, and puts the caller's user Id in the request context.
func RequireUser(cfg config.JwtConfig, now func() time.Time) func(http.Handler) http.Handler {
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(cfg.Issuer),
		jwt.WithAudience(cfg.Audience),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(clockSkew),
		jwt.WithTimeFunc(now),
	)
	key := []byte(cfg.AccessTokenSecretKey)
	keyFunc := func(*jwt.Token) (any, error) { return key, nil }

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := r.Cookie(tokenCookie)
			if err != nil {
				httpx.Unauthorized(w, "Unauthorized")
				return
			}
			var claims tokenClaims
			if _, err := parser.ParseWithClaims(c.Value, &claims, keyFunc); err != nil || claims.Id == "" {
				httpx.Unauthorized(w, "Unauthorized")
				return
			}
			if claims.Type == needActivate {
				httpx.Forbidden(w, "email not confirmed")
				return
			}
			recordUserId(r.Context(), claims.Id)
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userIdKey{}, claims.Id)))
		})
	}
}
