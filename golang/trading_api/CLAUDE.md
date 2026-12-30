# Claude Code Instructions for trading_api

trading_api is the HTTP API over the trading data the bot writes. The spec is `golang/issues/Multi-user Trading and Trading API.md`.

## Architecture

### System context

trading_api owns no data and issues no tokens. trading_bot owns the schema and does every write; the .NET WebAPI signs the login token; trading_api reads the journal for one user at a time.

```
                     login (.NET WebAPI)
  Browser  ───────────────────────────────▶  sets accessToken cookie
  (React)                                    HS256, shared Jwt config
     │
     │ GET /trading-api/...  (cookie sent automatically)
     ▼
  nginx (WebUI.React)
     • strips /trading-api prefix
     • sets X-Real-IP, X-Request-Id
     • blanks Authorization
     │
     ▼
  go-trading-api :8080 ──── SELECT only ────▶  Postgres "trading" DB
  (no published port)      as trading_api_login  ▲
                           (member of role       │ INSERT / UPDATE,
                            trading_api)         │ migrations
                                                 │
                                        go-trading-bot
                                   (owns the schema, migration 000005
                                    creates the read-only role)
```

### Request pipeline

Every request passes through the same stack, built once by `server.New`; `main.go` and the tests both call it, so tests exercise the production wiring.

```
  otelhttp                     cmd/main.go       tracing span
    └─ RequestLog              cmd/middleware    http_request log line (no cookies, headers, query)
         └─ http.ServeMux      cmd/server        routing ("GET /path" patterns); no docs or OpenAPI yet
              └─ RequireUser   cmd/middleware    per operation, every route except /health
              │                                  401 bad/missing cookie, 403 NEED_ACTIVATE,
              │                                  puts the token "id" in ctx
              └─ controller    cmd/controllers   Command{UserId: middleware.UserId(ctx)}
                   │                             maps handler errors to status codes
                   ▼
                 handler       internal/application/{feature}/{operation}
                   │                             app.Handler[Command, Result], no net/http
                   ▼
                 sqlc query    {feature}_{operation}.sql, generated against trading_bot's schema
                                                 every query filters by user_id

  Errors at any layer leave as {"message": "..."}; unexpected ones are logged
  and returned as a bare 500 via httpx.Unexpected.
```

### Why `cmd/server` exists

`package main` cannot be imported, so the stack lives in `cmd/server` and has two callers: `cmd/main.go` (with a real database) and `cmd/controller_tests` (with a test database, clock and logger). Slice 2.1 moves the controllers onto Huma and adds a third caller, the OpenAPI export, which builds it with no database. The security behaviour (error masking, cookie-only auth, safe logging) is part of that wiring, so it must not be duplicated by hand in tests.

## Layout

```
cmd/main.go            config, Postgres, HTTP server (no migrations: trading_bot owns the schema)
cmd/server             New(Deps) builds the whole HTTP stack
cmd/controllers        net/http handlers: map HTTP to handler Commands and errors to status codes
cmd/middleware         RequireUser (token validation), RequestLog (access log)
internal/application   handlers: {feature}/{operation}/handler.go + {feature}_{operation}.sql (sqlc; unique names, one generated file per slice)
internal/database      sqlc config; queries are generated against trading_bot's schema
```

Handlers follow the trading_bot anatomy (`Command`, `Result`, private `handler`, `NewHandler` returning `app.Handler[Command, Result]`). Every Command carries the user Id from `middleware.UserId(ctx)`, never from the request.

## Rules

- **Auth.** The .NET WebAPI issues tokens; trading_api only validates the `accessToken` cookie (never the Authorization header): HS256 only, issuer, audience, expiry with a 5 minute skew, non-empty `id`. `type = NEED_ACTIVATE` returns 403 "email not confirmed". Every route except `/health` is wrapped in `RequireUser`.
- **Errors** are `{"message": "..."}` only. Responses go through the shared `qn.expenditure/shared/httpx` helpers: `httpx.Ok(w, dto)`, `httpx.NotFound(w, "plain sentence")` and the other status helpers (or `httpx.Error(w, status, msg)`) for expected failures, and `httpx.Unexpected(ctx, w, logger, err)` for anything else; never write a raw error.
- **Logging** never includes tokens, cookies, headers or query strings. `RequestLog` records the request Id and client IP nginx sets.
- **Database role.** Production connects as a member of the `trading_api` role (trading_bot migration 000005): read-only. A write needs a grant in a trading_bot migration first.
- **Contract.** Plain `net/http` for now: no Huma, docs page, OpenAPI file or generated TypeScript client. Slice 2.1 moves the controllers to Huma and adds the Development-only docs, the export command, the drift test and the NSwag client.

## Tests

`cmd/controller_tests` sends requests through `server.New` against real Postgres from trading_bot's `testutil.Postgres(t)` (migrated, truncated per call; skipped without Docker), seeding with `testutil.Seed*`. Tokens are minted in `tokens_test.go`; `testdata/dotnet_*.jwt` come from the real .NET `JwtProvider` (`dotnet test --filter JwtProviderFixtureTests` in `src/Auth/Auth.Infrastructure.IntegrationTests` regenerates them).
