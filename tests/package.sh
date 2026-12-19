#!/bin/sh
# Use only generated test data and an isolated, unpublished Compose network.
set -eu
top=$PWD
tmp=$(mktemp -d "$top/bin/packaged.XXXXXXXX")
export COMPOSE_PROJECT_NAME="filescan-install-$$" FILESCAN_SOURCE="$tmp/source"
arch=amd64
if [ "$(uname -m)" = aarch64 ]; then arch=arm64; fi
mkdir "$tmp/app" "$FILESCAN_SOURCE"
chmod 755 "$tmp" "$FILESCAN_SOURCE"
printf 'contents\n' >"$FILESCAN_SOURCE/test.txt"
chmod 644 "$FILESCAN_SOURCE/test.txt"
cd "$tmp/app"
tar -xzf "$top/bin/filescan-linux-$arch.tar.gz"
./filescan version
cat >compose.override.yaml <<'YAML'
services:
  filescan:
    ports: !reset []
networks:
  default:
    internal: true
YAML
cleanup() {
  docker compose down --volumes --rmi local
  rm -rf "$tmp"
}
trap cleanup EXIT
docker compose up --wait --build
docker compose logs --no-log-prefix filescan | grep -q /state/filescan.db.token
run() { docker compose exec -T filescan "$@"; }
run sh -ec '
  test "$(id -u)" -eq 65532
  grep -q " /source ro," /proc/self/mountinfo
  test -s /state/filescan.db.token
  filescan scan /source --offline --quiet >/state/status
  grep -q "\"files\":1" /state/status
  filescan backup /state/backup.db
'
check() {
  run wget -qO- 'http://127.0.0.1:8080/api/v1/search?q=test.txt' | grep -q '"path":"test.txt"'
}
check
docker compose up --force-recreate --wait
check
docker compose cp filescan:/state/backup.db "$tmp/backup.db"
# Simulate complete loss of the isolated test volume and recover using the
# exported backup, without relying on the original token or container.
docker compose down --volumes
docker compose run --rm --no-deps -T --entrypoint sh filescan -ec \
  'umask 077; cat > /state/recovered.db' < "$tmp/backup.db"
docker compose run --rm --no-deps filescan restore /state/recovered.db
docker compose up --wait
check
echo 'Verified packaged Compose install, recreation and recovery'
