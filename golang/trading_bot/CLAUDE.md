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
| `market` | `list` | `application/market/list` | `Queries` (`generated.Queries`) |
| `account` | `bootstrap` | `application/account/bootstrap` | `*sql.DB`, `credentials.Cipher` |
| `risk` | `evaluate` | `application/risk/evaluate` | `*sql.DB`, `HardRiskGate` (limits and starting cash are read per user) |
| `risk` | `sweep` | `application/risk/sweep` | `Queries` (`generated.Queries`), `risk/evaluate` handler |
| `order` | `create` | `application/order/create` | `*sql.DB` |
| `order` | `fill` | `application/order/fill` | `*sql.DB`, `CandleSource` (`kucoin.Service`) |
| `order` | `close` | `application/order/close` | `*sql.DB`, `CandleSource` (`kucoin.Service`) |
| `closerequest` | `process` | `application/closerequest/process` | `Queries` (`generated.Queries`), `order/close` handler |
| `position` | `mark` | `application/position/mark` | `Queries` (`generated.Queries`), `CandleSource` (`kucoin.Service`) |
| `portfolio` | `sync` | `application/portfolio/sync` | `*sql.DB`, `credentials.Cipher`, `AccountFactory` (opens a `kucoin.Service` per user) |

Where one logical step writes several rows (`risk/evaluate`, `order/fill`, `order/close`), the handler takes `*sql.DB` and runs that step in one transaction via `generated.New(db).WithTx(tx)`. `order/create` also takes `*sql.DB` but writes each order on its own, since orders are independent. Every `CandleSource` is a one-method interface declared in the handler's own package, so tests pass a fake instead of KuCoin.

### Feature map

Each feature groups its operations; every leaf shows what it does and what triggers it. "Tick" = `pipeline.run` in `cmd/main.go`, run once at startup and then every `PollIntervalSeconds`.

```mermaid
%%{init: {"theme": "base", "themeVariables": {"fontSize": "14px", "git0": "#334155", "gitBranchLabel0": "#ffffff", "cScale0": "#dbeafe", "cScaleLabel0": "#111827", "cScale1": "#fee2e2", "cScaleLabel1": "#111827", "cScale2": "#dcfce7", "cScaleLabel2": "#111827", "cScale3": "#fef3c7", "cScaleLabel3": "#111827", "cScale4": "#ede9fe", "cScaleLabel4": "#111827", "cScale5": "#cffafe", "cScaleLabel5": "#111827"}}}%%
mindmap
  root((application))
    market
      ["`**list**
      List the symbol×timeframes to scan
      _Triggered by:_ tick, before candidatetrade/find`"]
    candidatetrade
      ["`**find**
      Fetch closed candles, compute indicators, run the strategy, save a candidate trade
      _Triggered by:_ tick, one goroutine per symbol×timeframe`"]
    risk
      ["`**evaluate**
      Run the hard risk gate on one candidate against the paper portfolio; save snapshot, context and decision
      _Triggered by:_ risk/sweep`"]
      ["`**sweep**
      Evaluate fresh candidates that have no decision yet
      _Triggered by:_ tick, after all find goroutines finish`"]
    order
      ["`**create**
      Open a paper order for each approved decision
      _Triggered by:_ tick, after risk/sweep`"]
      ["`**fill**
      Fill OPEN orders whose price was crossed; BUY opens a lot, SELL closes lots
      _Triggered by:_ tick, after order/create`"]
      ["`**close**
      Close a FILLED BUY at the latest price and record its outcome
      _Triggered by:_ closerequest/process`"]
    closerequest
      ["`**process**
      Close the lot behind each pending close request
      _Triggered by:_ tick, after order/fill`"]
    account
      ["`**bootstrap**
      Create the configured trading account if it is missing
      _Triggered by:_ startup`"]
    position
      ["`**mark**
      Mark open lots to the latest 15min close
      _Triggered by:_ tick, last step`"]
    portfolio
      ["`**sync**
      Journal real KuCoin balances for observability
      _Triggered by:_ tick, first step`"]
```

### Pipeline tick

`pipeline.run` in `cmd/main.go` runs, in order:

```
portfolio/sync                        journal each user's real balances (non-fatal, not read by the gate)
market/list                           subscribed symbol×timeframes of users with trading enabled
per market goroutine:
  candidatetrade/find                 shared candidate, once per market
wg.Wait()
risk/sweep                            evaluate each (candidate, subscribed user) without a decision
order/create                          OPEN orders for approved decisions
order/fill                            fill crossed orders: BUY opens a lot, SELL closes the seller's lots
closerequest/process                  close lots users asked to close (trading_api inserts the requests)
position/mark                         mark open lots to the latest 15min close
```

The bot has no HTTP server. Users close positions by inserting `close_requests` rows (through trading_api). `order/close` returns `ErrOrderNotFound` for another user's order, and marks the close request DONE inside the close's own transaction, so the close and its request never disagree. A lot a SELL fill closed earlier in the tick leaves its request for `closerequest/process` to mark FAILED ("position is not open").

`CandidateMaxAgeMinutes` bounds both evaluation (the sweep ignores older candidates) and ordering: an approval not ordered within it expires, so order/create skips it and it stops reserving cash and a slot.

### KuCoin service

