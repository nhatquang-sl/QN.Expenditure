package httpx

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	. "qn.expenditure/shared/apperror"
)

const internalServerError = "Internal Server Error"

// Message is the body of every error response, matching the .NET WebAPI:
// {"message": "..."} and nothing else.
type Message struct {
	Message string `json:"message"`
}

// JSON writes body as JSON with the given status. A 204 carries no body, so
// body is ignored for it.
func JSON(w http.ResponseWriter, status int, body any) {
	if status == http.StatusNoContent {
		w.WriteHeader(status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// Ok writes body as JSON with 200.
func Ok(w http.ResponseWriter, body any) { JSON(w, http.StatusOK, body) }

// Error writes an expected failure as {"message": msg}. msg is a plain
// sentence for the caller; it never carries an internal error.
func Error(w http.ResponseWriter, status int, msg string) {
	JSON(w, status, Message{Message: msg})
}

func BadRequest(w http.ResponseWriter, msg string)   { Error(w, http.StatusBadRequest, msg) }
func Unauthorized(w http.ResponseWriter, msg string) { Error(w, http.StatusUnauthorized, msg) }
func Forbidden(w http.ResponseWriter, msg string)    { Error(w, http.StatusForbidden, msg) }
func NotFound(w http.ResponseWriter, msg string)     { Error(w, http.StatusNotFound, msg) }
func ServiceUnavailable(w http.ResponseWriter, msg string) {
	Error(w, http.StatusServiceUnavailable, msg)
}

// InternalServerError writes a bare 500: the caller never sees the cause.
func InternalServerError(w http.ResponseWriter) {
	Error(w, http.StatusInternalServerError, internalServerError)
}

// Unexpected logs err for the operator and writes a bare 500 for the caller.
func Unexpected(ctx context.Context, w http.ResponseWriter, logger *slog.Logger, err error) {
	logger.ErrorContext(ctx, "unhandled error", slog.Any("error", err))
	InternalServerError(w)
}

// Result writes result with status, or maps err to its response: an AppError
// to its code and message, a ValidationError to 422 with its fields, and
// anything else to a bare 500 with the cause logged under the request context.
func Result(w http.ResponseWriter, r *http.Request, logger *slog.Logger, status int, result any, err error) {
	switch e := err.(type) {
	case nil:
		JSON(w, status, result)
	case *AppError:
		Error(w, e.Code, e.Message)
	case *ValidationError:
		JSON(w, http.StatusUnprocessableEntity, e.Fields)
	default:
		Unexpected(r.Context(), w, logger, err)
	}
}
