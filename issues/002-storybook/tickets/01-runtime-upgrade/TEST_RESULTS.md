# Test results: ticket 01, runtime upgrade

**Plan:** `TEST_PLAN.md`
**Branch:** `feature/storybook-01-runtime-upgrade`
**Run by:** Claude (agent), 1 January 2027
**Result:** all 13 rows pass. No regressions found.

## Test environment

The run used the local compose stack (`credentials/qex/docker-compose.yml` plus `docker-compose.local.yml`) with a test-only override kept outside the repo. The override made these changes:

- **Isolated database.** Added a local SQL Server container. The WebAPI's `AuthConnection` and `CexConnection` were pointed at fresh test databases through environment variables. Migrations were applied from EF scripts. Before testing, the run confirmed that the WebAPI's queries reached the test databases.
- **No real accounts or keys.** All data belongs to a seeded test user (`tester@qex.test`). Exchange keys are fake, and the seeded spot grid is paused.
- **Services started.** Only the WebAPI, UI, RabbitMQ and the test database ran. The Go services and the trading bot did not start.
- **How the browser connected.** The browser checks used this branch's Vite dev server (Node 24) over plain HTTP against the WebAPI, because Chrome does not trust the stack's self-signed certificates. The Docker image was checked separately (row 13).
- **Tools.** Chrome DevTools drove rows 1 to 3 and 6 to 12. That connection dropped during row 4, so rows 4 and 5 were finished in headless Chrome. Both were also run against `main`, with identical results.

## Results

| # | Area | Result | Evidence |
| --- | --- | --- | --- |
| 1 | Sidebar | Pass | All 9 menu links route to the right page with no error screen. The drawer collapses and expands (240px, 72px, 240px). |
| 2 | Table sorting (signals) | Pass | "Max Profit Hit" header: ascending, then descending, then cleared. Requests sent `sortBy=maxProfitHitAfterMinutes&sortOrder=asc`, then `desc`. Clearing returns to the default `createdAt desc` query, which is served from cache. |
| 3 | Sync settings | Pass | Columns show Symbol, Last Sync At (as a date picker) and Action. Adding SOLUSDT creates a row. Changing BTCUSDT's date sends `PUT` (200) and is saved in the test database. Sync sends `POST .../ETHUSDT/sync` (200), and the row and page stay stable. |
| 4 | Spot grid update | Pass | Changing Number of Grids from 5 to 4 recalculates the summary from 5 rows to 4, the same as `main`. Update sends `PUT /api/spotgrid/1` (200). |
| 5 | Charts | Pass | The signal chart dialog renders candles, volume, Bollinger bands and RSI. Zooming keeps both panels on the same time range. The live price label updates (1639.54, then 1643.19). The spot grid page renders both chart panels. Escape closes the dialog. Same as `main`. |
| 6 | Login failure | Pass | Snackbar: "Email or Password incorrect." |
| 7 | Register conflict | Pass | 409 response, snackbar: "Email 'tester@qex.test' is already taken." |
| 8 | Duplicate sync setting | Pass | 409 response, snackbar: "BTCUSDT already exists." No duplicate row. |
| 9 | Password rule | Pass | No special character: rejected with "Password must have at least one non alphanumeric character." With `[` (the escape that was removed): accepted, register returns 200. |
| 10 | Login history | Pass | The list loads with 2 sessions. |
| 11 | Other pages | Pass | Trade history (BTC-USDT) shows 20 rows, "1–20 of 25". Settings, signals, candle analytics, spot orders, spot grid list and create all load. |
| 12 | Console after login | Pass | No environment variable object. The only remaining `import.meta.env` use is the API endpoint constant. |
| 13 | Docker image | Pass | The Node 24 image runs under compose and serves the app over HTTPS (200), using this branch's bundle. |

No page errors (uncaught exceptions) were recorded in any run.

## Existing issues found (not caused by ticket 01)

These issues exist on `main` too. They are recorded here so they can become their own tickets.

1. **After registering, the user ends up back on login.** Register navigates to the activate-email page. That page needs a signed-in user, and register does not sign them in, so it redirects to `/login`.
2. **Sync settings add form does not reset** after a successful add.
3. **Debug logging in the console.** The register form logs its errors on every render. There are also `ConsecutiveSnackBars`, `LoginHistory` and `{ id }` logs.
4. **The local WebAPI uses the real SQL Server.** In the credentials config, `AuthConnection` and `CexConnection` point to the same server as `appsettings.Production.json`, and nothing overrides them for local runs. Running the local stack as-is reads and writes real data.
5. **Gaps in the local compose setup:**
   - `docker-compose.local.yml` gives `go-trading-bot` and `go-trading-api` no image or build, so the project fails validation.
   - The base file bind-mounts single credential files that do not exist locally (Docker has created empty directories in their place).
   - Host ports 5001 and 5672 clash with other local software.
6. **The EF idempotent migration script fails on a fresh database.** Migration `AddSignalDurationColumns` runs raw `UPDATE` statements that use columns added earlier in the same batch, so SQL Server rejects the batch. The test run worked around it by adding a batch separator.
7. **21 npm audit vulnerabilities** (3 critical). These were already there; ticket 01 reduced them from 24.

## Not covered

- The entrypoint's runtime substitution of `VITE_API_ENDPOINT` was not exercised in this run, because the test override set the endpoint at build time. The placeholder was confirmed in the bundle of a plain image build earlier in ticket 01.
- Pages were tested over HTTP through the dev server, not through the image's HTTPS origin, because Chrome does not trust the self-signed certificate.
