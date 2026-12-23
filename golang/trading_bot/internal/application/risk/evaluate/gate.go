package riskevaluate

// HardRiskGate evaluates a RiskContext against hard risk limits.
// It is a pure function: no DB calls, no network calls.
type HardRiskGate struct{}

// NewHardRiskGate returns a HardRiskGate.
func NewHardRiskGate() *HardRiskGate {
	return &HardRiskGate{}
}

// Evaluate returns the RiskDecision for ctx. Rules are evaluated independently;
// all violated rules are reported.
//
// BUY opens a long and must pass all six entry rules. SELL closes every open
// long on the symbol (spot only, no shorts): it is rejected only when there is
// nothing to sell or a SELL is already pending. Exits reduce risk, so the entry
// limits never block them.
func (g *HardRiskGate) Evaluate(ctx RiskContext) RiskDecision {
	if ctx.Candidate.Side == "SELL" {
		return evaluateSell(ctx)
	}
	return evaluateBuy(ctx)
}

func evaluateSell(ctx RiskContext) RiskDecision {
	var reasons []string
	openQuantity := ctx.Portfolio.SymbolOpenQuantity[ctx.Candidate.Symbol]
	if openQuantity <= 0 {
		reasons = append(reasons, ReasonNoPositionToSell)
	}
	if ctx.Portfolio.PendingSellSymbols[ctx.Candidate.Symbol] {
		reasons = append(reasons, ReasonSellAlreadyPending)
	}
	if len(reasons) > 0 {
		return RiskDecision{Decision: DecisionReject, Reasons: reasons}
	}
	return RiskDecision{
		Decision:     DecisionApprove,
		PositionSize: openQuantity * ctx.Candidate.EntryPrice,
		Reasons:      []string{},
	}
}

func evaluateBuy(ctx RiskContext) RiskDecision {
	var reasons []string

	if ctx.TradingHistory.DailyPnL <= -ctx.Limits.MaxDailyLossUsdt {
		reasons = append(reasons, ReasonDailyLossLimitExceeded)
	}
	if ctx.Portfolio.TotalExposure+ctx.Candidate.EstimatedExposure > ctx.Limits.MaxPortfolioExposureUsdt {
		reasons = append(reasons, ReasonPortfolioExposureExceeded)
	}
	symbolExposure := ctx.Portfolio.SymbolExposure[ctx.Candidate.Symbol]
	if symbolExposure+ctx.Candidate.EstimatedExposure > ctx.Limits.MaxSymbolExposureUsdt {
		reasons = append(reasons, ReasonSymbolExposureExceeded)
	}
	if ctx.Portfolio.OpenPositions >= ctx.Limits.MaxOpenPositions {
		reasons = append(reasons, ReasonMaxOpenPositionsReached)
	}
	if ctx.TradingHistory.ConsecutiveLosses >= ctx.Limits.MaxConsecutiveLosses {
		reasons = append(reasons, ReasonConsecutiveLossesExceeded)
	}
	if ctx.Portfolio.AvailableCash < ctx.Limits.OrderSizeUsdt {
		reasons = append(reasons, ReasonInsufficientBalance)
	}

	if len(reasons) > 0 {
		return RiskDecision{Decision: DecisionReject, Reasons: reasons}
	}
	return RiskDecision{
		Decision:     DecisionApprove,
		PositionSize: ctx.Candidate.EstimatedExposure,
		Reasons:      []string{},
	}
}
