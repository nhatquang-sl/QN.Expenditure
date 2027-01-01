#!/bin/zsh
# Stops the local stack. With --purge, also deletes the test database volume and generated scripts.
set -euo pipefail

ROOT=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
QEX="$ROOT/credentials/qex"

docker compose --project-directory "$QEX" -f "$QEX/docker-compose.yml" -f "$QEX/docker-compose.local.yml" \
  --profile trading down 2>&1 | grep -v 'level=warning' || true

if [[ "${1:-}" == --purge ]]; then
  docker volume rm qex_qex-test-mssql >/dev/null 2>&1 || true
  rm -rf "$ROOT/scripts/test-env/.generated"
  print "Local stack stopped. Test database deleted."
else
  print "Local stack stopped. Test data kept; run with --purge to delete it."
fi
