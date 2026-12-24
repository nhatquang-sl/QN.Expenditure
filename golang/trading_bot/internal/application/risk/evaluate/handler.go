package riskevaluate

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"trading_bot/internal/database/generated"

	app "qn.expenditure/shared/app"
)

// Command carries the Id of a persisted CandidateTrade and the user to
// risk-evaluate it for. Each user gets their own decision on a shared candidate.
type Command struct {
	TradeId string
	UserId  string
}

// ErrAccountNotFound means the user has no trading account (or no risk limits).
var ErrAccountNotFound = errors.New("trading account not found")

// Result reports the risk decision that was made.
type Result struct {
	DecisionId string
	Decision   string
}

type handler struct {
	db             *sql.DB
	queries        *generated.Queries
	gate           *HardRiskGate
	approvalExpiry time.Duration
	logger         *slog.Logger
}

// account is the user's paper starting cash and risk limits, read per evaluation
// so a change applies from the next evaluation.
type account struct {
	userId       string
	startingCash float64
	limits       RiskLimits
}

// NewHandler wires dependencies and returns a Handler that runs: portfolio
// snapshot → risk context assembly → hard gate → risk decision persistence,
// against the user's own account (paper starting cash and risk limits).
//
// An approval not yet ordered reserves cash and a slot only while order/create
// can still order it, that is while its candidate is younger than approvalExpiry.
//
// Evaluation is idempotent: a candidate that already has a decision gets that
// decision back. Evaluations are serialised by a transaction-scoped advisory
// lock, so concurrent evaluations cannot all pass the same free slot.
func NewHandler(db *sql.DB, gate *HardRiskGate, approvalExpiry time.Duration, logger *slog.Logger) app.Handler[Command, Result] {
	return &handler{db: db, queries: generated.New(db), gate: gate, approvalExpiry: approvalExpiry, logger: logger}
}

// evaluation is what one committed evaluation wrote, for logging after commit.
type evaluation struct {
	candidate     generated.CandidateTrade
	riskContextId string
	decisionId    string
	decision      RiskDecision
}

func (h *handler) Handle(ctx context.Context, cmd Command) (Result, error) {
	// 1. Already decided? Return the stored decision (cheap path, no lock).
	if existing, found, err := h.existingDecision(ctx, h.queries, cmd.TradeId, cmd.UserId); err != nil || found {
		return existing, err
	}

	h.logger.InfoContext(ctx, "risk_evaluation_started",
		slog.String("candidate_id", cmd.TradeId),
		slog.String("user_id", cmd.UserId),
	)
	ct, err := h.queries.GetCandidateTrade(ctx, cmd.TradeId)
	if err != nil {
		return Result{}, fmt.Errorf("risk/evaluate: fetching candidate trade %s: %w", cmd.TradeId, err)
	}

	// 2. Read, decide and journal in one serialised transaction.
	ev, existing, err := h.evaluateInTx(ctx, ct, cmd.UserId)
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == "23505" { // unique_violation: decided elsewhere
		existing, found, lookupErr := h.existingDecision(ctx, h.queries, ct.Id, cmd.UserId)
		if lookupErr != nil {
			return Result{}, lookupErr
		}
		if found {
			return existing, nil
		}
	}
	if err != nil {
		return Result{}, err
	}
	if ev == nil {
		return existing, nil // decided by an evaluation that held the lock before us
	}

	h.logEvaluation(ctx, *ev)
	return Result{DecisionId: ev.decisionId, Decision: ev.decision.Decision}, nil
}

