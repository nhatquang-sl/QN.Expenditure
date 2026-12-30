package controllertests

import (
	"bytes"
	"database/sql"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"trading_api/cmd/server"
	"trading_api/internal/config"

	"trading_bot/tests/testutil"
)

// The token settings every test server validates against. The .NET fixture
// generator signs its tokens with the same three values.
var testJwt = config.JwtConfig{
	Issuer:               "qex-test-issuer",
	Audience:             "qex-test-audience",
	AccessTokenSecretKey: "qex-test-access-token-secret-at-least-32-bytes",
}

type serverOptions struct {
	db   *sql.DB
	now  func() time.Time
	logs io.Writer
}

type option func(*serverOptions)

func at(now time.Time) option {
	return func(o *serverOptions) { o.now = func() time.Time { return now } }
}
func loggingTo(w io.Writer) option     { return func(o *serverOptions) { o.logs = w } }
func withDatabase(db *sql.DB) option   { return func(o *serverOptions) { o.db = db } }
func discardLogs() io.Writer           { return io.Discard }
func newLogBuffer() *bytes.Buffer      { return &bytes.Buffer{} }
func cookie(token string) *http.Cookie { return &http.Cookie{Name: "accessToken", Value: token} }
func bearer(token string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + token}
}

// newServer builds the same handler cmd/main.go serves, over a fresh, migrated
// trading database (shared container, truncated per call).
func newServer(t *testing.T, opts ...option) (http.Handler, *sql.DB) {
	t.Helper()
	o := serverOptions{now: time.Now, logs: discardLogs()}
	for _, opt := range opts {
		opt(&o)
	}
	db := testutil.Postgres(t)
	if o.db == nil {
		o.db = db
	}
	h := server.New(server.Deps{
		DB:     o.db,
		Jwt:    testJwt,
		Now:    o.now,
		Logger: slog.New(slog.NewJSONHandler(o.logs, nil)),
	})
	return h, db
}

type request struct {
	method  string
	path    string
	cookie  *http.Cookie
	headers map[string]string
}

func send(t *testing.T, h http.Handler, r request) *httptest.ResponseRecorder {
	t.Helper()
	if r.method == "" {
		r.method = http.MethodGet
	}
	req := httptest.NewRequest(r.method, r.path, nil)
	if r.cookie != nil {
		req.AddCookie(r.cookie)
	}
	for k, v := range r.headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}
