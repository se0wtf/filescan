#!/bin/sh
set -eu
cd "$(dirname "$0")"
export COMPOSE_PROJECT_NAME="filescan-smoke-$$"
cleanup() { docker compose down --volumes --remove-orphans --rmi local; }
trap cleanup EXIT
docker compose build fixtures
docker compose run --rm --no-deps check s3-audit -test.v -test.timeout=60s
docker compose run --rm --no-deps fixtures
source_manifest() {
  docker compose run --rm --no-deps -T check sh /tests/fixtures.sh manifest
}
before=$(source_manifest)
docker compose up --wait server
docker compose run --rm --no-deps check
# Pipe the disposable instance's generated credential without logging it.
client_ids=$(docker compose exec -T server cat /state/filescan.db.token |
  docker compose run --rm --no-deps -T check sh -ec '
    export XDG_CONFIG_HOME=/tmp/config XDG_DATA_HOME=/tmp/data
    filescan benchmark /fixtures/a | grep -q "3 files"
    test ! -e /tmp/data/filescan/filescan.db
    read -r FILESCAN_INGEST_TOKEN
    export FILESCAN_INGEST_TOKEN
    filescan connect http://server:8080
    unset FILESCAN_INGEST_TOKEN
    filescan scan /fixtures/a --type external --offline --quiet >/tmp/offline
    filescan scan /fixtures/b --type external --quiet >/tmp/batch
    test "$(grep -c accepted_at /tmp/batch)" -eq 2
    for drive in a b; do
      filescan scan "/fixtures/$drive" --type external --mode full --quiet >"/tmp/$drive"
      test "$(grep -c accepted_at "/tmp/$drive")" -eq 1
    done
    filescan status >/tmp/status
    grep -q accepted_at /tmp/status
    if grep -q pending /tmp/status; then exit 1; fi
    sh /tests/fixtures.sh verify >&2
    echo "Verified authenticated offline catch-up across two read-only drives" >&2
    head -1 /tmp/a
    head -1 /tmp/b
  ' | sed -n 's/.*"scan_id":"\([^"]*\)".*/\1/p')
printf '%s\n' "$client_ids" | docker compose exec -T server sh /tests/compare.sh
# Reach the isolated Linux bridge without publishing a host port.
browser_proof() {
  ip=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$(docker compose ps -q server)")
  test -n "$ip"
  (cd ../../web && FILESCAN_SMOKE_URL="http://$ip:8080" FILESCAN_STAGE="$1" npx playwright test docker.spec.ts --project desktop --output="test-results/docker-$1")
}
browser_proof initial
docker compose exec -T server sh -ec '
  grep -q " /fixtures/nas ro," /proc/self/mountinfo
  test ! -e /fixtures/a/docs/toto.txt
  test ! -e /fixtures/b/docs/gone.txt
  test -s /state/filescan.db.token
  filescan backup /state/backup.db --database /state/filescan.db --roots /fixtures/nas
  test -s /state/backup.db
'
docker compose stop server
docker compose run --rm --no-deps server filescan restore /state/backup.db --database /state/filescan.db --roots /fixtures/nas
docker compose up --wait server
docker compose run --rm --no-deps check
browser_proof restored
after=$(source_manifest)
test "$before" = "$after"
echo "Verified source names, types, permissions, ownership, sizes, mtimes, link targets and SHA-256 after restart"
