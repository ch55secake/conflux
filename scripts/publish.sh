#!/usr/bin/env bash
set -euo pipefail

args=(publish --repo "$GITHUB_REPOSITORY" --tag "$TAG" --commit "$COMMIT"
      --config "$CONFIG" --assets "$ASSETS" --notes "$NOTES" --title "$TITLE")
[[ "$SOURCE_ONLY" == true ]] && args+=(--source-only)
[[ "$CHANGELOG" == true ]] && args+=(--changelog)
"$RUNNER_TEMP/conflux-bin/conflux" "${args[@]}"
if [[ "$PUBLISH" == false ]]; then exit 0; fi
[[ "$PUBLISH" == true && -n "$GH_TOKEN" ]]
case "$GITHUB_EVENT_NAME" in
  push|workflow_dispatch|workflow_call) ;;
  *) echo "Refusing publication from $GITHUB_EVENT_NAME" >&2; exit 1 ;;
esac

if [[ "$CREATE_TAG" == true ]]; then
  root="repos/$GITHUB_REPOSITORY"
  refs=$(gh api "$root/git/matching-refs/tags/$TAG")
  if ! jq -e --arg ref "refs/tags/$TAG" 'any(.[]; .ref == $ref)' <<< "$refs" >/dev/null; then
    [[ "$GITHUB_REF" == "refs/heads/$DEFAULT_BRANCH" && "$COMMIT" == "$GITHUB_SHA" ]]
    tip=$(gh api "$root/commits/$DEFAULT_BRANCH" --jq .sha)
    if [[ "$tip" != "$COMMIT" ]]; then
      echo "::error::Conflux cannot create $TAG at ${COMMIT:0:8}: $DEFAULT_BRANCH moved to ${tip:0:8} during release checks. Recover the release at the approved commit."
      exit 1
    fi
    # Missing tags on already public releases require investigation, not repair.
    published=$(gh api --paginate "$root/releases?per_page=100" --jq '.[] | select(.draft == false) | .tag_name')
    if grep -Fxq "$TAG" <<< "$published"; then
      echo "Published release $TAG is missing its tag" >&2
      exit 1
    fi
    gh api -X POST "$root/git/refs" -f ref="refs/tags/$TAG" -f sha="$COMMIT" --silent
  fi
fi
"$RUNNER_TEMP/conflux-bin/conflux" "${args[@]}" --apply
