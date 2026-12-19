#!/usr/bin/env bash
set -euo pipefail

published=${1:?expected a file of published tags}
test "$(git rev-parse HEAD)" = "$GITHUB_SHA"
version=${REQUESTED_VERSION:-}
stable='^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'
[[ -z "$version" || "$version" =~ $stable ]]

# Never allocate another version when repeating a tagged run.
tags=$(git tag --points-at "$GITHUB_SHA" --list 'v*')
while read -r tag; do
  [[ "${tag#v}" =~ $stable ]] || continue
  if [[ -n "$version" && "v$version" != "$tag" ]]; then
    echo "Commit already has a different release tag: $tag" >&2
    exit 1
  fi
  version=${tag#v}
done <<< "$tags"

if [[ -z "$version" ]]; then
  preview=$(bin/conflux release)
  read -r repo tag commit <<< "$preview"
  test "$repo" = "$GITHUB_REPOSITORY"
  test "$commit" = "$GITHUB_SHA"
  version=${tag#v}
  [[ "$version" =~ $stable ]]
fi

echo "version=$version"
if git show-ref --verify --quiet "refs/tags/v$version"; then
  test "$(git rev-parse "refs/tags/v$version")" = "$GITHUB_SHA"
  if grep -Fxq "v$version" "$published"; then
    echo 'published=true'
  else
    git update-ref "refs/conflux/releases/v$version" "$GITHUB_SHA" ""
  fi
elif grep -Fxq "v$version" "$published"; then
  echo "Published release v$version has no matching tag" >&2
  exit 1
fi
