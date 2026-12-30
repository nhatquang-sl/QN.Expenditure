package httpx_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"qn.expenditure/shared/apperror"
	"qn.expenditure/shared/httpx"
)

func TestResponses_WriteStatusAndJSONBody(t *testing.T) {
	cases := []struct {
		name   string
		write  func(http.ResponseWriter)
		status int
		body   string
	}{
		{"Ok", func(w http.ResponseWriter) { httpx.Ok(w, map[string]int{"n": 1}) }, 200, `{"n":1}`},
		{"BadRequest", func(w http.ResponseWriter) { httpx.BadRequest(w, "symbol is required") }, 400, `{"message":"symbol is required"}`},
		{"Unauthorized", func(w http.ResponseWriter) { httpx.Unauthorized(w, "Unauthorized") }, 401, `{"message":"Unauthorized"}`},
		{"Forbidden", func(w http.ResponseWriter) { httpx.Forbidden(w, "email not confirmed") }, 403, `{"message":"email not confirmed"}`},
		{"NotFound", func(w http.ResponseWriter) { httpx.NotFound(w, "account not set up") }, 404, `{"message":"account not set up"}`},
		{"ServiceUnavailable", func(w http.ResponseWriter) { httpx.ServiceUnavailable(w, "database unavailable") }, 503, `{"message":"database unavailable"}`},
		{"InternalServerError", httpx.InternalServerError, 500, `{"message":"Internal Server Error"}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()

			c.write(rec)

			if rec.Code != c.status {
				t.Errorf("status = %d, want %d", rec.Code, c.status)
			}
			if got := rec.Header().Get("Content-Type"); got != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", got)
			}
			if got := strings.TrimSpace(rec.Body.String()); got != c.body {
				t.Errorf("body = %s, want %s", got, c.body)
			}
		})
	}
}

func TestResult_NoContent_WritesNoBodyAndNoContentType(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/logout", nil)

	httpx.Result(rec, req, slog.New(slog.NewTextHandler(io.Discard, nil)), http.StatusNoContent, nil, nil)

	if rec.Code != http.StatusNoContent {
		t.Errorf("status = %d, want 204", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("body = %q, want empty", rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "" {
		t.Errorf("Content-Type = %q, want none", got)
	}
}

func TestUnexpected_LogsTheCauseButHidesItFromTheCaller(t *testing.T) {
	var logs bytes.Buffer
	rec := httptest.NewRecorder()

	httpx.Unexpected(context.Background(), rec, slog.New(slog.NewTextHandler(&logs, nil)), errors.New("pq: relation \"x\" does not exist"))

	if rec.Code != 500 || strings.Contains(rec.Body.String(), "pq:") {
		t.Errorf("response leaked the cause: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(logs.String(), "unhandled error") || !strings.Contains(logs.String(), "pq:") {
		t.Errorf("cause not logged: %s", logs.String())
	}
}

func TestResult_MapsEachErrorType(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		status int
		body   string
		logged bool
	}{
		{"no error", nil, 201, `{"id":"u1"}`, false},
		{"AppError", apperror.NewNotFound("user not found"), 404, `{"message":"user not found"}`, false},
		{"ValidationError", &apperror.ValidationError{Fields: []apperror.FieldError{{Name: "email", Errors: []string{"email is required"}}}},
			422, `[{"name":"email","errors":["email is required"]}]`, false},
		{"unknown error", errors.New("pq: connection refused"), 500, `{"message":"Internal Server Error"}`, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var logs bytes.Buffer
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/", nil)

			httpx.Result(rec, req, slog.New(slog.NewTextHandler(&logs, nil)), 201, map[string]string{"id": "u1"}, c.err)

			if rec.Code != c.status {
				t.Errorf("status = %d, want %d", rec.Code, c.status)
			}
			if got := strings.TrimSpace(rec.Body.String()); got != c.body {
				t.Errorf("body = %s, want %s", got, c.body)
			}
			if logged := strings.Contains(logs.String(), "unhandled error"); logged != c.logged {
				t.Errorf("logged = %v, want %v: %s", logged, c.logged, logs.String())
			}
		})
	}
}
