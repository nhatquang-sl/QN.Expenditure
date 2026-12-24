package ordercreate

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"trading_bot/internal/database/generated"

	app "qn.expenditure/shared/app"
)

// Command is empty: this handler operates on all approved decisions without orders.
type Command struct{}

// Result is empty: creation is a side effect.
type Result struct{}

type handler struct {
	db             *sql.DB
	queries        *generated.Queries
	approvalExpiry time.Duration
	logger         *slog.Logger
}

// NewHandler returns a Handler that creates OPEN paper orders for every approved
// risk decision that does not yet have a corresponding paper order.
//
// BUY quantity = PositionSize / EntryPrice. SELL quantity = every open lot the
// user holds on the symbol, since a SELL closes all their open longs.
//
// Only users with trading enabled get orders, and an approval whose candidate is
// older than approvalExpiry has expired: its signal is stale.
func NewHandler(db *sql.DB, approvalExpiry time.Duration, logger *slog.Logger) app.Handler[Command, Result] {
	return &handler{db: db, queries: generated.New(db), approvalExpiry: approvalExpiry, logger: logger}
}

func (h *handler) Handle(ctx context.Context, _ Command) (Result, error) {
	now := time.Now().UTC()
	rows, err := h.queries.GetApprovedDecisionsWithoutOrder(ctx, now.Add(-h.approvalExpiry))
	if err != nil {
		return Result{}, fmt.Errorf("order/create: querying approved decisions: %w", err)
	}

	for _, row := range rows {
		quantity, err := h.orderQuantity(ctx, row)
		if err != nil {
			return Result{}, fmt.Errorf("order/create: sizing order for candidate %s: %w", row.CandidateId, err)
		}
		if quantity <= 0 {
			// The lots were closed manually between evaluation and now.
			h.logger.WarnContext(ctx, "order/create: SELL approved but no open lots remain; skipping",
				slog.String("candidate_id", row.CandidateId),
				slog.String("symbol", row.Symbol),
			)
			continue
		}
		orderId := uuid.NewString()
		if err := h.queries.InsertPaperOrder(ctx, generated.InsertPaperOrderParams{
			Id:             orderId,
			UserId:         row.UserId,
			CandidateId:    row.CandidateId,
			RiskDecisionId: row.Id,
			Symbol:         row.Symbol,
			Side:           row.Side,
			Quantity:       quantity,
			FillPrice:      row.EntryPrice,
			Status:         "OPEN",
			CreatedAt:      now,
			UpdatedAt:      now,
		}); err != nil {
			return Result{}, fmt.Errorf("order/create: inserting paper order for candidate %s: %w", row.CandidateId, err)
		}
		h.logger.InfoContext(ctx, "paper_order_created",
			slog.String("candidate_id", row.CandidateId),
			slog.String("order_id", orderId),
			slog.String("symbol", row.Symbol),
			slog.String("side", row.Side),
			slog.Float64("fill_price", row.EntryPrice),
			slog.Float64("quantity", quantity),
		)
	}

	return Result{}, nil
}

func (h *handler) orderQuantity(ctx context.Context, row generated.GetApprovedDecisionsWithoutOrderRow) (float64, error) {
	if row.Side != "SELL" {
		return row.PositionSize / row.EntryPrice, nil
	}
	lots, err := h.queries.GetOpenLotsBySymbol(ctx, generated.GetOpenLotsBySymbolParams{UserId: row.UserId, Symbol: row.Symbol})
	if err != nil {
		return 0, fmt.Errorf("fetching open lots for %s: %w", row.Symbol, err)
	}
	var quantity float64
	for _, lot := range lots {
		quantity += lot.Quantity
	}
	return quantity, nil
}
