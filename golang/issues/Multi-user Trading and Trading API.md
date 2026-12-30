Status: ready-for-agent

# Spec: Multi-user Trading and Trading API

## Problem Statement

The trading bot runs one paper portfolio for one operator. Its symbols, timeframes, risk limits and paper starting cash come from a config file, and the only way to interact with it is a single close endpoint served from inside the bot process. As a result:

- Nobody other than the operator can use it, and there is no notion of whose portfolio, risk decision or trade outcome a row belongs to.
- A user cannot see their portfolio, open lots, trade history or why the bot approved or rejected a candidate trade without querying the database directly.
- A user cannot change their own risk limits, choose which symbols and timeframes to trade, pause trading, or connect their KuCoin account without editing config and restarting the bot.
- The bot process mixes trading with HTTP concerns, so an API restart or crash interrupts trading ticks, and the public-facing process holds exchange secrets.

Users already sign in through the .NET WebAPI, which issues access and refresh tokens as cookies. The trading platform does not recognise those users today.

## Solution

Make the trading platform multi-user and add a separate service, **trading_api**, that exposes it to signed-in users.

- **Shared market data, per-user accounts.** Candidate trades stay shared: a BTCUSDT 15min signal is computed once per tick, whoever subscribes to it. Everything from the risk decision onwards (portfolio snapshots, risk contexts, risk decisions, paper orders, fills, lots, trade outcomes, account balances) belongs to one user.
- **Per-user settings.** Each user has a trading account (paper starting cash, trading on or off), their own risk limits, their own symbol and timeframe subscriptions, and optionally encrypted KuCoin credentials.
- **The bot stays a trading engine.** trading_bot evaluates each candidate trade once per subscribed user, runs each user's orders and lots in isolation, and processes close requests on its tick. Its HTTP server is removed.
- **trading_api is the user's window.** A user signed in to the existing web app can see their portfolio summary, lots, trades, orders, signals and the full journal behind any signal, change their settings, and request a close. It validates the same access token the .NET WebAPI issues and uses that token's user Id for every query.

## User Stories

### Signing in and access

1. As a signed-in user, I want the trading pages to work with my existing login, so that I do not need a separate account or password for trading.
2. As a signed-in user, I want my session to refresh silently when my access token expires, so that trading pages keep working without me logging in again.
3. As a signed-in user, I want to be sent to the login page when my session can no longer be refreshed, so that I understand why my trading data is not loading.
4. As a user who has not confirmed my email, I want a clear "email not confirmed" message from trading features, so that I know what to do before I can trade.
5. As a user, I want to be certain that no request can show or change another user's portfolio, so that my trading data stays private.
6. As a user, I want a resource belonging to someone else to look exactly like a resource that does not exist, so that nobody can discover other users' orders or lots by guessing Ids.
7. As a user, I want actions that change my account to be rejected when they come from another website, so that a malicious page cannot close my positions or change my settings using my cookie.

### Account setup

8. As a new user, I want to create a trading account with a paper starting cash amount, so that I can start paper trading.
9. As a new user, I want sensible default risk limits applied when my account is created, so that I can trade safely before tuning anything.
10. As a user without a trading account, I want every trading feature to tell me my account is not set up, so that I know the first step.
11. As a user, I want creating my account twice to be rejected, so that I cannot accidentally reset my paper history.
12. As a user, I want my paper starting cash fixed once my account exists, so that my past decisions and PnL stay meaningful.

### Subscriptions

13. As a user, I want to choose which symbols and timeframes I trade, so that the bot only acts on markets I care about.
14. As a user, I want to replace my subscription list in one action, so that changing my markets is simple.
15. As a user, I want an unknown symbol or unsupported timeframe rejected with a plain message, so that I do not subscribe to something the bot cannot trade.
16. As a user, I want a new subscription to apply only to signals created after I subscribed, so that I am not suddenly entered into an old signal.
17. As a user, I want to see my current subscriptions, so that I know what the bot is watching for me.

### Risk limits

