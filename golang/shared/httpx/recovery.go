package httpx

import (
	"log/slog"
	"net/http"

	. "qn.expenditure/shared/apperror"
)

func Recover(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				logger.ErrorContext(r.Context(), "panic recovered", slog.Any("error", rec))
				switch e := rec.(type) {
				case *AppError:
					Error(w, e.Code, e.Message)
				default:
					InternalServerError(w)
				}
			}
		}()
		next.ServeHTTP(w, r)
	})
}