`internal/services/kucoin/` owns all KuCoin API communication (split into `config.go`, `balance.go`, `open_order.go`, `service.go`, all `package kucoin`):

- `NewService(cfg Config)`: single constructor; pass populated `Config` for authenticated use, empty `Config{}` for public-only use
- `GetClosedCandles(ctx, symbol, timeframe, limit)`: returns up to `limit` closed candles, oldest-first. Always sends a `startAt`/`endAt` window (without one KuCoin returns only 100 rows), drops the candle still forming, and errors on an unknown timeframe or a `limit` outside 1..1499. `Config.BaseUrl` overrides the API host (tests point it at `httptest`).
- `GetBalances(ctx)`: spot account balances via `/api/v1/accounts?type=trade` (V2 Signature auth)
- `GetOpenOrders(ctx)`: active orders via `/api/v1/orders?status=active&tradeType=TRADE` (V2 Signature auth)

Domain types defined in `kucoin` package: `Config`, `Balance`, `OpenOrder`, `Candle` (via `marketdata`).

### Paper trading model

The risk gate evaluates the **paper** portfolio, never real exchange balances (`portfolio/sync` journals those for observability only):

- **Users.** `candidate_trades` is shared market data. Every account-level row (snapshots, contexts, decisions, orders, fills, lots, outcomes, close requests) carries `user_id`, the .NET identity user Id, and every account query filters by it. Uniqueness is per `(user_id, candidate_id)`. Settings live in `trading_accounts` (starting cash, `trading_enabled`), `risk_limits`, `symbol_subscriptions` and `exchange_credentials`, written by trading_api. Users without `risk_limits` are not evaluated.
- **Exchange credentials** are sealed with AES-256-GCM (`pkg/credentials`, key from `TRADING_CREDENTIALS_KEY`, version stored per row). `portfolio/sync` decrypts them per user and replaces that user's `account_balances`; a failure is recorded in `last_error` as a fixed, user-safe reason (the raw error is only logged) and never stops other users.
- **trading_api's access** is the `trading_api` Postgres role (migration 000005): SELECT on every table, including tables later migrations create, and no writes. A migration that lets trading_api write a table grants it there and adds the table to `tradingApiWritable` in `internal/database/trading_api_role_test.go`.
- **Trading disabled.** No new decisions (sweep) and no new orders (create); OPEN orders still fill and close requests are still processed.

- **Lots.** Each filled BUY order opens one `positions` row (`paper_order_id` UNIQUE). A lot is open while `closed_at IS NULL`; closing keeps its quantity.
- **Order status.** BUY `OPEN → FILLED → CLOSED`; SELL `OPEN → FILLED`. Transitions are conditional claims (`ClaimOpenOrder`, `ClaimFilledOrder`, `:execrows`), so only one caller wins.
- **SELL closes longs** (spot only, no shorts). Its quantity is every open lot the user holds on the symbol; its fill closes each of those lots with one `trade_outcome` (`close_reason = 'SELL_SIGNAL'`).
- **Pending BUYs** (OPEN BUY orders, and APPROVED BUY decisions not yet ordered) count as open positions, exposure and committed cash.
- **Cash** = the user's `starting_cash_usdt` + realised PnL − open lot cost − pending BUY notional (`GetPaperCashLedger`).
- **`risk/evaluate`** is idempotent per user (returns the user's existing decision) and serialised per user by `pg_advisory_xact_lock`, so concurrent evaluations cannot all take the user's last free slot, and users never wait on each other. The limits used are recorded in the risk context.

### Tests

Handler tests run against real Postgres via testcontainers: call `testutil.Postgres(t)` (`tests/testutil/postgres.go`), which starts one container per test binary, migrates it and truncates every table. Without Docker these tests skip, or fail when `CI` is set. Seed rows with the `testutil.Seed*` helpers: account-level rows belong to `testutil.DefaultUserId` (its account is created on demand), and the `*ForUser` variants and `SeedAccount` / `SeedSubscription` set up other users. `tests/integration` runs the whole lifecycle end to end. trading_api's HTTP tests reuse `testutil` too, so changing a seed helper's signature breaks them.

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

`GetRiskDecisionByCandidate` and `GetCandidateTrade` run first, outside any transaction. Everything else runs in one transaction that starts with `LockRiskEvaluation` and checks for an existing decision again once the lock is held. Every account read and write is scoped to the command's `UserId`.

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
database trading_accounts
database risk_limits

component "risk/evaluate\nhandler" as handler

handler --> risk_decisions      : READ GetRiskDecisionByCandidate\n(before the transaction, and again under the lock)
handler --> candidate_trades    : READ GetCandidateTrade
handler --> trading_accounts    : READ GetTradingAccount\n(starting cash, joined to risk_limits)
handler --> risk_limits         : READ GetTradingAccount
handler --> positions           : READ GetOpenPositions (open lots)
handler --> paper_orders        : READ GetPendingBuyExposure\nGetPendingSellSymbols
handler --> trade_outcomes      : READ GetPaperCashLedger\nGetDailyPnL, GetRecentTradeOutcomes
handler --> portfolio_snapshots : WRITE InsertPortfolioSnapshot
handler --> risk_contexts       : WRITE InsertRiskContext
handler --> risk_decisions      : WRITE InsertRiskDecision

@enduml
```
