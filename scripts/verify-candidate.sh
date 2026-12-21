#!/usr/bin/env bash
# Download one set into a new private directory. Never extract or run its files.
set -euo pipefail
umask 077
repo=azide0x37/foothold
api="repos/$repo"
if [[ $# != 4 ]]; then
  echo 'Usage: bash scripts/verify-candidate.sh RUN_ID FULL_SHA refs/heads/main|refs/tags/vX.Y.Z NEW_DIRECTORY' >&2
  exit 2
fi
run=$1
sha=$2
ref=$3
out=$4
[[ "$run" =~ ^[1-9][0-9]*$ && "$sha" =~ ^[0-9a-f]{40}$ ]]
if [[ "$ref" != refs/heads/main ]]; then
  [[ "$ref" =~ ^refs/tags/v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]
  tag=$(gh api "$api/git/ref/${ref#refs/}" | jq -er 'select(.object.type=="tag") | .object.sha')
  gh api "$api/git/tags/$tag" | jq -e --arg sha "$sha" '.object.type=="commit" and .object.sha==$sha' >/dev/null
fi
attempt=$(gh api "$api/actions/runs/$run" | jq -er --arg sha "$sha" --arg name "${ref##*/}" '
  select(.event=="push" and .path==".github/workflows/check.yml" and
         .status=="completed" and .conclusion=="success" and .head_sha==$sha and .head_branch==$name)
  | .run_attempt')
[[ "$attempt" =~ ^[1-9][0-9]*$ ]]
gh api "$api/actions/runs/$run/attempts/$attempt/jobs?per_page=100" | jq -e '
  [.jobs[] | select(.conclusion=="success") | .name] as $names |
  (["Minimum Go","Go and browser tests","Foothold CI","Attest four native archives",
    "Bundle (linux-amd64)","Bundle (linux-arm64)","Bundle (darwin-amd64)","Bundle (darwin-arm64)"]
   - $names) == []' >/dev/null
gh api "$api/actions/runs/$run/artifacts?per_page=100" | jq -e '
  .total_count==4 and all(.artifacts[]; .expired==false) and
  ([.artifacts[].name] | sort)==["foothold-darwin-amd64","foothold-darwin-arm64","foothold-linux-amd64","foothold-linux-arm64"]' >/dev/null
mkdir -- "$out"
gh run download "$run" --repo "$repo" --dir "$out"
test "$(find "$out" -type f | wc -l)" -eq 8
test -z "$(find "$out" -type l -print)"
for platform in linux-amd64 linux-arm64 darwin-amd64 darwin-arm64; do
  name="foothold-$platform"
  file="$name.tar.gz"
  dir="$out/$name"
  (cd "$dir" && shasum -a 256 "$file" | diff -u "$file.sha256" -)
  gh attestation verify "$dir/$file" --repo "$repo" --deny-self-hosted-runners \
    --signer-workflow "$repo/.github/workflows/check.yml" --signer-digest "$sha" \
    --source-ref "$ref" --source-digest "$sha" --format json |
    jq -e --arg id "https://github.com/$repo/actions/runs/$run/attempts/$attempt" '
      any(.[]; .verificationResult.statement.predicate.runDetails.metadata.invocationId == $id)' >/dev/null
  git show "$sha:scripts/bundle-files.txt" | diff -u - <(tar -tzf "$dir/$file")
  tar -tvzf "$dir/$file" | awk 'substr($1,1,1) != "-" { exit 1 }'
  printf 'Verified %s\n' "$file"
done
printf 'Verified all four archives for %s at %s, run %s attempt %s\n' "$ref" "$sha" "$run" "$attempt"
