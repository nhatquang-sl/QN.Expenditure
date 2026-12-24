package closerequestprocess

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	orderclose "trading_bot/internal/application/order/close"
	"trading_bot/internal/database/generated"

	app "qn.expenditure/shared/app"
)

// Command is empty: the handler processes every pending close request.
type Command struct{}

// Result reports how many requests reached a final status this run.
type Result struct {
	Done   int
	Failed int
}

// Messages recorded on a FAILED request, shown to the user as they are.
const (
	reasonNotFound = "position not found"
	reasonNotOpen  = "position is not open" // never filled, already closed, or not a BUY
)

// Queries is the subset of generated.Queries this handler uses.
type Queries interface {
	GetPendingCloseRequests(ctx context.Context) ([]generated.GetPendingCloseRequestsRow, error)
	FailCloseRequest(ctx context.Context, arg generated.FailCloseRequestParams) error
}

type handler struct {
	queries Queries
	close   app.Handler[orderclose.Command, orderclose.Result]
	logger  *slog.Logger
}

// NewHandler returns a Handler that closes the lot behind each pending close
// request through order/close, as the requesting user. order/close marks the
// request DONE with its net PnL in the same transaction as the close. A request
// ends FAILED when the order is not the user's or its lot is not open (including
// a lot a SELL fill closed earlier in the tick); any other error leaves it
// PENDING, so the next tick retries it.
func NewHandler(
	queries Queries,
	close app.Handler[orderclose.Command, orderclose.Result],
	logger *slog.Logger,
) app.Handler[Command, Result] {
	return &handler{queries: queries, close: close, logger: logger}
}

func (h *handler) Handle(ctx context.Context, _ Command) (Result, error) {
	requests, err := h.queries.GetPendingCloseRequests(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("closerequest/process: querying pending requests: %w", err)
	}

	var result Result
	for _, r := range requests {
		_, err := h.close.Handle(ctx, orderclose.Command{PaperOrderId: r.PaperOrderId, UserId: r.UserId, CloseRequestId: r.Id})
		var reason string
		switch {
		case err == nil:
			result.Done++
			continue
		case errors.Is(err, orderclose.ErrCloseRequestNotPending):
			continue // settled elsewhere since we read it
		case errors.Is(err, orderclose.ErrOrderNotFound):
			reason = reasonNotFound
		case errors.Is(err, orderclose.ErrOrderNotClosable):
			reason = reasonNotOpen
		default:
			h.logger.ErrorContext(ctx, "closerequest/process: closing order, will retry",
				slog.String("close_request_id", r.Id),
				slog.String("paper_order_id", r.PaperOrderId),
				slog.Any("error", err),
			)
			continue
		}
		if err := h.fail(ctx, r.Id, reason, time.Now().UTC()); err != nil {
			return result, fmt.Errorf("closerequest/process: recording failure of %s: %w", r.Id, err)
		}
		result.Failed++
	}
	return result, nil
}

func (h *handler) fail(ctx context.Context, id, reason string, now time.Time) error {
	return h.queries.FailCloseRequest(ctx, generated.FailCloseRequestParams{
		Id: id, Error: sql.NullString{String: reason, Valid: true}, ProcessedAt: sql.NullTime{Time: now, Valid: true},
	})
}
