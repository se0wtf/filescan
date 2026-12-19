#!/bin/sh
# Exercise the packaged ARM64 image on AMD64 without privileged binfmt setup.
set -eu
image="filescan-arm-test-$$"
tmp=$(mktemp -d "$PWD/bin/arm-image.XXXXXXXX")
cleanup() {
  docker rm -fv "$image" >/dev/null 2>&1 || true
  docker image rm "$image" >/dev/null 2>&1 || true
  rm -rf "$tmp"
}
trap cleanup EXIT
mkdir "$tmp/app" "$tmp/source"
cp "$(command -v qemu-aarch64-static)" "$tmp/emulator"
printf 'sample\n' >"$tmp/source/file"
chmod 755 "$tmp" "$tmp/source" "$tmp/emulator"
chmod 644 "$tmp/source/file"
tar -xzf bin/filescan-linux-arm64.tar.gz -C "$tmp/app"
docker build --platform linux/arm64 -t "$image" "$tmp/app"
docker run -d --platform linux/arm64 --name "$image" --read-only --network none \
  --cap-drop ALL --security-opt no-new-privileges --volume /state \
  -v "$tmp/emulator:/emulator:ro" -v "$tmp/source:/source:ro" \
  --entrypoint /emulator "$image" /usr/local/bin/filescan serve
run() { docker exec "$image" /emulator "$@"; }
run /usr/local/bin/filescan version
run /usr/local/bin/filescan scan /source --offline --quiet | grep -q '"files":1'
run /bin/busybox wget -qO- 'http://127.0.0.1:8080/api/v1/search?q=file' | grep -q '"path":"file"'
echo "ARM64 image scan and HTTP search passed under QEMU"
