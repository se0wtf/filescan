#!/usr/bin/env bash
set -eu
export GITHUB_SHA=abc
check() {
  local actual
  actual=$(GITHUB_EVENT_NAME=$1 GITHUB_REF=$2 DELETED=$3 MAIN_TIP=$4 bash packaging/image-tag.sh)
  [[ $actual == "$5" ]] || { echo "unexpected tag for $2: $actual"; exit 1; }
}
check push refs/heads/main false abc latest
check push refs/heads/main false def ''
check push refs/heads/feature false abc ''
check push refs/tags/v1.2.3 false abc v1.2.3
check push refs/tags/1.2.3-rc.1 false abc 1.2.3-rc.1
check push refs/tags/v1 true abc ''
check pull_request refs/heads/main false abc ''
check workflow_dispatch refs/heads/main false abc ''
for tag in latest 'alpha/beta' 'a+b' '-bad' "$(printf '%0129d' 1)"; do
  if GITHUB_EVENT_NAME=push GITHUB_REF="refs/tags/$tag" DELETED=false bash packaging/image-tag.sh 2>/dev/null; then
    echo "accepted invalid tag $tag"; exit 1
  fi
done
echo 'Image event and tag selection passed'
