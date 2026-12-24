package riskevaluate

import (
	"fmt"
	"time"

	"trading_bot/internal/database/generated"
)

// RiskLimits holds all configurable risk thresholds.
type RiskLimits struct {
	MaxDailyLossUsdt         float64
	MaxPortfolioExposureUsdt float64
	MaxSymbolExposureUsdt    float64
	MaxOpenPositions         int
	MaxConsecutiveLosses     int
	MinOrderSizeUsdt         float64
	// OrderSizeUsdt is the fixed notional of every BUY order.
	OrderSizeUsdt float64
}

// Validate reports limits that cannot produce a sensible decision.
func (l RiskLimits) Validate() error {
	if l.OrderSizeUsdt < l.MinOrderSizeUsdt {
		return fmt.Errorf("RiskLimits.OrderSizeUsdt (%v) must be at least MinOrderSizeUsdt (%v)",
			l.OrderSizeUsdt, l.MinOrderSizeUsdt)
	}
	return nil
}

// InsertParams maps the limits onto a risk_limits row for userId. Every writer
// of risk_limits goes through it, so a new limit is added in one place.
func (l RiskLimits) InsertParams(userId string, updatedAt time.Time) generated.InsertRiskLimitsParams {
	return generated.InsertRiskLimitsParams{
		UserId:                   userId,
		MaxDailyLossUsdt:         l.MaxDailyLossUsdt,
		MaxPortfolioExposureUsdt: l.MaxPortfolioExposureUsdt,
		MaxSymbolExposureUsdt:    l.MaxSymbolExposureUsdt,
		MaxOpenPositions:         int32(l.MaxOpenPositions),
		MaxConsecutiveLosses:     int32(l.MaxConsecutiveLosses),
		MinOrderSizeUsdt:         l.MinOrderSizeUsdt,
		OrderSizeUsdt:            l.OrderSizeUsdt,
		UpdatedAt:                updatedAt,
	}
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
		OrderSizeUsdt:            500,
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

// PortfolioInfo holds the paper portfolio state at evaluation time. Pending
// BUYs (OPEN BUY orders, and APPROVED BUY decisions with no order yet) count as
// positions and exposure: they reserve a slot and cash before they fill.
type PortfolioInfo struct {
	TotalExposure  float64            // Σ open lots at market + Σ pending BUY notional
	AvailableCash  float64            // paper cash ledger, net of open lots and pending BUYs
	OpenPositions  int                // open lots + pending BUYs
	SymbolExposure map[string]float64 // TotalExposure per symbol

	SymbolOpenQuantity map[string]float64 // Σ open lot quantity per symbol: what a SELL would close
	PendingSellSymbols map[string]bool    // symbols with an OPEN SELL order or an APPROVED SELL not yet ordered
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
	PositionSize float64  // USDT: Candidate.EstimatedExposure for BUY; open quantity × entry price for SELL
}
