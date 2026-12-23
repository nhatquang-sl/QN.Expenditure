package risksweep

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	riskevaluate "trading_bot/internal/application/risk/evaluate"

	app "qn.expenditure/shared/app"
)

// Command is empty: the sweep covers every fresh candidate without a decision.
type Command struct{}

// Result reports how many candidates were evaluated.
type Result struct {
	Evaluated int
}

// Queries is the subset of generated.Queries this handler uses.
type Queries interface {
	GetCandidatesWithoutDecision(ctx context.Context, createdAt time.Time) ([]string, error)
}

type handler struct {
	queries  Queries
	evaluate app.Handler[riskevaluate.Command, riskevaluate.Result]
	maxAge   time.Duration
	now      func() time.Time
	logger   *slog.Logger
}

// NewHandler returns a Handler that retries risk evaluation for candidates
// that have no decision, because their inline evaluation failed or never ran.
// Candidates older than maxAge are left alone: their signal is stale.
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
	ids, err := h.queries.GetCandidatesWithoutDecision(ctx, since)
	if err != nil {
		return Result{}, fmt.Errorf("risk/sweep: querying candidates without a decision: %w", err)
	}

	evaluated := 0
	for _, id := range ids {
		if _, err := h.evaluate.Handle(ctx, riskevaluate.Command{TradeId: id}); err != nil {
			h.logger.ErrorContext(ctx, "risk/sweep: evaluating candidate",
				slog.String("candidate_id", id),
				slog.Any("error", err),
			)
			continue
		}
		evaluated++
	}
	return Result{Evaluated: evaluated}, nil
}
