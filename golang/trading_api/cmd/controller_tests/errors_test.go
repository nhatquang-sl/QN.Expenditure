package controllertests

import (
	"database/sql"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func closedDatabase(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("postgres", "postgres://nobody@127.0.0.1:1/none?sslmode=disable")
	require.NoError(t, err)
	require.NoError(t, db.Close())
	return db
}

func TestErrors_DatabaseFailure_Returns500WithoutInternals(t *testing.T) {
	logs := newLogBuffer()
	h, _ := newServer(t, withDatabase(closedDatabase(t)), loggingTo(logs))

	rec := send(t, h, request{path: accountPath, cookie: cookie(tokenFor(t, operatorId))})

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.JSONEq(t, `{"message":"Internal Server Error"}`, rec.Body.String())
	assert.Contains(t, logs.String(), "database is closed", "the cause is logged for the operator")
}
