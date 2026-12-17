#!/bin/sh
set -eu
cd "$(dirname "$0")"
export COMPOSE_PROJECT_NAME="filescan-smoke-$$"
cleanup() { docker compose down --volumes --remove-orphans --rmi local; }
trap cleanup EXIT
docker compose build fixtures
docker compose run --rm --no-deps fixtures
docker compose up --wait server
docker compose run --rm --no-deps check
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
