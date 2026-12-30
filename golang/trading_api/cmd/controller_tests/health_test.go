package controllertests

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHealth_WithoutToken_ReportsOk(t *testing.T) {
	h, _ := newServer(t)

	rec := send(t, h, request{path: "/health"})

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"status":"ok"}`, rec.Body.String())
}

func TestHealth_DatabaseUnreachable_Returns503(t *testing.T) {
	h, _ := newServer(t, withDatabase(closedDatabase(t)))

	rec := send(t, h, request{path: "/health"})

	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	assert.JSONEq(t, `{"message":"database unavailable"}`, rec.Body.String())
}
