package riskevaluate

import "trading_bot/internal/database/generated"

// snapshotInput holds the paper portfolio state the gate evaluates against.
type snapshotInput struct {
	CandidateId    string
	Equity         float64
	AvailableCash  float64
	TotalExposure  float64
	UnrealizedPnl  float64
	OpenPositions  int
	SymbolExposure map[string]float64
	// SymbolOpenQuantity is Σ open lot quantity per symbol.
	SymbolOpenQuantity map[string]float64
	// PendingSellSymbols is set by the caller from GetPendingSellSymbols.
	PendingSellSymbols map[string]bool
}

// computeSnapshotInput derives the paper portfolio from the journal. Pure function — no I/O.
//
//   - AvailableCash = starting cash + realised PnL − open lot cost − pending BUY notional
//   - TotalExposure = Σ open lot quantity × current price + Σ pending BUY notional
//   - Equity        = starting cash + realised PnL + unrealised PnL
//   - OpenPositions = open lots + pending BUYs
//
// CandidateId is left empty; the caller sets it.
func computeSnapshotInput(
	startingCash float64,
	ledger generated.GetPaperCashLedgerRow,
	lots []generated.Position,
	pendingBuys []generated.GetPendingBuyExposureRow,
) snapshotInput {
	snap := snapshotInput{
		AvailableCash:      startingCash + ledger.RealisedPnl - ledger.OpenLotCost - ledger.PendingBuyNotional,
		SymbolExposure:     make(map[string]float64),
		SymbolOpenQuantity: make(map[string]float64),
	}

	for _, p := range lots {
		value := p.CurrentPrice * p.Quantity
		snap.SymbolExposure[p.Symbol] += value
		snap.SymbolOpenQuantity[p.Symbol] += p.Quantity
		snap.TotalExposure += value
		snap.UnrealizedPnl += p.UnrealizedPnl
		snap.OpenPositions++
	}
	for _, o := range pendingBuys {
		snap.SymbolExposure[o.Symbol] += o.Notional
		snap.TotalExposure += o.Notional
		snap.OpenPositions += int(o.PendingCount)
	}

	snap.Equity = startingCash + ledger.RealisedPnl + snap.UnrealizedPnl
	return snap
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
