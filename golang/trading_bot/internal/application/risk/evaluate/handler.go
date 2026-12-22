package riskevaluate

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"trading_bot/internal/database/generated"

	app "qn.expenditure/shared/app"
)

// Command carries the ID of a persisted CandidateTrade to risk-evaluate.
type Command struct {
	TradeId string
}

// Result reports the risk decision that was made.
type Result struct {
	DecisionId string
	Decision   string
}

type handler struct {
	db      *sql.DB
	queries *generated.Queries
	gate    *HardRiskGate
	limits  RiskLimits
	logger  *slog.Logger
}

// NewHandler wires dependencies and returns a Handler that runs: portfolio
// snapshot → risk context assembly → hard gate → risk decision persistence.
func NewHandler(
	db *sql.DB,
	gate *HardRiskGate,
	limits RiskLimits,
	logger *slog.Logger,
) app.Handler[Command, Result] {
	return &handler{
		db:      db,
		queries: generated.New(db),
		gate:    gate,
		limits:  limits,
		logger:  logger,
	}
}

func (h *handler) Handle(ctx context.Context, cmd Command) (Result, error) {
	// 1. Fetch the candidate trade from DB.
	h.logger.InfoContext(ctx, "risk_evaluation_started", slog.String("candidate_id", cmd.TradeId))
	ct, err := h.queries.GetCandidateTrade(ctx, cmd.TradeId)
	if err != nil {
		return Result{}, fmt.Errorf("risk/evaluate: fetching candidate trade %s: %w", cmd.TradeId, err)
	}

	candidate := CandidateInfo{
		Id:                ct.Id,
		Symbol:            ct.Symbol,
		Side:              ct.Side,
		EntryPrice:        ct.EntryPrice,
		EstimatedExposure: h.limits.MinOrderSizeUsdt,
	}

	// 2. Read portfolio state directly from DB and compute snapshot.
	balances, err := h.queries.GetAccountBalances(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("risk/evaluate: fetching account balances: %w", err)
	}
	positions, err := h.queries.GetOpenPositions(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("risk/evaluate: fetching open positions: %w", err)
	}
	snap := computeSnapshotInput(balances, positions)
	snap.CandidateId = ct.Id

	// 3. Assemble and persist RiskContext + portfolio snapshot.
	riskCtx, riskContextId, err := h.buildRiskContext(ctx, candidate, snap, positions)
	if err != nil {
		return Result{}, fmt.Errorf("risk/evaluate: building risk context: %w", err)
	}
	h.logger.InfoContext(ctx, "risk_context_created",
		slog.String("candidate_id", ct.Id),
		slog.String("symbol", ct.Symbol),
		slog.String("risk_context_id", riskContextId),
	)

	// 4. Evaluate hard risk gate (pure function — no I/O).
	decision := h.gate.Evaluate(riskCtx)

	// 5. Persist risk decision (always — both APPROVE and REJECT paths).
	decisionId := newUUID()
	if err := h.queries.InsertRiskDecision(ctx, generated.InsertRiskDecisionParams{
		Id:            decisionId,
		CandidateId:   ct.Id,
		RiskContextId: riskContextId,
		Decision:      decision.Decision,
		PositionSize:  decision.PositionSize,
		Reasons:       decision.Reasons,
		CreatedAt:     time.Now().UTC(),
	}); err != nil {
		return Result{}, fmt.Errorf("risk/evaluate: saving risk decision: %w", err)
	}
	h.logger.InfoContext(ctx, "risk_decision_created",
		slog.String("candidate_id", ct.Id),
		slog.String("decision", decision.Decision),
		slog.Any("reasons", decision.Reasons),
	)

	if decision.Decision != DecisionApprove {
		h.logger.InfoContext(ctx, "risk_decision_rejected",
			slog.String("candidate_id", ct.Id),
			slog.String("symbol", ct.Symbol),
			slog.Any("reasons", decision.Reasons),
		)
	}

	return Result{DecisionId: decisionId, Decision: decision.Decision}, nil
}

// buildRiskContext assembles a RiskContext, persists the portfolio snapshot and
// risk context records, and returns the assembled context and its DB ID.
// positions is passed in to avoid a redundant GetOpenPositions DB call.
func (h *handler) buildRiskContext(ctx context.Context, candidate CandidateInfo, snap snapshotInput, positions []generated.Position) (RiskContext, string, error) {
	snapshotId, err := h.persistPortfolioSnapshot(ctx, snap)
	if err != nil {
		return RiskContext{}, "", fmt.Errorf("risk: persisting portfolio snapshot: %w", err)
	}

	symbolExposure := buildSymbolExposure(positions)

	history, err := h.buildTradingHistory(ctx)
	if err != nil {
		return RiskContext{}, "", fmt.Errorf("risk: reading trade history: %w", err)
	}

	riskCtx := RiskContext{
		Candidate: candidate,
		Portfolio: PortfolioInfo{
			TotalExposure:  snap.TotalExposure,
			AvailableCash:  snap.AvailableCash,
			OpenPositions:  snap.OpenPositions,
			SymbolExposure: symbolExposure,
		},
		TradingHistory: history,
		Limits:         h.limits,
	}

	rawJSON, err := json.Marshal(riskCtx)
	if err != nil {
		return RiskContext{}, "", fmt.Errorf("risk: marshaling risk context: %w", err)
	}

	riskContextId := newUUID()
	if err := h.queries.InsertRiskContext(ctx, generated.InsertRiskContextParams{
		Id:                  riskContextId,
		CandidateId:         candidate.Id,
		PortfolioSnapshotId: snapshotId,
		GeneratedAt:         time.Now().UTC(),
		RawJson:             string(rawJSON),
	}); err != nil {
		return RiskContext{}, "", fmt.Errorf("risk: saving risk context: %w", err)
	}

	return riskCtx, riskContextId, nil
}

func (h *handler) persistPortfolioSnapshot(ctx context.Context, snap snapshotInput) (string, error) {
	id := newUUID()
	err := h.queries.InsertPortfolioSnapshot(ctx, generated.InsertPortfolioSnapshotParams{
		Id:            id,
		CandidateId:   snap.CandidateId,
		Equity:        snap.Equity,
		AvailableCash: snap.AvailableCash,
		TotalExposure: snap.TotalExposure,
		UnrealizedPnl: snap.UnrealizedPnl,
		OpenPositions: int32(snap.OpenPositions),
		CapturedAt:    time.Now().UTC(),
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

// buildSymbolExposure derives a per-symbol USDT exposure map from open positions.
// Pure function — no I/O.
func buildSymbolExposure(positions []generated.Position) map[string]float64 {
	m := make(map[string]float64, len(positions))
	for _, p := range positions {
		m[p.Symbol] = p.CurrentPrice * p.Quantity
	}
	return m
}

func (h *handler) buildTradingHistory(ctx context.Context) (TradingHistoryInfo, error) {
	today := time.Now().UTC().Truncate(24 * time.Hour)
	dailyPnL, err := h.queries.GetDailyPnL(ctx, today)
	if err != nil {
		return TradingHistoryInfo{}, err
	}

	recent, err := h.queries.GetRecentTradeOutcomes(ctx, 20)
	if err != nil {
		return TradingHistoryInfo{}, err
	}

	return TradingHistoryInfo{
		DailyPnL:          dailyPnL,
		ConsecutiveLosses: countConsecutiveLosses(recent),
		RecentWinRate:     calcWinRate(recent),
	}, nil
}
