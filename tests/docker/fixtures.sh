#!/bin/sh
set -eu
cd /fixtures
case "$1" in
  generate)
    while read -r byte path; do
      mkdir -p "$(dirname "$path")"
      head -c 4096 /dev/zero | tr '\000' "$byte" > "$path"
    done < /tests/tree
    sha256sum -c /tests/expected
    # Positive control in a disposable copy. Fail if the verifier misses a change.
    cp -R /fixtures /tmp/control
    cd /tmp/control
    printf x >> a/docs/toto.txt
    if sha256sum -c /tests/expected >/dev/null 2>&1; then exit 1; fi
    echo "Control mutation detected"
    ;;
  verify)
    for drive in a b nas; do
      grep -q " /fixtures/$drive ro," /proc/self/mountinfo
    done
    test "$(find . -type f | wc -l)" -eq 11
    sha256sum -c /tests/expected
    ;;
  *) exit 2 ;;
esac