18. As a user, I want to see my current risk limits, so that I understand how the hard risk gate will treat my candidate trades.
19. As a user, I want to change my maximum daily loss, maximum portfolio exposure, maximum symbol exposure, maximum open positions, maximum consecutive losses, minimum order size and order size, so that the bot trades to my own risk appetite.
20. As a user, I want invalid limits (for example an order size below the minimum order size, or negative values) rejected with one plain message, so that I cannot save a setting that would break the gate.
21. As a user, I want new limits to apply from the next evaluation, so that the change takes effect without a restart.
22. As a user, I want each risk decision to record the limits it was evaluated against, so that I can still explain an old decision after I change my limits.

### Pausing trading

23. As a user, I want to turn trading off for my account, so that the bot stops taking new positions for me.
24. As a user, I want orders that are already open to still fill while trading is off, so that pausing never leaves a half-finished trade.
25. As a user, I want my close requests to still be processed while trading is off, so that I can exit positions after pausing.
26. As a user, I want to turn trading back on, so that the bot resumes evaluating new signals for me.

### Exchange credentials

27. As a user, I want to store my KuCoin API key, secret and passphrase, so that my real exchange balances can be journalled alongside my paper portfolio.
28. As a user, I want my credentials never shown back to me or anyone else, so that they cannot leak through the API.
29. As a user, I want to see whether credentials are connected, when they were last used and the last error, so that I know whether balance syncing works.
30. As a user, I want to remove my credentials, so that the platform stops calling KuCoin on my behalf.
31. As a user, I want one user's broken credentials not to affect other users' balance syncing, so that the platform stays reliable.

### Portfolio and positions

32. As a user, I want a portfolio summary with equity, available paper cash, total exposure, realised PnL, unrealised PnL, today's PnL, open positions, pending BUYs, win rate, consecutive losses and whether trading is on, so that I can see how I am doing at a glance.
33. As a user, I want the summary's cash and equity to match exactly what the hard risk gate uses, so that the dashboard never disagrees with the bot's decisions.
34. As a user, I want to list my open lots with quantity, entry price, current price, unrealised PnL in value and percentage, and when each opened, so that I know what I hold.
35. As a user, I want each lot to show the signal that opened it (timeframe, strategy, score), so that I know why I hold it.
36. As a user, I want to list my closed lots, so that I can review past holdings.
37. As a user, I want an open lot to show whether a close request is already pending, so that I do not request it twice.

### Closing positions

38. As a user, I want to request a close on one of my open lots, so that I can exit a position when I choose.
39. As a user, I want my close request accepted immediately with a request Id, so that the page stays responsive while the bot processes it.
40. As a user, I want to check a close request's status, net PnL and any error, so that I know when and how it completed.
41. As a user, I want repeated clicks on close to return the same pending request, so that I never close twice.
42. As a user, I want a close request for a lot that is already closed rejected with a plain message, so that I understand nothing happened.
43. As a user, I want a failed close (for example a lot that could not be closed) recorded with a readable reason, so that I can act on it.

### Trades and orders

44. As a user, I want to list my trade outcomes with entry price, exit price, quantity, gross and net PnL, close reason, opening and closing times and holding time, so that I can review results.
45. As a user, I want to filter trade outcomes by symbol and date range, so that I can focus on one market or period.
46. As a user, I want to list my paper orders by status (open, filled, closed), so that I can see what is pending.
47. As a user, I want long lists to page reliably without skipping or repeating rows, so that I can browse my full history.

### Signals and reasoning

48. As a user, I want to see the shared signals for my subscriptions with side, score, reasons and key indicators, so that I know what the strategy saw.
49. As a user, I want each signal to show my own risk decision (approved, rejected or still pending) with its reasons and position size, so that I know what the bot did for me.
50. As a user, I want to filter signals by symbol, timeframe and decision, so that I can find, for example, every rejection on BTCUSDT.
51. As a user, I want to open a signal's full timeline (candidate trade, portfolio snapshot, risk context, risk decision, paper order, fill, lot, trade outcome), so that I can understand exactly why a trade happened or did not.
52. As a user, I want missing timeline stages shown as empty, so that I can see where the journey stopped.
53. As a user, I want signals for markets I do not subscribe to hidden from me, so that the list stays relevant.

### Errors

54. As a user, I want every error to be a short plain message, so that the app can show it in a notification without technical detail.
55. As a user, I want unexpected failures to say "Internal Server Error" without internals, so that nothing sensitive is exposed.

### Bot behaviour