// evaluateInTx takes the evaluation lock, re-checks for a decision made while
// waiting for it, then reads the portfolio, runs the gate and writes snapshot,
// context and decision. It returns either the new evaluation or the existing
// decision.
func (h *handler) evaluateInTx(ctx context.Context, ct generated.CandidateTrade, userId string) (*evaluation, Result, error) {
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, Result{}, fmt.Errorf("risk/evaluate: beginning transaction: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	q := h.queries.WithTx(tx)

	if err := q.LockRiskEvaluation(ctx, userId); err != nil {
		return nil, Result{}, fmt.Errorf("risk/evaluate: taking evaluation lock: %w", err)
	}
	if existing, found, err := h.existingDecision(ctx, q, ct.Id, userId); err != nil || found {
		return nil, existing, err
	}

	acct, err := readAccount(ctx, q, userId)
	if err != nil {
		return nil, Result{}, fmt.Errorf("risk/evaluate: %w", err)
	}

	candidate := CandidateInfo{
		Id:                ct.Id,
		Symbol:            ct.Symbol,
		Side:              ct.Side,
		EntryPrice:        ct.EntryPrice,
		EstimatedExposure: acct.limits.OrderSizeUsdt,
	}

	snap, err := h.readPortfolio(ctx, q, acct)
	if err != nil {
		return nil, Result{}, fmt.Errorf("risk/evaluate: %w", err)
	}
	snap.CandidateId = ct.Id

	riskCtx, riskContextId, err := h.buildRiskContext(ctx, q, acct, candidate, snap)
	if err != nil {
		return nil, Result{}, fmt.Errorf("risk/evaluate: building risk context: %w", err)
	}

	decision := h.gate.Evaluate(riskCtx) // pure: no I/O

	decisionId := uuid.NewString()
	if err := q.InsertRiskDecision(ctx, generated.InsertRiskDecisionParams{
		Id:            decisionId,
		UserId:        userId,
		CandidateId:   ct.Id,
		RiskContextId: riskContextId,
		Decision:      decision.Decision,
		PositionSize:  decision.PositionSize,
		Reasons:       decision.Reasons,
		CreatedAt:     time.Now().UTC(),
	}); err != nil {
		return nil, Result{}, fmt.Errorf("risk/evaluate: saving risk decision: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, Result{}, fmt.Errorf("risk/evaluate: committing: %w", err)
	}
	return &evaluation{candidate: ct, riskContextId: riskContextId, decisionId: decisionId, decision: decision}, Result{}, nil
}

// readAccount loads the user's paper starting cash and risk limits.
func readAccount(ctx context.Context, q *generated.Queries, userId string) (account, error) {
	row, err := q.GetTradingAccount(ctx, userId)
	if errors.Is(err, sql.ErrNoRows) {
		return account{}, fmt.Errorf("user %q: %w", userId, ErrAccountNotFound)
	}
	if err != nil {
		return account{}, fmt.Errorf("reading trading account: %w", err)
	}
	return account{
		userId:       userId,
		startingCash: row.StartingCashUsdt,
		limits: RiskLimits{
			MaxDailyLossUsdt:         row.MaxDailyLossUsdt,
			MaxPortfolioExposureUsdt: row.MaxPortfolioExposureUsdt,
			MaxSymbolExposureUsdt:    row.MaxSymbolExposureUsdt,
			MaxOpenPositions:         int(row.MaxOpenPositions),
			MaxConsecutiveLosses:     int(row.MaxConsecutiveLosses),
			MinOrderSizeUsdt:         row.MinOrderSizeUsdt,
			OrderSizeUsdt:            row.OrderSizeUsdt,
		},
	}, nil
}

// existingDecision returns the user's stored decision for candidateId, if any.
func (h *handler) existingDecision(ctx context.Context, q *generated.Queries, candidateId, userId string) (Result, bool, error) {
	d, err := q.GetRiskDecisionByCandidate(ctx, generated.GetRiskDecisionByCandidateParams{CandidateId: candidateId, UserId: userId})
	if errors.Is(err, sql.ErrNoRows) {
		return Result{}, false, nil
	}
	if err != nil {
		return Result{}, false, fmt.Errorf("risk/evaluate: checking for an existing decision: %w", err)
	}
	return Result{DecisionId: d.Id, Decision: d.Decision}, true, nil
}

func (h *handler) logEvaluation(ctx context.Context, ev evaluation) {
	h.logger.InfoContext(ctx, "risk_context_created",
		slog.String("candidate_id", ev.candidate.Id),
		slog.String("symbol", ev.candidate.Symbol),
		slog.String("risk_context_id", ev.riskContextId),
	)
	h.logger.InfoContext(ctx, "risk_decision_created",
		slog.String("candidate_id", ev.candidate.Id),
		slog.String("decision", ev.decision.Decision),
		slog.Any("reasons", ev.decision.Reasons),
	)
	if ev.decision.Decision != DecisionApprove {
		h.logger.InfoContext(ctx, "risk_decision_rejected",
			slog.String("candidate_id", ev.candidate.Id),
			slog.String("symbol", ev.candidate.Symbol),
			slog.Any("reasons", ev.decision.Reasons),
		)
	}
}

// readPortfolio reads open lots, pending BUYs and SELLs and the cash ledger,
// and derives the paper portfolio snapshot from them.
func (h *handler) readPortfolio(ctx context.Context, q *generated.Queries, acct account) (snapshotInput, error) {
	freshSince := time.Now().UTC().Add(-h.approvalExpiry)
	lots, err := q.GetOpenPositions(ctx, acct.userId)
	if err != nil {
		return snapshotInput{}, fmt.Errorf("fetching open lots: %w", err)
	}
	pendingBuys, err := q.GetPendingBuyExposure(ctx, generated.GetPendingBuyExposureParams{UserId: acct.userId, FreshSince: freshSince})
	if err != nil {
		return snapshotInput{}, fmt.Errorf("fetching pending BUYs: %w", err)
	}
	ledger, err := q.GetPaperCashLedger(ctx, generated.GetPaperCashLedgerParams{UserId: acct.userId, FreshSince: freshSince})
	if err != nil {
		return snapshotInput{}, fmt.Errorf("fetching paper cash ledger: %w", err)
	}
	snap := computeSnapshotInput(acct.startingCash, ledger, lots, pendingBuys)

	pendingSells, err := q.GetPendingSellSymbols(ctx, generated.GetPendingSellSymbolsParams{UserId: acct.userId, FreshSince: freshSince})
	if err != nil {
		return snapshotInput{}, fmt.Errorf("fetching pending SELLs: %w", err)
	}
	snap.PendingSellSymbols = make(map[string]bool, len(pendingSells))
	for _, symbol := range pendingSells {
		snap.PendingSellSymbols[symbol] = true
	}
	return snap, nil
}

// buildRiskContext assembles a RiskContext, persists the portfolio snapshot and
// risk context records, and returns the assembled context and its DB Id.
func (h *handler) buildRiskContext(ctx context.Context, q *generated.Queries, acct account, candidate CandidateInfo, snap snapshotInput) (RiskContext, string, error) {
	snapshotId, err := persistPortfolioSnapshot(ctx, q, acct.userId, snap)
	if err != nil {
		return RiskContext{}, "", fmt.Errorf("risk: persisting portfolio snapshot: %w", err)
	}

	history, err := buildTradingHistory(ctx, q, acct.userId)
	if err != nil {
		return RiskContext{}, "", fmt.Errorf("risk: reading trade history: %w", err)
	}

	riskCtx := RiskContext{
		Candidate: candidate,
		Portfolio: PortfolioInfo{
			TotalExposure:  snap.TotalExposure,
			AvailableCash:  snap.AvailableCash,
			OpenPositions:  snap.OpenPositions,
			SymbolExposure: snap.SymbolExposure,

			SymbolOpenQuantity: snap.SymbolOpenQuantity,
			PendingSellSymbols: snap.PendingSellSymbols,
		},
		TradingHistory: history,
		Limits:         acct.limits, // recorded so the decision stays explainable after limits change
	}

	rawJSON, err := json.Marshal(riskCtx)
	if err != nil {
		return RiskContext{}, "", fmt.Errorf("risk: marshaling risk context: %w", err)
	}

	riskContextId := uuid.NewString()
	if err := q.InsertRiskContext(ctx, generated.InsertRiskContextParams{
		Id:                  riskContextId,
		UserId:              acct.userId,
		CandidateId:         candidate.Id,
		PortfolioSnapshotId: snapshotId,
		GeneratedAt:         time.Now().UTC(),
		RawJson:             string(rawJSON),
	}); err != nil {
		return RiskContext{}, "", fmt.Errorf("risk: saving risk context: %w", err)
	}

	return riskCtx, riskContextId, nil
}

func persistPortfolioSnapshot(ctx context.Context, q *generated.Queries, userId string, snap snapshotInput) (string, error) {
	id := uuid.NewString()
	err := q.InsertPortfolioSnapshot(ctx, generated.InsertPortfolioSnapshotParams{
		Id:            id,
		UserId:        userId,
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

func buildTradingHistory(ctx context.Context, q *generated.Queries, userId string) (TradingHistoryInfo, error) {
	today := time.Now().UTC().Truncate(24 * time.Hour)
	dailyPnL, err := q.GetDailyPnL(ctx, generated.GetDailyPnLParams{UserId: userId, ClosedAt: today})
	if err != nil {
		return TradingHistoryInfo{}, err
	}

	recent, err := q.GetRecentTradeOutcomes(ctx, generated.GetRecentTradeOutcomesParams{UserId: userId, Limit: 20})
	if err != nil {
		return TradingHistoryInfo{}, err
	}

	return TradingHistoryInfo{
		DailyPnL:          dailyPnL,
		ConsecutiveLosses: countConsecutiveLosses(recent),
		RecentWinRate:     calcWinRate(recent),
	}, nil
}
