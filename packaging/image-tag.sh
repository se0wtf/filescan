#!/usr/bin/env bash
# Print one Docker tag for an eligible push. Empty output means skip.
set -eu
export LC_ALL=C
[[ $GITHUB_EVENT_NAME == push && $DELETED == false ]] || exit 0
case "$GITHUB_REF" in
  refs/heads/main)
    [[ $GITHUB_SHA == "$MAIN_TIP" ]] || exit 0
    echo latest ;;
  refs/tags/*)
    tag=${GITHUB_REF#refs/tags/}
    if [[ $tag == latest || ! $tag =~ ^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,127}$ ]]; then
      echo 'Refusing reserved latest or invalid Docker tag. Use a tag such as v1.2.3.' >&2
      exit 1
    fi
    echo "$tag" ;;
esac
