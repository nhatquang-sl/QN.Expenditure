# Claude Code Instructions for trading_bot

## Feature Structure

Every business operation is a `handler.go` file inside `internal/application/{feature}/{operation}/`.

All KuCoin HTTP communication goes through the `internal/services/kucoin/` package, never in application handlers directly.

### Handler anatomy

Every handler follows this exact pattern (see `candidatetrade/find/handler.go`):

```go
// Command: the handler's input (exported struct).
type Command struct { ... }

// Result: the handler's output (exported struct). Empty Result{} = no action taken.
type Result struct { ... }

// handler: private struct holding injected dependencies.
type handler struct { ... }

// NewHandler: the only exported constructor; returns the shared Handler interface.
func NewHandler(...) app.Handler[Command, Result] { return &handler{...} }

// Handle: implements app.Handler[Command, Result].
func (h *handler) Handle(ctx context.Context, cmd Command) (Result, error) { ... }
```

### Handler registry

| Feature | Operation | Package | Key dependencies |
|---|---|---|---|
| `candidatetrade` | `find` | `application/candidatetrade/find` | `CandleSource` (`kucoin.Service`), `indicator.Engine`, `strategy.Strategy`, `TradeInserter` (`generated.Queries`) |
| `risk` | `evaluate` | `application/risk/evaluate` | `*sql.DB`, `HardRiskGate`, `RiskLimits`, paper starting cash |
| `risk` | `sweep` | `application/risk/sweep` | `Queries` (`generated.Queries`), `risk/evaluate` handler |
| `order` | `create` | `application/order/create` | `*sql.DB` |
| `order` | `fill` | `application/order/fill` | `*sql.DB`, `CandleSource` (`kucoin.Service`) |
| `order` | `close` | `application/order/close` | `*sql.DB`, `CandleSource` (`kucoin.Service`) |
| `position` | `mark` | `application/position/mark` | `Queries` (`generated.Queries`), `CandleSource` (`kucoin.Service`) |
| `portfolio` | `sync` | `application/portfolio/sync` | `kucoin.Service`, `generated.Queries` |

Where one logical step writes several rows (`risk/evaluate`, `order/fill`, `order/close`), the handler takes `*sql.DB` and runs that step in one transaction via `generated.New(db).WithTx(tx)`. `order/create` also takes `*sql.DB` but writes each order on its own, since orders are independent. Every `CandleSource` is a one-method interface declared in the handler's own package, so tests pass a fake instead of KuCoin.

### Pipeline tick

`runPipeline` in `cmd/main.go` runs, in order:

```
portfolio/sync                        journal real balances (non-fatal, not read by the gate)
per symbol×timeframe goroutine:
  candidatetrade/find                 → Result{TradeId}
  risk/evaluate (if TradeId != "")    inline, same goroutine
wg.Wait()
risk/sweep                            retry fresh candidates without a decision
order/create                          OPEN orders for approved decisions
order/fill                            fill crossed orders: BUY opens a lot, SELL closes lots
position/mark                         mark open lots to the latest 15min close
```

`order/close` is not part of the tick: it runs from `POST /orders/{id}/close` (404 unknown order, 409 not a FILLED BUY).

### KuCoin service

`internal/services/kucoin/` owns all KuCoin API communication (split into `config.go`, `balance.go`, `open_order.go`, `service.go`, all `package kucoin`):

- `NewService(cfg Config)`: single constructor; pass populated `Config` for authenticated use, empty `Config{}` for public-only use
- `GetClosedCandles(ctx, symbol, timeframe, limit)`: returns up to `limit` closed candles, oldest-first. Always sends a `startAt`/`endAt` window (without one KuCoin returns only 100 rows), drops the candle still forming, and errors on an unknown timeframe or a `limit` outside 1..1499. `Config.BaseUrl` overrides the API host (tests point it at `httptest`).
- `GetBalances(ctx)`: spot account balances via `/api/v1/accounts?type=trade` (V2 Signature auth)
- `GetOpenOrders(ctx)`: active orders via `/api/v1/orders?status=active&tradeType=TRADE` (V2 Signature auth)

Domain types defined in `kucoin` package: `Config`, `Balance`, `OpenOrder`, `Candle` (via `marketdata`).

### Paper trading model

The risk gate evaluates the **paper** portfolio, never real exchange balances (`portfolio/sync` journals those for observability only):

- **Lots.** Each filled BUY order opens one `positions` row (`paper_order_id` UNIQUE). A lot is open while `closed_at IS NULL`; closing keeps its quantity.
- **Order status.** BUY `OPEN → FILLED → CLOSED`; SELL `OPEN → FILLED`. Transitions are conditional claims (`ClaimOpenOrder`, `ClaimFilledOrder`, `:execrows`), so only one caller wins.
- **SELL closes longs** (spot only, no shorts). Its quantity is every open lot on the symbol; its fill closes every lot with one `trade_outcome` each (`close_reason = 'SELL_SIGNAL'`).
- **Pending BUYs** (OPEN BUY orders, and APPROVED BUY decisions not yet ordered) count as open positions, exposure and committed cash.
- **Cash** = `PaperStartingCashUsdt` + realised PnL − open lot cost − pending BUY notional (`GetPaperCashLedger`).
- **`risk/evaluate`** is idempotent (returns an existing decision) and serialised by `pg_advisory_xact_lock`, so the concurrent symbol×timeframe goroutines cannot all take the last free slot.

### Tests

