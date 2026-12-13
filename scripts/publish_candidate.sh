#!/usr/bin/env bash
# Called only after checking all archives. Never replace a published tag or asset.
set -euo pipefail
tag=${RELEASE_TAG:?}
sha=${GITHUB_SHA:?}
[[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+-rc\.[0-9]+$ ]]
test "$(git rev-parse HEAD)" = "$sha"
test "$(git rev-parse "refs/tags/$tag^{commit}")" = "$sha"
notes=$(python3 scripts/candidate_notes.py "$GITHUB_REPOSITORY" "$sha")
git push origin "refs/tags/$tag:refs/tags/$tag"

assets=(dist/*.tar.gz dist/*.zip dist/checksums.txt)
if ! gh release view "$tag" --json tagName >/dev/null; then
  gh release create "$tag" --verify-tag --target "$sha" --draft --prerelease \
    --title "$tag" --notes "$notes"
fi

state=$(gh release view "$tag" --json isDraft,isPrerelease,targetCommitish)
jq -e --arg sha "$sha" '.isPrerelease and .targetCommitish == $sha' <<<"$state"
if jq -e '.isDraft' <<<"$state"; then
  # Resume interrupted draft uploads without modifying a published release.
  gh release upload "$tag" "${assets[@]}" --clobber
  gh release edit "$tag" --notes "$notes" --draft=false --prerelease --latest=false
fi

gh release view "$tag" --json assets,isDraft,isPrerelease |
  jq -e --argjson names "$(printf '%s\n' "${assets[@]##*/}" | jq -R . | jq -s .)" \
    '.isPrerelease and (.isDraft | not) and ([.assets[].name] | sort) == ($names | sort)'