56. As a user, I want my open lots, pending BUYs, cash and daily loss to be the only things counted against my limits, so that other users' trading never blocks mine.
57. As a user, I want a SELL signal to close only my own lots on that symbol, so that another user's SELL never closes my positions.
58. As a user, I want my risk evaluation never to wait on another user's, so that busy accounts do not slow mine down.
59. As a user, I want a candidate trade whose evaluation failed to be retried for me while it is still fresh, so that a transient error does not cost me a trade.
60. As a user, I want the latest price applied to my open lots every tick, so that unrealised PnL and exposure are current.

### Operator and developer

61. As the operator, I want my existing paper history carried into my new user account (or deliberately reset), so that the migration to multi-user is a choice, not an accident.
62. As the operator, I want signal generation cost to stay the same however many users subscribe to a market, so that adding users does not multiply KuCoin requests.
63. As the operator, I want the bot to keep trading when trading_api is restarted or fails, so that deployments of one never interrupt the other.
64. As the operator, I want trading_api unable to write the trading journal at the database level, so that the bot stays the single writer of trading history.
65. As the operator, I want trading_api reachable only through the web app's origin, so that it has no extra public surface.
66. As the operator, I want the encryption key for credentials kept outside the database, so that a database dump alone does not expose them.
67. As the operator, I want the Postgres connection budget to stay within limits after adding trading_api, so that no service is starved of connections.
68. As a frontend developer, I want a generated TypeScript client for trading_api, so that requests and responses are typed and consistent with the existing generated client.
69. As a frontend developer, I want the trading_api client to share the existing HTTP instance and 401 refresh handling, so that I do not write auth code twice.
70. As a developer, I want the API contract generated from the Go code, so that documentation cannot drift from behaviour.
71. As a developer, I want a check that fails when the committed API spec is out of date, so that the TypeScript client is never generated from a stale contract.
72. As a developer, I want the API docs page available outside production only, so that I can explore the API locally without exposing it publicly.
73. As a developer, I want a test that proves a token produced by the real .NET token code is accepted by trading_api, so that claim names or issuer settings can never silently diverge.

## Implementation Decisions

### Architecture

The target shape once all slices ship. trading_api never trades: it writes settings and close requests, and the bot acts on them on its next tick.

```mermaid
flowchart LR
    browser["Browser<br/>React web app"]
    webapi[".NET WebAPI<br/>sole token issuer"]
    nginx["nginx<br/>strips /trading-api<br/>sets X-Real-IP, X-Request-Id<br/>blanks Authorization"]
    api["go-trading-api<br/>no host port"]
    bot["go-trading-bot<br/>owns schema and migrations"]
    db[("Postgres<br/>trading database")]
    kucoin["KuCoin"]

    browser -- "login, refresh" --> webapi
    webapi -- "accessToken cookie<br/>HS256, shared Jwt config" --> browser
    browser -- "/trading-api/... with cookie" --> nginx
    nginx -- "Docker network" --> api
    api -- "read journal<br/>write settings, insert close requests<br/>trading_api role" --> db
    bot -- "migrations, journal writes<br/>reads settings and close requests" --> db
    bot -- "candles, per-user balances" --> kucoin
```

Every request passes through one stack, built by a single constructor that production and the controller tests share (and, from slice 2.1, the OpenAPI generator), so tests exercise the production wiring:

```mermaid
sequenceDiagram
    autonumber
    participant B as Browser
    participant N as nginx
    participant L as Request log
    participant A as RequireUser
    participant C as Controller
    participant H as Handler
    participant D as Postgres

    B->>N: GET /trading-api/settings/account (accessToken cookie)
    N->>L: GET /settings/account + X-Request-Id, X-Real-IP
    L->>A: route matched
    alt missing or invalid token
        A-->>B: 401 {"message": "Unauthorized"}
    else type NEED_ACTIVATE
        A-->>B: 403 {"message": "email not confirmed"}
    else valid
        A->>C: user Id from the "id" claim, in context
        C->>H: Command{UserId}
        H->>D: query filtered by user_id
        D-->>H: rows
        H-->>C: Result or domain error
        C-->>B: 200 JSON, or 404 / 409 / 500 as {"message"}
    end
    Note over L: logs method, path, status, duration,<br/>request Id, client IP, user Id.<br/>Never cookies, headers or query strings.
```

