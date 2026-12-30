package controllertests

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"trading_bot/tests/testutil"
)

// nginx is the only route in, so the headers it sets are trusted.
var proxyHeaders = map[string]string{"X-Request-Id": "req-7f3a", "X-Real-IP": "203.0.113.7"}

func TestLogging_EachRequest_LogsRequestIdAndClientIpButNoToken(t *testing.T) {
	logs := newLogBuffer()
	h, db := newServer(t, loggingTo(logs))
	testutil.SeedAccount(t, db, testutil.AccountSeed{UserId: operatorId})
	token := tokenFor(t, operatorId)

	rec := send(t, h, request{path: accountPath, cookie: cookie(token), headers: proxyHeaders})

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, logs.String(), `"request_id":"req-7f3a"`)
	assert.Contains(t, logs.String(), `"client_ip":"203.0.113.7"`)
	assert.Contains(t, logs.String(), `"status":200`)
	assert.Contains(t, logs.String(), `"user_id":"`+operatorId+`"`)
	assert.NotContains(t, logs.String(), token)
	assert.NotContains(t, logs.String(), "accessToken")
}

func TestLogging_RejectedToken_IsNotLogged(t *testing.T) {
	logs := newLogBuffer()
	h, _ := newServer(t, loggingTo(logs))
	c := claims(operatorId)
	c["iss"] = "someone-else"
	token := sign(t, c)

	rec := send(t, h, request{path: accountPath, cookie: cookie(token), headers: proxyHeaders})

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Contains(t, logs.String(), `"status":401`)
	assert.NotContains(t, logs.String(), token)
	assert.NotContains(t, logs.String(), "accessToken")
}
