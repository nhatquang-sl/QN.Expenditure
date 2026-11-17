package riskevaluate

import "trading_bot/internal/database/generated"

// snapshotInput holds the portfolio state derived from account balances and positions.
type snapshotInput struct {
	CandidateId   string
	Equity        float64
	AvailableCash float64
	TotalExposure float64
	UnrealizedPnl float64
	OpenPositions int
}

// computeSnapshotInput derives portfolio state from raw DB rows. Pure function — no I/O.
// CandidateId is left empty; the caller sets it before passing to buildRiskContext.
func computeSnapshotInput(balances []generated.AccountBalance, positions []generated.Position) snapshotInput {
	var availableCash float64
	for _, b := range balances {
		if b.Asset == "USDT" {
			availableCash = b.Available
			break
		}
	}

	var totalExposure, unrealizedPnl float64
	for _, p := range positions {
		totalExposure += p.CurrentPrice * p.Quantity
		unrealizedPnl += p.UnrealizedPnl
	}

	return snapshotInput{
		Equity:        availableCash + totalExposure,
		AvailableCash: availableCash,
		TotalExposure: totalExposure,
		UnrealizedPnl: unrealizedPnl,
		OpenPositions: len(positions),
	}
}

// countConsecutiveLosses counts trailing losses from the newest outcome backward.
// outcomes must be ordered newest-first (as returned by GetRecentTradeOutcomes).
func countConsecutiveLosses(outcomes []generated.TradeOutcome) int {
	count := 0
	for _, o := range outcomes {
		if o.NetPnl < 0 {
			count++
		} else {
			break
		}
	}
	return count
}

// calcWinRate returns the fraction of outcomes with non-negative NetPnl.
func calcWinRate(outcomes []generated.TradeOutcome) float64 {
	if len(outcomes) == 0 {
		return 0
	}
	wins := 0
	for _, o := range outcomes {
		if o.NetPnl >= 0 {
			wins++
		}
	}
	return float64(wins) / float64(len(outcomes))
}