From slice 2.1, the Go operations are the source of truth for the web app's client:

```mermaid
flowchart LR
    ops["Huma operations"] --> gen["OpenAPI generator<br/>builds routes, no database"]
    gen --> spec["openapi.json<br/>OpenAPI 3.0.3, committed"]
    spec --> drift{{"drift test<br/>fails when stale"}}
    spec --> nswag["NSwag<br/>gen-trading-api-client"]
    nswag --> client["generated TypeScript client<br/>shared axios instance"]
    client --> hooks["React Query hooks"]
```

### Data model

- **Market layer vs account layer.** Candidate trades have no user. Portfolio snapshots, risk contexts, risk decisions, paper orders, paper fills, positions (lots), trade outcomes and account balances each gain a non-null text `user_id`.
- `user_id` is the .NET identity user Id from the access token's `id` claim. The user store lives in a different database, so there is no foreign key; ownership is enforced by the API and by every query.
- Every per-candidate uniqueness rule on account tables becomes per user and candidate (snapshots, risk contexts, risk decisions, paper orders, trade outcomes). Account balance uniqueness becomes per user and asset. Fill and lot uniqueness per paper order is unchanged.
- Open-lot and status indexes are rebuilt to lead with `user_id`.
- **New settings tables**, written only by trading_api and read by the bot:
  - trading account: user, paper starting cash, trading enabled, timestamps.
  - risk limits: one row per user mirroring the existing risk limits (maximum daily loss, maximum portfolio exposure, maximum symbol exposure, maximum open positions, maximum consecutive losses, minimum order size, order size), with a database check that order size is at least the minimum order size.
  - symbol subscriptions: user, symbol, timeframe, created at; unique per user, symbol and timeframe.
  - exchange credentials: user, encrypted key, secret and passphrase, key version, created at, last used at, last error (a fixed, user-safe reason; the raw error is only logged).
- **New command table** for close requests: request Id, user, paper order, status (`PENDING`, `DONE`, `FAILED`), net PnL, error, created at, processed at. At most one pending request per paper order. There is no `PROCESSING` state: a close made for a request marks that request `DONE` inside the close's own transaction, so the close and its request can never disagree. A lot closed some other way (a `SELL` fill earlier in the same tick) leaves its request pending until the close-request step marks it `FAILED` ("position is not open").
- **Migration** creates the new tables, clears the existing account-level rows (they have no owner; candidate trades are shared and kept), adds `user_id` and swaps constraints. A migration cannot read config, so an **account bootstrap** step on bot startup seeds the operator's account, limits, subscriptions and encrypted KuCoin keys from the current config values when a bootstrap user Id is configured, and never changes an account that already exists.
- trading_bot remains the only owner of migrations for the trading database.

### trading_bot changes

- Each evaluation reads that user's account and limits, so a settings change applies from the next evaluation.
- **Candidate trade finding** is unchanged and market level; the symbol and timeframe list becomes the union of active subscriptions instead of config. A subscription is active while its user has trading enabled.
- **Risk evaluation** takes a candidate trade and a user. It reads that user's limits and starting cash, and every portfolio read (open lots, pending BUY exposure, cash ledger, pending SELL symbols, daily PnL, recent outcomes, existing decision) is filtered by user. The serialising advisory lock is keyed per user, so users never block each other while one user's evaluations still serialise. The limits used are recorded in the risk context.
- **Risk sweep** is the only path to evaluation: straight after finding, it evaluates every (candidate trade, user) pair that has no decision, limited to fresh candidates, to subscriptions that existed when the candidate was created, and to users with trading enabled and risk limits set.
- **Order creation** works per approved decision, carries the user onto the order, skips users with trading disabled, and sizes SELLs from that user's open lots only.
- **Order fill** carries the order's user onto fills, lots and outcomes. A SELL fill closes only that user's open lots on the symbol. This is the most important correctness change.
- **Order close** checks that the order belongs to the requesting user and treats a mismatch as not found.
- **Close request processing** is a new tick step: run order close for each pending request (which records `DONE` with net PnL in the same transaction), record `FAILED` with a readable reason when the lot is not the user's or already closed, and leave it pending on any other error so the next tick retries it.
- **Position marking** is unchanged and market level.
- **Portfolio sync** runs per user with credentials, decrypting them and building a KuCoin client per user; one user's failure is logged and recorded without stopping others.
- Trading disabled means no new decisions and no new orders; open orders still fill and close requests are still honoured.
- **Approvals expire.** An approved decision not ordered within the candidate age limit (for example because the user paused trading) is never ordered and stops reserving cash and a position slot, so resuming never trades a stale signal.
- The bot's HTTP server and its port setting are removed. Symbols, timeframes, risk limits and starting cash in config become migration seed values only and are removed after one release.

