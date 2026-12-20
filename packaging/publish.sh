#!/usr/bin/env bash
# Run only in the trusted publish job after both Linux packages pass CI.
set -euo pipefail
image=ghcr.io/se0wtf/filescan
select_tag() {
  local MAIN_TIP=''
  if [[ $GITHUB_REF == refs/heads/main ]]; then
    MAIN_TIP=$(gh api "repos/$GITHUB_REPOSITORY/commits/main" --jq .sha) || return 1
  fi
  export MAIN_TIP
  bash packaging/image-tag.sh
}
tag=$(select_tag)
[[ -n $tag ]] || exit 0
printf '%s' "$GH_TOKEN" | docker login ghcr.io -u "$GITHUB_ACTOR" --password-stdin
trap 'docker logout ghcr.io' EXIT
docker buildx create --driver docker-container --use
sources=()
for arch in amd64 arm64; do
  mkdir -p "bin/$arch"
  tar -xzf "bin/filescan-linux-$arch.tar.gz" -C "bin/$arch"
  docker buildx build --platform "linux/$arch" \
    --label "org.opencontainers.image.source=$GITHUB_SERVER_URL/$GITHUB_REPOSITORY" \
    --label "org.opencontainers.image.revision=$GITHUB_SHA" \
    --metadata-file "bin/$arch.json" \
    --output "type=image,name=$image,push-by-digest=true,name-canonical=true,push=true" "bin/$arch"
  digest=$(jq -er '."containerimage.digest"' "bin/$arch.json")
  sources+=("$image@$digest")
done
# Only move the named tag once both platform builds have succeeded.
current=$(select_tag)
[[ $current == "$tag" ]] || exit 0
docker buildx imagetools create --tag "$image:$tag" "${sources[@]}"
docker buildx imagetools inspect --raw "$image:$tag" | jq -e '
  [.manifests[].platform | select(.os=="linux") | .architecture] |
  unique == ["amd64","arm64"]'
