package testutil

import (
	"context"

	"trading_bot/internal/marketdata"
)

// StaticCandles is an in-memory candle source returning the same candles for any
// symbol/timeframe (trimmed to the most recent limit). Use it to stub KuCoin.
type StaticCandles struct {
	Candles []marketdata.Candle
	Err     error
}

func (s StaticCandles) GetClosedCandles(_ context.Context, _, _ string, limit int) ([]marketdata.Candle, error) {
	if s.Err != nil {
		return nil, s.Err
	}
	c := s.Candles
	if limit > 0 && len(c) > limit {
		c = c[len(c)-limit:]
	}
	return c, nil
}
