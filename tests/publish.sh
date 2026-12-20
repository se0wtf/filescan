#!/usr/bin/env bash
# Run the actual publication script with fake GitHub and Docker commands.
set -euo pipefail
tmp=$(mktemp -d "$PWD/bin/publish-test.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
mkdir "$tmp/bin"
cp bin/filescan-linux-*.tar.gz "$tmp/bin/"
cp -r packaging "$tmp/"
cd "$tmp"
export GITHUB_EVENT_NAME=push GITHUB_SHA=abc GITHUB_REPOSITORY=se0wtf/filescan
export GITHUB_SERVER_URL=https://github.com DELETED=false GH_TOKEN='' GITHUB_ACTOR=test
export GITHUB_REF=refs/heads/main
gh() {
  if [[ -e advanced ]]; then echo def; else echo abc; fi
}
docker() {
  case "$1 $2" in
    'login ghcr.io') cat >/dev/null ;;
    'logout ghcr.io'|'buildx create') ;;
    'buildx build')
      local arch=${4#linux/}
      [[ "${!#}" == "bin/$arch" && -x "bin/$arch/filescan" ]] || return 1
      if [[ $arch == arm64 && -e fail ]]; then return 1; fi
      if [[ -e advance ]]; then touch advanced; fi
      printf '{"containerimage.digest":"sha256:%s"}' "$arch" > "bin/$arch.json" ;;
    'buildx imagetools')
      case "$3" in
        create) printf '%s\n' "$5" "$6" "$7" > published ;;
        inspect) echo '{"manifests":[{"platform":{"os":"linux","architecture":"amd64"}},{"platform":{"os":"linux","architecture":"arm64"}}]}' ;;
        *) return 1 ;;
      esac ;;
    *) return 1 ;;
  esac
}
export -f gh docker
image=ghcr.io/se0wtf/filescan
check() {
  bash packaging/publish.sh
  printf '%s\n' "$image:$1" "$image@sha256:amd64" "$image@sha256:arm64" | cmp - published
  rm published
}
check latest
GITHUB_REF=refs/tags/v1.2.3 check v1.2.3
touch fail
if bash packaging/publish.sh; then exit 1; fi
test ! -e published
rm fail
touch advance
bash packaging/publish.sh
test -e advanced
test ! -e published
echo 'Simulated multi-platform publication and promotion guards passed'
