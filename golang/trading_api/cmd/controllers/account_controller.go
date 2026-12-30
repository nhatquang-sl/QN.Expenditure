package controllers

import (
	"errors"
	"log/slog"
	"net/http"

	"trading_api/cmd/middleware"
	accountget "trading_api/internal/application/account/get"

	app "qn.expenditure/shared/app"
	"qn.expenditure/shared/httpx"
)

type AccountDto struct {
	StartingCashUsdt float64 `json:"startingCashUsdt"`
	TradingEnabled   bool    `json:"tradingEnabled"`
}

// RegisterAccount adds the account settings routes, all behind auth.
func RegisterAccount(
	mux *http.ServeMux,
	auth func(http.Handler) http.Handler,
	get app.Handler[accountget.Command, accountget.Result],
	logger *slog.Logger,
) {
	mux.Handle("GET /settings/account", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		result, err := get.Handle(r.Context(), accountget.Command{UserId: middleware.UserId(r.Context())})
		if errors.Is(err, accountget.ErrAccountNotSetUp) {
			httpx.NotFound(w, "account not set up")
			return
		}
		if err != nil {
			httpx.Unexpected(r.Context(), w, logger, err)
			return
		}
		httpx.Ok(w, AccountDto{
			StartingCashUsdt: result.StartingCashUsdt,
			TradingEnabled:   result.TradingEnabled,
		})
	})))
}
