package riskevaluate

// RiskLimits holds all configurable risk thresholds.
type RiskLimits struct {
	MaxDailyLossUsdt         float64
	MaxPortfolioExposureUsdt float64
	MaxSymbolExposureUsdt    float64
	MaxOpenPositions         int
	MaxConsecutiveLosses     int
	MinOrderSizeUsdt         float64
}

// DefaultLimits returns the default risk thresholds.
func DefaultLimits() RiskLimits {
	return RiskLimits{
		MaxDailyLossUsdt:         300,
		MaxPortfolioExposureUsdt: 5000,
		MaxSymbolExposureUsdt:    2000,
		MaxOpenPositions:         5,
		MaxConsecutiveLosses:     3,
		MinOrderSizeUsdt:         10,
	}
}

// CandidateInfo holds the fields from a CandidateTrade required for risk evaluation.
type CandidateInfo struct {
	Id                string
	Symbol            string
	Side              string
	EntryPrice        float64
	EstimatedExposure float64 // proposed position size in USDT
}

// PortfolioInfo holds the portfolio state at evaluation time.
type PortfolioInfo struct {
	TotalExposure  float64
	AvailableCash  float64
	OpenPositions  int
	SymbolExposure map[string]float64 // current USDT exposure per symbol
}

// TradingHistoryInfo holds recent trade performance statistics.
type TradingHistoryInfo struct {
	DailyPnL          float64
	ConsecutiveLosses int
	RecentWinRate     float64
}

// RiskContext is the complete, serializable input to HardRiskGate.Evaluate().
// It aggregates all facts needed to make a risk decision without any DB or
// network access at evaluation time.
type RiskContext struct {
	Candidate      CandidateInfo
	Portfolio      PortfolioInfo
	TradingHistory TradingHistoryInfo
	Limits         RiskLimits
}

// RiskDecision is the output of HardRiskGate.Evaluate().
type RiskDecision struct {
	Decision     string   // DecisionApprove, DecisionReject, or DecisionReduce
	Reasons      []string // populated when Decision == DecisionReject
	PositionSize float64  // proposed size in USDT (pass-through from Candidate.EstimatedExposure)
}
