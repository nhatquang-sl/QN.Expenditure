package risksweep

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	riskevaluate "trading_bot/internal/application/risk/evaluate"
	"trading_bot/internal/database/generated"

	app "qn.expenditure/shared/app"
)

// Command is empty: the sweep covers every fresh candidate that a subscribed
// user has no decision for.
type Command struct{}

// Result reports how many (candidate, user) evaluations succeeded and failed.
type Result struct {
	Evaluated int
	Failed    int
}

// Queries is the subset of generated.Queries this handler uses.
type Queries interface {
	GetCandidatesWithoutDecision(ctx context.Context, createdAt time.Time) ([]generated.GetCandidatesWithoutDecisionRow, error)
}

type handler struct {
	queries  Queries
	evaluate app.Handler[riskevaluate.Command, riskevaluate.Result]
	maxAge   time.Duration
	now      func() time.Time
	logger   *slog.Logger
}

// NewHandler returns a Handler that risk-evaluates each fresh candidate for every
// subscribed user who has no decision on it yet: a new candidate, or one whose
// evaluation failed on an earlier tick. This is the only path to evaluation.
// Only users subscribed before the signal, with trading enabled and risk limits
// set, are considered. Candidates older than maxAge are left alone: their signal
// is stale.
func NewHandler(
	queries Queries,
	evaluate app.Handler[riskevaluate.Command, riskevaluate.Result],
	maxAge time.Duration,
	logger *slog.Logger,
) app.Handler[Command, Result] {
	return &handler{queries: queries, evaluate: evaluate, maxAge: maxAge, now: time.Now, logger: logger}
}

func (h *handler) Handle(ctx context.Context, _ Command) (Result, error) {
	since := h.now().UTC().Add(-h.maxAge)
	pending, err := h.queries.GetCandidatesWithoutDecision(ctx, since)
	if err != nil {
		return Result{}, fmt.Errorf("risk/sweep: querying candidates without a decision: %w", err)
	}

	var result Result
	for _, p := range pending {
		if _, err := h.evaluate.Handle(ctx, riskevaluate.Command{TradeId: p.CandidateId, UserId: p.UserId}); err != nil {
			h.logger.ErrorContext(ctx, "risk/sweep: evaluating candidate",
				slog.String("candidate_id", p.CandidateId),
				slog.String("user_id", p.UserId),
				slog.Any("error", err),
			)
			result.Failed++
			continue
		}
		result.Evaluated++
	}
	return result, nil
}