### Shared code for trading_api

- Go's internal-package rule prevents trading_api importing the bot's internals. A small public surface is added to the trading_bot module: risk limits with their validation and defaults, the pure cash ledger and snapshot arithmetic (so the dashboard computes equity and cash with the gate's own code), the embedded migrations (for trading_api tests), and credential encryption (AES-256-GCM with a key version).
- Database access, handlers and the KuCoin client stay internal to the bot.

### trading_api service

- A new Go module in the workspace, mirroring the auth service layout. Handlers follow the existing `Command` / `Result` / `Handle` pattern, and every command carries the user Id taken from the token, never from the request.
- **Huma v2** on the standard library router provides the controller layer from slice 2.1 (slice 2 uses plain `net/http`): typed request and response structs, validation from struct tags, and an OpenAPI spec generated from code. Rules spanning several fields use the shared risk limits validation inside handlers.
- trading_api has its own sqlc queries generated against the bot's schema.
- It connects with a dedicated Postgres role: read on all trading tables, write only on the settings tables and insert on close requests.
- Not published on any host port. The web app's nginx proxies `/trading-api/` to it over the Docker network, stripping the prefix; the Vite dev server proxies the same prefix locally. `/trading/...` stays free for UI pages. trading_api logs the forwarded client IP and request Id, trusted because nginx is the only route in.
- Adds one service to the Postgres connection budget (7 services at 25 connections, within `max_connections` 200 less headroom).

### Authentication

- The .NET WebAPI is the only token issuer and owns refresh. trading_api only validates.
- The token is read from the `accessToken` cookie only, matching the WebAPI's bearer setup.
- Validation: HS256 only (any other algorithm, including `none`, is rejected); signature with the WebAPI's access token secret; issuer and audience equal to the WebAPI's configured values; expiry checked with a 5 minute clock skew, matching .NET's default; a non-empty `id` claim. trading_api's config carries the same secret, issuer and audience values.
- Claims used: `id` as user Id; `type` where `NEED_ACTIVATE` (unconfirmed email) is rejected with 403 and "email not confirmed". Other claims (`emailCus`, `firstName`, `lastName`, `emailConfirmed`, `rte`) are not needed.
- No revocation list and no Redis: a valid token is trusted until it expires, exactly as the WebAPI trusts it. Token lifetimes are the WebAPI's concern and are unchanged.
- Missing, invalid or expired tokens return 401. The frontend's existing 401 handler refreshes through the WebAPI and retries.
- **CSRF**: because production cookies are `SameSite=None`, every non-safe request must have a JSON content type and either an `Origin` equal to the configured web app origin or `Sec-Fetch-Site: same-origin`; otherwise 403. trading_api sends no CORS headers.

### API contract

All routes are under `/trading-api/`, require a valid token, and are scoped to the caller. Another user's resource returns 404.

| Method and path | Purpose |
|---|---|
| `POST /account` | Create trading account (starting cash, default limits); 409 if it exists |
| `GET /settings/account`, `PATCH /settings/account` | Read account; toggle trading enabled only |
| `GET /settings/risk-limits`, `PUT /settings/risk-limits` | Read and replace risk limits |
| `GET /settings/subscriptions`, `PUT /settings/subscriptions` | Read and replace subscriptions (symbols from a configured allow-list, timeframes the bot supports) |
| `GET`, `PUT`, `DELETE /settings/exchange-credentials` | Status only on read; write-only secrets |
| `GET /portfolio/summary` | Equity, cash, exposure, realised, unrealised and daily PnL, open positions, pending BUYs, win rate, consecutive losses, trading enabled |
| `GET /positions?status=open\|closed` | Lots with signal context and any pending close request |
| `POST /positions/{id}/close` | 202 with request Id; existing pending request returned; 409 if already closed |
| `GET /close-requests/{id}` | Status, net PnL, error, timestamps |
| `GET /trades?symbol=&from=&to=` | Trade outcomes |
| `GET /orders?status=` | Paper orders |
| `GET /signals?symbol=&timeframe=&decision=` | Shared signals for the caller's subscriptions with the caller's decision |
| `GET /signals/{id}/timeline` | Full journal for one signal and the caller |
| `GET /health` | Liveness and database ping |

- Every endpoint except account creation and health returns 404 "account not set up" until the account exists.
- Lists use keyset pagination on (created at, Id) with an opaque cursor, default 50 and maximum 200 rows, returning the next cursor or null.
- **Errors** follow the .NET WebAPI contract: body `{"message": "..."}` only. Huma's default problem-details errors are replaced. Validation failures are flattened to one plain sentence. Unexpected errors return "Internal Server Error".
- The OpenAPI spec and Huma's docs page are served only outside production.

### Frontend contract

- A small command in trading_api builds the routes without a database and writes an OpenAPI 3.0.3 spec (NSwag's 3.1 support is unreliable), which is committed.
- A second NSwag configuration in the web app reads that file with the same Axios template and settings as the existing client, base URL `/trading-api`, producing a generated client that is never edited by hand, with its own npm script.
- The generated clients are constructed with the shared axios instance, so the existing 401 refresh logic applies.
- UI pages may use `/trading/...` routes.

### Rollout

Ship the vertical slices below in order. Slice 1 runs for a day with only the operator's account, and its decisions are compared with the single-user behaviour, before slice 2 starts. A second user is onboarded only after slice 8, once isolation tests pass and both services run cleanly together.

## Vertical Slices

Each slice cuts through every layer it needs (schema, bot, shared code, trading_api, contract, proxy) and ends with behaviour that can be shown working at a test seam. Public shared code is extracted in the slice that first needs it, not up front. From slice 2.1 on, every trading_api slice extends the committed OpenAPI spec and regenerates the TypeScript client.

### Slice 1: Multi-user trading engine (trading_bot)

- **Status:** implemented, not yet deployed.
- **Stories:** 16, 22, 24, 25, 31, 56 to 62, 66.
- **Includes:** the data model changes and migration; per-user evaluation, sweep, order creation, fill, close and position marking; close request processing; approval expiry; per-user balance sync with encrypted credentials; account bootstrap; removal of the bot's HTTP server.
- **Done when:** the pipeline integration test proves two users are isolated, and the bot runs in production with the operator's bootstrapped account (bootstrap user Id and credentials key configured).
- **Blocked by:** nothing.

### Slice 2: trading_api skeleton with authentication

- **Status:** implemented, not yet deployed.
- **Stories:** 1 to 5, 54, 55, 63 to 65, 67, 73.
- **Includes:**
  - the new module, config, logging and health endpoint, on plain `net/http` (no Huma, no docs page);
  - access token validation and the `NEED_ACTIVATE` rejection;
  - the `{"message"}` error contract;
  - the dedicated Postgres role, read-only for now;
  - the nginx and Vite proxies, the Docker service and the connection budget update;
  - the .NET token fixtures.
  - The first account-scoped route, `GET /settings/account`, returns 404 "account not set up" until slice 3 creates accounts, and the bootstrapped operator's account once it exists.
  - **Shared code:** trading_api tests reuse the bot's test helper (migrated Postgres, truncation and seeding) rather than a separate public migrations package; the module and Docker build already depend on trading_bot for its schema.
- **Done when:** HTTP tests cover 401, 403 and the token edge cases, and accept the .NET fixture token. The operator can read their account through the web app's origin (`/trading-api/settings/account`). No Huma, docs page, OpenAPI file or generated client yet; that is slice 2.1.
- **Blocked by:** slice 1.

### Slice 2.1: Huma, OpenAPI contract and generated client

- **Status:** not started.
- **Stories:** 68 to 72.
- **Includes:**
  - the controllers and `RequireUser` moved from plain `net/http` onto Huma, keeping the `{"message"}` error body and every slice 2 HTTP test green unchanged;
  - the docs page and OpenAPI spec served only outside production, with a test that they are not served in production;
  - a command that builds the routes without a database and writes the OpenAPI 3.0.3 spec, which is committed;
  - a drift test that fails when the committed spec differs from the code;
  - a second NSwag configuration and npm script in the web app, producing the trading_api TypeScript client;
  - the client constructed with the shared axios instance, so the existing 401 refresh applies, and exported from the store.
- **Done when:** the drift test passes, the generated client is committed, the web app type checks, and a call to `GET /settings/account` through the generated client returns the operator's account (or 404 "account not set up").
- **Blocked by:** slice 2.

### Slice 3: Create an account and pause trading

- **Stories:** 7 to 12, 23, 26.
- **Includes:**
  - `POST /account` and `PATCH /settings/account`;
  - the CSRF check, which arrives with this first mutating route;
  - write grants on the trading account and risk limits tables.
  - **Shared code:** risk limits defaults.
- **Done when:**
  - HTTP tests cover account creation with default limits, the 409 on a second create, and the trading toggle;
  - the CSRF rejections are covered;
  - the pipeline test shows a paused account takes no new trades.
- **Blocked by:** slice 2.1.

### Slice 4: Risk limits

- **Stories:** 18 to 22.
- **Includes:** `GET` and `PUT /settings/risk-limits`, with flattened validation messages.
  - **Shared code:** risk limits validation.
- **Done when:** HTTP tests cover the read, a valid replace and each invalid case. The next evaluation records the new limits in its risk context.
- **Blocked by:** slice 3.

### Slice 5: Subscriptions

- **Stories:** 13 to 17.
- **Includes:** `GET` and `PUT /settings/subscriptions`; the symbol allow-list and supported timeframes; write grant on the subscriptions table.
- **Done when:** HTTP tests cover replace, unknown symbol and unsupported timeframe. The bot scans the new market on its next tick and does not evaluate signals created before the subscription.
- **Blocked by:** slice 3, and open decision 1.

### Slice 6: Portfolio summary

- **Stories:** 32, 33.
- **Includes:** `GET /portfolio/summary`.
  - **Shared code:** the cash ledger and snapshot arithmetic, used by both the gate and the summary.
- **Done when:** HTTP tests show the summary's cash and equity equal the gate's figures for seeded lots, pending BUYs and outcomes.
- **Blocked by:** slice 2.1.

### Slice 7: Positions

- **Stories:** 34, 35, 36, 47.
- **Includes:** `GET /positions?status=open|closed` with signal context; the keyset pagination used by every later list.
- **Done when:** HTTP tests cover both statuses, another user's lots staying hidden, and paging with no skipped or repeated rows.
- **Blocked by:** slice 2.1.

### Slice 8: Close a position

- **Stories:** 6, 37 to 43.
- **Includes:** `POST /positions/{id}/close` (202 with request Id, existing pending request returned, 409 if closed); `GET /close-requests/{id}`; the pending-request flag on open lots; insert grant on close requests.
- **Done when:**
  - HTTP tests cover the 202 flow, idempotent repeat clicks, 409 and another user's lot (404);
  - the pipeline test shows the bot completing an API-made request.
- **Blocked by:** slice 7.

### Slice 9: Trades and orders

- **Stories:** 44, 45, 46.
- **Includes:** `GET /trades` with symbol and date filters; `GET /orders` by status.
- **Done when:** HTTP tests cover the filters, pagination and per-user scoping.
- **Blocked by:** slice 7.

### Slice 10: Signals and timeline

- **Stories:** 48 to 53.
- **Includes:** `GET /signals` filtered by symbol, timeframe and decision, limited to the caller's subscriptions; `GET /signals/{id}/timeline`, with missing stages empty.
- **Done when:** HTTP tests cover a full and a partial timeline, the decision filter, and unsubscribed markets hidden.
- **Blocked by:** slices 5 and 7.

### Slice 11: Exchange credentials

- **Stories:** 27 to 30.
- **Includes:**
  - `GET`, `PUT` and `DELETE /settings/exchange-credentials`: secrets are write-only, and a read returns status only;
  - the encryption key added to trading_api's config;
  - write grant on the credentials table.
- **Done when:** HTTP tests show secrets are never returned, and that a status read reports last used and last error. Balance sync picks up API-stored credentials on the next tick.
- **Blocked by:** slice 3, and open decision 2.

### Slice 12: Remove config seed values

- **Stories:** none new.
- **Includes:** removing symbols, timeframes, risk limits, starting cash and the bootstrap user Id from the bot's config, one release after slice 3.
- **Done when:** the bot starts with no trading settings in config and trades only from the settings tables.
- **Blocked by:** slices 3, 4 and 5 in production for one release.

## Testing Decisions

- **Good tests** exercise external behaviour at the highest seam: HTTP requests and responses for trading_api, and database state after pipeline ticks for trading_bot. They do not assert on handler internals, SQL text or call order, so they survive refactoring. Each test seeds its own users and rows.
- **Seam 1: trading_api over HTTP.** Requests go through the full stack (CSRF, auth, controllers, handlers) against real Postgres in a testcontainer, migrated with the bot's embedded migrations and truncated per test. Every endpoint is covered for:
  - unauthenticated (401), unconfirmed email (403), and another user's resource (404);
  - the happy path and response shape;
  - `{"message"}` error bodies, including flattened validation messages;
  - CSRF: wrong content type, foreign `Origin`, and same-origin acceptance on mutating routes;
  - pagination with no skipped or repeated rows across pages;
  - close request idempotency and the 202 flow;
  - portfolio summary figures matching the gate's arithmetic for seeded lots, pending BUYs and outcomes.
  - Token validation edge cases with Go-minted tokens: expired, wrong secret, `none` algorithm, empty `id`, wrong issuer or audience.
- **Cross-language token fixtures.** A .NET unit test uses the real token generator with a fixed test secret, issuer and audience to write a confirmed-user token and an unconfirmed-user token as fixtures. The Go HTTP tests send those fixtures with an injected clock set inside their validity window, proving that `id` is read and `NEED_ACTIVATE` is rejected.
- **Seam 2: trading_bot pipeline integration.** The existing end-to-end pipeline test is extended to two users subscribed to overlapping markets with different limits. It asserts that their decisions diverge according to their limits, that one user's SELL closes only their own lots, that one user's open lots do not count against the other's slots or cash, that trading disabled stops new decisions and orders but still fills open orders and honours close requests, and that a pending close request is processed on the next tick.
- **Existing bot handler tests** (real Postgres via the shared test helper and `Seed*` helpers) are updated to seed a user and pass a user Id. Seed helpers gain a user parameter, and a trading account seed helper is added. No new seam is introduced.
- **Shared code** (risk limits validation, ledger arithmetic, credential encryption round trip, wrong key, tampered ciphertext) gets plain unit tests.
- **Spec drift check** (from slice 2.1): regenerate the OpenAPI spec and fail if it differs from the committed file.
- **Prior art**: the auth service's controller tests (testcontainers, full HTTP stack), the bot's handler tests using the shared Postgres helper, and the bot's pipeline integration test.

## Out of Scope

- Real-money order execution. Trading stays paper only; credentials are used for balance journalling.
- Changes to the Go auth service, its tokens or its user store.
- A revocation list or Redis for trading_api, and any change to the WebAPI's token lifetimes.
- Issuing or refreshing tokens in trading_api.
- The trading UI pages themselves (only the client generation and proxy wiring are included).
- Resetting a paper account or changing starting cash after creation.
- Admin or cross-user reporting.
- Observability endpoints that need new bot data: run heartbeat, bot status, per-tick equity history, performance breakdowns and real exchange balances. These follow in a later spec.
- Delivering close requests through RabbitMQ.

## Further Notes

- Moving the API out of the bot keeps HTTP out of trading_bot, but multi-user support itself has to live in the bot. The bot schema change should land before any API work, so the API is built on the final schema.
- A close request waits up to one poll interval (300 seconds by default). This is acceptable for paper trading; if it is not, close requests can move to RabbitMQ without changing the API contract.
- Open decisions:
  1. The symbol allow-list for subscriptions, and whether to cap subscriptions per user to bound KuCoin request volume.
  2. Whether trading_api should be unable to decrypt credentials it stores (public-key encryption with the private key held only by the bot). The key version allows this later without a data migration.
- After this spec, update the trading_bot CLAUDE.md (handler registry, pipeline tick, paper trading model, feature map) to describe multi-user behaviour. The earlier trading_api implementation plan is superseded by this spec where they disagree, notably on authentication.
