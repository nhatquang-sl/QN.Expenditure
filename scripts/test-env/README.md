# Local test environment

The local stack, `credentials/qex/docker-compose.yml` plus `docker-compose.local.yml`, runs the WebAPI and UI built from your checkout against their own throwaway SQL Server. The scripts in this folder prepare that database: migrations, a test user and sample data. Nothing in the local stack touches real data, so tests can create, change and delete anything.

The maintainer and agents use the same compose files. Start the stack by hand or with the script, whichever suits the task.

## Why the local stack has its own database

`credentials/appsettings.json` points `AuthConnection` and `CexConnection` at the same SQL Server as production. `docker-compose.local.yml` replaces both with a local database (`qex-test-mssql`), through environment variables that load after the JSON. `up.zsh` also checks that the WebAPI really queries the test database before it does anything else.

## Quick start

**With the script** (starts the stack if needed, then prepares the database):

```zsh
scripts/test-env/up.zsh              # first run builds images, about 5 to 10 minutes
scripts/test-env/down.zsh            # stop, keep the test data
scripts/test-env/down.zsh --purge    # stop and delete the test database
```

**By hand:**

```zsh
cd credentials/qex
docker compose -f docker-compose.yml -f docker-compose.local.yml up -d qex.ui   # WebAPI, UI, RabbitMQ, test SQL Server
```

On a fresh database, run `scripts/test-env/up.zsh` once afterwards to migrate it and add the test user and sample data. It is safe to run again at any time: it reapplies migrations, re-checks isolation and only seeds data that is missing.

**Other services:** `qex.ui` pulls in only what the frontend needs. Start others by name, for example `goauthapi`. The trading services only start with `--profile trading`.

## What `up.zsh` does

1. **Checks prerequisites:** Docker running, the `credentials` submodule present, `dotnet-ef` and `node` installed.
2. **Starts the test SQL Server** (`qex-test-mssql`, published only on `127.0.0.1:14333`).
3. **Creates and migrates** `QexCexTest` and `QexAuthTest`. It generates EF migration scripts offline (no database connection is opened), fixes one batching problem in them (see "Known issues"), and applies them.
4. **Builds and starts** the WebAPI and UI from your checkout, plus RabbitMQ. If they are already running and unchanged, this does nothing.
5. **Checks isolation.** It sends a login request, then confirms the WebAPI's query arrived at `QexAuthTest`. If it did not, it stops the WebAPI and fails.
6. **Creates the test user** through the real register endpoint, and marks its email as confirmed.
7. **Seeds sample data** (`seed.sql`): exchange settings with fake keys, sync settings, 25 trades, 30 signals, and one paused spot grid with steps.

## Addresses and local credentials

These credentials are for the local throwaway system only. Its ports are bound to `127.0.0.1`.

| What | Address | Credentials |
| --- | --- | --- |
| WebAPI over HTTP (use this for browser testing) | `http://localhost:54321` | |
| WebAPI over HTTPS | `https://localhost:54322` (self-signed certificate) | |
| UI Docker image | `https://localhost:8443` (self-signed certificate) | |
| SQL Server | `localhost,14333` | `sa` / `QexLocal!Test1` |
| Test user | | `tester@qex.test` / `Tester!Local1` |

To use a different SQL Server password, set `MSSQL_SA_PASSWORD` in your shell before the first start, and keep it set for later runs. The password is fixed when the database volume is created, so changing it later needs `down.zsh --purge`.

## Testing the frontend in a browser

Chrome does not trust the stack's self-signed certificates, so browser testing uses the frontend dev server over HTTP against the WebAPI's HTTP port. The code under test is the same as in the image.

```zsh
cd src/WebUI.React
nvm use
VITE_API_ENDPOINT=http://localhost:54321 npx vite --port 5174 --strictPort
```

Open `http://localhost:5174` and log in as the test user. The WebAPI allows this origin (CORS). Use port 5174, because another port will fail the CORS check.

To check the production image itself, use `https://localhost:8443` and accept the certificate warning, or use `curl -k`.

## Working with the data

The test databases are disposable, so tests may insert, update and delete freely.

```zsh
docker exec -e SQLCMDPASSWORD='QexLocal!Test1' qex-test-mssql \
  /opt/mssql-tools18/bin/sqlcmd -C -I -S localhost -U sa -d QexCexTest -Q "SELECT TOP 5 * FROM Signals"
```

- Add sample data for a new feature to `seed.sql`, so every run has it. Use fake values only, never real keys or account data.
- To start again from empty, run `down.zsh --purge` then `up.zsh`.

## Rules for agents

- For any frontend test that needs the WebAPI, use this environment. Never test against the real database, and never use the maintainer's real login.
- Inside this environment you may create, change and delete any data.
- Use fake exchange keys only. Keep seeded spot grids paused (status 4), so no bot logic acts on them.
- Do not start the trading profile for frontend tests.

## Known issues

Fixed in `docker-compose.local.yml`:
- The local WebAPI used the real SQL Server. It now uses `qex-test-mssql`.
- The file did not validate on its own: `go-trading-bot` and `go-trading-api` had no image or build. Both now build locally behind the `trading` profile.
- The base file bind-mounts single credential files that do not exist locally. The local file mounts the whole `credentials` folder instead.
- Host ports 5001 and 5672 are often taken on a Mac. The WebAPI now uses 54321 and 54322, and RabbitMQ is not published to the host.

Still open, worked around by `up.zsh`:
- **The EF idempotent migration script fails on a fresh database.** Migration `AddSignalDurationColumns` runs a raw `UPDATE` in the same batch as the `ALTER TABLE` that adds its columns. `up.zsh` adds a batch separator.
- **`sqlcmd` needs `-I`** (quoted identifiers on), or filtered index creation in the Auth migrations fails.

## Prerequisites

- Docker Desktop. SQL Server runs as `linux/amd64`, which works on Apple Silicon through emulation.
- The `credentials` submodule checked out, including `credentials/qex/.env`.
- .NET SDK with `dotnet-ef` (`dotnet tool install --global dotnet-ef`).
- Node (any version can run the script's helper; the frontend itself needs Node 24).
