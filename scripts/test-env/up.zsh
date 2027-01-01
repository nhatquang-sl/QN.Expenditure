#!/bin/zsh
# Starts the local stack from credentials/qex/docker-compose.local.yml (WebAPI and UI from this checkout,
# RabbitMQ, and a throwaway SQL Server), then migrates the test databases and adds a test user and sample data.
# Safe to run again, including after starting the stack by hand. See README.md in this folder.
set -euo pipefail

ROOT=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
HERE="$ROOT/scripts/test-env"
GEN="$HERE/.generated"
QEX="$ROOT/credentials/qex"
API_HTTP=http://localhost:54321

log() { print -P "%F{cyan}[test-env]%f $*"; }
fail() { print -P "%F{red}[test-env] $*%f" >&2; exit 1; }

compose() {
  docker compose --project-directory "$QEX" -f "$QEX/docker-compose.yml" -f "$QEX/docker-compose.local.yml" "$@"
}

sql() {
  # Runs sqlcmd inside the test container. Extra arguments are passed through.
  docker exec -e SQLCMDPASSWORD="$MSSQL_SA_PASSWORD" qex-test-mssql \
    /opt/mssql-tools18/bin/sqlcmd -C -I -b -S localhost -U sa "$@"
}

# --- Preflight -------------------------------------------------------------------------------
[[ -f "$QEX/.env" ]] || fail "Missing $QEX/.env (the credentials submodule must be checked out)."
docker info >/dev/null 2>&1 || fail "Docker is not running."
command -v dotnet >/dev/null || fail "dotnet SDK not found."
dotnet ef --version >/dev/null 2>&1 || fail "dotnet-ef not found. Install it with: dotnet tool install --global dotnet-ef"
command -v node >/dev/null || fail "node not found."

# --- Local-only credentials (must match docker-compose.local.yml) -----------------------------
export MSSQL_SA_PASSWORD="${MSSQL_SA_PASSWORD:-QexLocal!Test1}"
TEST_USER_EMAIL=tester@qex.test
TEST_USER_PASSWORD='Tester!Local1'
mkdir -p "$GEN"

# --- Database ---------------------------------------------------------------------------------
log "Starting the test SQL Server"
compose up -d qex-test-mssql > "$GEN/compose.log" 2>&1 || { grep -v level=warning "$GEN/compose.log" | tail -20; fail "Could not start the test SQL Server."; }
for i in {1..60}; do
  [[ "$(docker inspect -f '{{.State.Health.Status}}' qex-test-mssql 2>/dev/null)" == healthy ]] && break
  (( i == 60 )) && fail "SQL Server did not become healthy. Check: docker logs qex-test-mssql"
  sleep 5
done
sql -Q "SELECT 1" -o /dev/null || fail "Cannot log in to the test SQL Server. If the volume was created with another password, run: down.zsh --purge"

log "Generating migration scripts (offline, no database connection)"
for entry in "Cex/Cex.Infrastructure/Cex.Infrastructure.csproj:CexDbContext:cex" \
             "Auth/Auth.Infrastructure/Auth.Infrastructure.csproj:AuthDbContext:auth"; do
  IFS=: read -r proj ctx name <<< "$entry"
  dotnet ef migrations script --idempotent --no-color \
    -p "$ROOT/src/$proj" -s "$ROOT/src/$proj" -c "$ctx" -o "$GEN/$name.sql" > "$GEN/ef-$name.log" 2>&1 \
    || { grep -iE "error" "$GEN/ef-$name.log" | head -10; fail "Could not generate migration scripts for $ctx."; }
done

# The idempotent script puts an ALTER TABLE ADD and a raw UPDATE that uses the new column in one batch,
# which SQL Server rejects at compile time. Start a new batch before every IF block whose body is a raw UPDATE.
node -e '
  const fs = require("fs");
  for (const f of process.argv.slice(1)) {
    const lines = fs.readFileSync(f, "utf8").split("\n"), out = [];
    lines.forEach((l, i) => {
      if (l.startsWith("IF NOT EXISTS (") && /BEGIN\s*\n\s*\n\s*UPDATE /.test(lines.slice(i, i + 8).join("\n"))) out.push("GO");
      out.push(l);
    });
    fs.writeFileSync(f, out.join("\n"));
  }' "$GEN/cex.sql" "$GEN/auth.sql"

