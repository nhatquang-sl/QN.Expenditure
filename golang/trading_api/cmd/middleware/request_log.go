package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

type requestLogKey struct{}

// requestLog collects what later middleware learns about a request (the
// authenticated user) for the access log line.
type requestLog struct {
	userId string
}

// RequestLog writes one line per request with the request Id and client IP
// set by nginx, trusted because nginx is the only route in. It logs the path
// only: never headers, cookies or the query string.
func RequestLog(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rl := &requestLog{}
		ctx := context.WithValue(r.Context(), requestLogKey{}, rl)
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}

		next.ServeHTTP(sw, r.WithContext(ctx))

		logger.InfoContext(ctx, "http_request",
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Int("status", sw.status),
			slog.Int64("duration_ms", time.Since(start).Milliseconds()),
			slog.String("request_id", r.Header.Get("X-Request-Id")),
			slog.String("client_ip", r.Header.Get("X-Real-IP")),
			slog.String("user_id", rl.userId),
		)
	})
}

func recordUserId(ctx context.Context, userId string) {
	if rl, ok := ctx.Value(requestLogKey{}).(*requestLog); ok {
		rl.userId = userId
	}
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
