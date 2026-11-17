package riskevaluate

// HardRiskGate evaluates a RiskContext against hard risk limits.
// It is a pure function: no DB calls, no network calls.
type HardRiskGate struct{}

// NewHardRiskGate returns a HardRiskGate.
func NewHardRiskGate() *HardRiskGate {
	return &HardRiskGate{}
}

// Evaluate checks all six hard risk rules and returns a RiskDecision.
// Rules are evaluated independently; all violated rules are reported.
func (g *HardRiskGate) Evaluate(ctx RiskContext) RiskDecision {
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
	if ctx.Portfolio.AvailableCash < ctx.Limits.MinOrderSizeUsdt {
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
