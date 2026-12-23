package riskevaluate

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"trading_bot/internal/database/generated"
)

func TestComputeSnapshotInput_LotsOpenBuysAndLedger(t *testing.T) {
	ledger := generated.GetPaperCashLedgerRow{RealisedPnl: 120, OpenLotCost: 3000, PendingBuyNotional: 500}
	lots := []generated.Position{
		{Symbol: "BTCUSDT", Quantity: 0.02, CurrentPrice: 55000, UnrealizedPnl: 100}, // cost 1000, value 1100
		{Symbol: "BTCUSDT", Quantity: 0.02, CurrentPrice: 55000, UnrealizedPnl: 100},
		{Symbol: "ETHUSDT", Quantity: 0.5, CurrentPrice: 1800, UnrealizedPnl: -100}, // cost 1000, value 900
	}
	pendingBuys := []generated.GetPendingBuyExposureRow{{Symbol: "BTCUSDT", PendingCount: 1, Notional: 500}}

	snap := computeSnapshotInput(10_000, ledger, lots, pendingBuys)

	assert.InDelta(t, 6620.0, snap.AvailableCash, 1e-9, "10000 + 120 - 3000 - 500")
	assert.InDelta(t, 3600.0, snap.TotalExposure, 1e-9, "1100 + 1100 + 900 + 500")
	assert.InDelta(t, 100.0, snap.UnrealizedPnl, 1e-9)
	assert.InDelta(t, 10_220.0, snap.Equity, 1e-9, "10000 + 120 realised + 100 unrealised")
	assert.Equal(t, 4, snap.OpenPositions, "3 lots + 1 OPEN BUY")
	assert.InDelta(t, 2700.0, snap.SymbolExposure["BTCUSDT"], 1e-9, "two lots + OPEN BUY")
	assert.InDelta(t, 900.0, snap.SymbolExposure["ETHUSDT"], 1e-9)
}

func TestComputeSnapshotInput_EmptyPortfolio_IsAllStartingCash(t *testing.T) {
	snap := computeSnapshotInput(10_000, generated.GetPaperCashLedgerRow{}, nil, nil)

	assert.Equal(t, 10_000.0, snap.AvailableCash)
	assert.Equal(t, 10_000.0, snap.Equity)
	assert.Zero(t, snap.TotalExposure)
	assert.Zero(t, snap.OpenPositions)
	assert.Empty(t, snap.SymbolExposure)
}

// Equity is cash plus what the cash bought plus its gain: the ledger must balance.
func TestComputeSnapshotInput_EquityEqualsCashPlusCommittedPlusUnrealised(t *testing.T) {
	ledger := generated.GetPaperCashLedgerRow{RealisedPnl: -40, OpenLotCost: 2000, PendingBuyNotional: 500}
	lots := []generated.Position{{Symbol: "BTCUSDT", Quantity: 20, CurrentPrice: 105, UnrealizedPnl: 100}}

	snap := computeSnapshotInput(10_000, ledger, lots, nil)

	assert.InDelta(t, snap.AvailableCash+ledger.OpenLotCost+ledger.PendingBuyNotional+snap.UnrealizedPnl, snap.Equity, 1e-9)
}