Handler tests run against real Postgres via testcontainers: call `testutil.Postgres(t)` (`tests/testutil/postgres.go`), which starts one container per test binary, migrates it and truncates every table. Without Docker these tests skip, or fail when `CI` is set. Seed rows with the `testutil.Seed*` helpers. `tests/integration` runs the whole lifecycle end to end.

## Domain Model

Three core concepts form the signal pipeline:

| Concept | Package | Role |
|---|---|---|
| `Engine` | `indicator` | Computes technical indicators from raw candles |
| `Strategy` | `strategy` | Decides whether market conditions warrant a trade signal |
| `handler` | `application/candidatetrade/find` | Orchestrates the pipeline: fetches candles, evaluates, deduplicates, and persists |

`Snapshot` (output of `Engine`) is the glue: consumed by `Strategy` for decisions and written directly to PostgreSQL via sqlc.

### Signal pipeline flow

```
KuCoin REST API
    │  []Candle (up to 1000 closed candles)
    ▼
indicator.Engine.Calculate()
    │  indicator.Snapshot  (RSI, BB, RSISlope, DivergenceType)
    ▼
strategy.Strategy.Evaluate(MarketContext{Candle, Indicators})
    │  *strategy.Signal  (nil = no signal, stop here)
    ▼
handler: idempotency key check (in-memory seen map)
    │  duplicate → stop here
    ▼
DB via sqlc InsertCandidateTrade (ON CONFLICT DO NOTHING)
```

### Architecture notes

- There is no intermediate domain object between `Signal` and the database row. The handler builds `InsertCandidateTradeParams` directly.
- In-memory deduplication (`sync.Mutex` + `seen map[string]struct{}`) guards against re-processing the same candle within a single process run: `reserve(key)` claims the key before the insert, and `release(key)` frees it if the insert fails so the next tick retries. The DB `ON CONFLICT DO NOTHING` on `idempotency_key` guards against duplicates across restarts; when it affects no rows the handler returns an empty `Result` and logs nothing.
- Idempotency key format: `Symbol:Timeframe:CloseTime:StrategyName:StrategyVersion`
- Business logic (dedup, key generation, persistence) lives in `internal/application/candidatetrade/find/handler.go`, not in separate domain packages.

### PlantUML

```plantuml
@startuml trading_bot_domain

skinparam packageStyle rectangle
skinparam defaultFontSize 12

package "marketdata" {
  class Candle {
    + Symbol: string
    + Timeframe: string
    + OpenTime: time.Time
    + CloseTime: time.Time
    + Open, High, Low, Close, Volume: float64
    + IsClosed: bool
  }
}

package "indicator" {
  interface Engine {
    + Calculate([]Candle): (Snapshot, error)
  }

  class Snapshot {
    + RSI: float64
    + BBUpper, BBMiddle, BBLower: float64
    + BBWidth, BBPercentB: float64
    + RSISlope: float64
    + DivergenceType: DivergenceType
  }

  Engine ..> Snapshot : produces
  Engine ..> Candle : consumes
}

package "strategy" {
  class MarketContext {
    + Candle: Candle
    + Indicators: Snapshot
  }

  interface Strategy {
    + Evaluate(MarketContext): (*Signal, error)
  }

  class Signal {
    + Side: BUY | SELL
    + Score: int
    + Reasons: []string
  }

  class DivergenceStrategy implements Strategy

  Strategy ..> Signal : returns
  Strategy ..> MarketContext : consumes
  MarketContext --> Candle
  MarketContext --> Snapshot
}

package "application/candidatetrade/find" {
  class handler {
    - candles: CandleSource
    - eng: indicator.Engine
    - strat: strategy.Strategy
    - inserter: TradeInserter
    - seen: map[string]struct{}  (reserve / release)
    + Handle(Command): Result
  }

  class Command {
    + Symbol: string
    + Timeframe: string
    + CandleLimit: int
  }

  class Result {
    + TradeId: string
  }

  handler ..> Command : receives
  handler ..> Result : returns
  handler ..> Candle : fetches
  handler ..> Snapshot : uses
  handler ..> Signal : evaluates
}

note bottom of handler
  Persists InsertCandidateTradeParams
  directly to PostgreSQL via sqlc.
  Consumed downstream by
  Risk Engine and LLM.
end note

@enduml
```

### risk/evaluate Handler: DB Table Access

`GetRiskDecisionByCandidate` and `GetCandidateTrade` run first, outside any transaction. Everything else runs in one transaction that starts with `LockRiskEvaluation` and checks for an existing decision again once the lock is held.

```plantuml
@startuml risk_evaluate_db

skinparam packageStyle rectangle
skinparam defaultFontSize 12

database candidate_trades
database positions
database paper_orders
database portfolio_snapshots
database risk_contexts
database risk_decisions
database trade_outcomes

component "risk/evaluate\nhandler" as handler

handler --> risk_decisions      : READ GetRiskDecisionByCandidate\n(before the transaction, and again under the lock)
handler --> candidate_trades    : READ GetCandidateTrade
handler --> positions           : READ GetOpenPositions (open lots)
handler --> paper_orders        : READ GetPendingBuyExposure\nGetPendingSellSymbols
handler --> trade_outcomes      : READ GetPaperCashLedger\nGetDailyPnL, GetRecentTradeOutcomes
handler --> portfolio_snapshots : WRITE InsertPortfolioSnapshot
handler --> risk_contexts       : WRITE InsertRiskContext
handler --> risk_decisions      : WRITE InsertRiskDecision

@enduml
```
