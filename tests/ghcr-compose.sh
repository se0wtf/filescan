#!/usr/bin/env bash
# Exercise the pull-only example with an isolated local tag and generated files.
set -euo pipefail
tmp=$(mktemp -d "$PWD/bin/pull-test.XXXXXXXX")
project="filescan-pull-${tmp##*.}"
project=${project,,}
image="ghcr.io/se0wtf/filescan:$project"
cp compose.yaml "$tmp/"
cp .env.example "$tmp/.env"
mkdir "$tmp/source"
printf 'sample\n' > "$tmp/source/example.txt"
chmod 755 "$tmp" "$tmp/source"
chmod 644 "$tmp/source/example.txt"
arch=amd64
if [[ $(uname -m) == aarch64 ]]; then arch=arm64; fi
docker build --quiet -t "$image" "bin/$arch"
cd "$tmp"
unset FILESCAN_SOURCE FILESCAN_TAG FILESCAN_BIND FILESCAN_PORT FILESCAN_LOG_LEVEL FILESCAN_DATABASE FILESCAN_RETENTION FILESCAN_ROOTS FILESCAN_SCAN_DIR
compose() { docker compose -p "$project" -f compose.yaml "$@"; }
if compose config >/dev/null 2>&1; then echo 'missing source accepted'; exit 1; fi
export FILESCAN_SOURCE="$tmp/source"
compose config --format json | jq -e '.services.filescan |
  .image=="ghcr.io/se0wtf/filescan:latest" and (.build==null) and
  .ports[0].host_ip=="127.0.0.1" and .ports[0].published=="8080" and
  (.environment | keys == ["FILESCAN_DATABASE","FILESCAN_LISTEN","FILESCAN_LOG_LEVEL","FILESCAN_RETENTION","FILESCAN_ROOTS","FILESCAN_SCAN_DIR"])'
FILESCAN_TAG=v1.2.3 FILESCAN_PORT=9020 compose config --format json |
  jq -e '.services.filescan | .image=="ghcr.io/se0wtf/filescan:v1.2.3" and .ports[0].published=="9020"'
cat > isolated.yaml <<'YAML'
services:
  filescan:
    ports: !reset []
networks:
  default:
    internal: true
YAML
export FILESCAN_TAG="$project"
stack() { compose -f isolated.yaml "$@"; }
cleanup() {
  stack down --volumes
  docker image rm "$image"
  cd /
  rm -rf "$tmp"
}
trap cleanup EXIT
run() { stack exec -T filescan "$@"; }
settings() { run wget -qO- http://127.0.0.1:8080/api/v1/settings; }
stack up --wait --pull never
run sh -ec 'test "$(id -u)" = 65532; grep -q " /source ro," /proc/self/mountinfo; test -s /state/filescan.db.token'
settings | jq -e '.retention | .value==10 and .locked==false'
run filescan scan /source --offline --quiet | grep -q '"files":1'
export FILESCAN_RETENTION=7 FILESCAN_LOG_LEVEL=warn
stack up --force-recreate --wait --pull never
settings | jq -e '.retention | .value==7 and .locked==true'
run wget -qO- 'http://127.0.0.1:8080/api/v1/search?q=example' | grep -q '"path":"example.txt"'
test "$(ls -A source)" = example.txt
printf 'sample\n' | cmp - source/example.txt
echo 'Pull-only Compose configuration, storage and retention passed'