log "Applying migrations to QexCexTest and QexAuthTest"
for entry in QexCexTest:cex QexAuthTest:auth; do
  IFS=: read -r db name <<< "$entry"
  sql -Q "IF DB_ID('$db') IS NULL CREATE DATABASE [$db]" -o /dev/null
  docker cp "$GEN/$name.sql" "qex-test-mssql:/tmp/$name.sql"
  sql -d "$db" -i "/tmp/$name.sql" -o "/tmp/$name.out" || { docker exec qex-test-mssql grep -m5 '^Msg' "/tmp/$name.out"; fail "Migrations failed for $db."; }
done

# --- API and UI -------------------------------------------------------------------------------
log "Building and starting the WebAPI and UI from this checkout"
compose up -d --build qex.ui > "$GEN/compose.log" 2>&1 || { grep -v level=warning "$GEN/compose.log" | tail -30; fail "Could not build or start the WebAPI and UI."; }
for i in {1..60}; do
  [[ "$(curl -s -o /dev/null -w '%{http_code}' "$API_HTTP/swagger/index.html")" == 200 ]] && break
  (( i == 60 )) && fail "WebAPI did not start. Check: docker logs qex-qex.api-1"
  sleep 2
done

# --- Isolation check: never continue unless the API is using the test databases ---------------
log "Checking the WebAPI is connected to the test databases"
curl -s -o /dev/null -X POST "$API_HTTP/api/auth/login" -H 'Content-Type: application/json' \
  -d '{"email":"isolation-probe@qex.test","password":"Probe1!probe"}'
sleep 1
sessions=$(sql -h -1 -W -Q "SET NOCOUNT ON; SELECT COUNT(*) FROM sys.dm_exec_sessions WHERE is_user_process = 1 AND DB_NAME(database_id) = 'QexAuthTest' AND program_name LIKE 'EFCore%'")
if [[ "${sessions//[[:space:]]/}" == 0 ]]; then
  compose stop qex.api qex.ui >/dev/null 2>&1 || true
  fail "The WebAPI did not query the test database. It was stopped, in case it is using the real one."
fi

# --- Test user and sample data ----------------------------------------------------------------
log "Creating the test user"
code=$(curl -s -o /dev/null -w '%{http_code}' -X POST "$API_HTTP/api/auth/register" -H 'Content-Type: application/json' \
  -d "{\"firstName\":\"Test\",\"lastName\":\"User\",\"email\":\"$TEST_USER_EMAIL\",\"password\":\"$TEST_USER_PASSWORD\",\"confirmPassword\":\"$TEST_USER_PASSWORD\"}")
[[ "$code" == 200 || "$code" == 409 ]] || fail "Registering the test user returned HTTP $code."
sql -d QexAuthTest -Q "UPDATE Users SET EmailConfirmed = 1 WHERE Email = '$TEST_USER_EMAIL'" -o /dev/null

log "Seeding sample data"
docker cp "$HERE/seed.sql" qex-test-mssql:/tmp/seed.sql
sql -v TEST_USER_EMAIL="$TEST_USER_EMAIL" -i /tmp/seed.sql

code=$(curl -s -o /dev/null -w '%{http_code}' -X POST "$API_HTTP/api/auth/login" -H 'Content-Type: application/json' \
  -d "{\"email\":\"$TEST_USER_EMAIL\",\"password\":\"$TEST_USER_PASSWORD\"}")
[[ "$code" == 200 ]] || fail "Test user login returned HTTP $code."

cat <<EOF

Test system is up.
  WebAPI (HTTP)   $API_HTTP            (HTTPS: https://localhost:54322)
  UI image        https://localhost:8443       (self-signed certificate)
  SQL Server      localhost,14333              databases QexCexTest, QexAuthTest
  Test user       $TEST_USER_EMAIL / $TEST_USER_PASSWORD

For browser testing, run this checkout's dev server against the test API:
  cd src/WebUI.React && nvm use && VITE_API_ENDPOINT=$API_HTTP npx vite --port 5174 --strictPort
then open http://localhost:5174.

Stop with scripts/test-env/down.zsh (add --purge to delete the test data).
EOF
