#!/usr/bin/env bash
# Exercise the installed hook with a local bare remote and synthetic data only.
set -euo pipefail
guard=$PWD/scripts/guard-push.cjs
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
git init -q --bare "$tmp/origin"
git init -q -b main "$tmp/client"
cd "$tmp/client"
git config user.name Test
git config user.email test@example.invalid
git remote add origin "$tmp/origin"
node "$guard" --install
if node "$guard" --install 2>/dev/null; then exit 1; fi
echo safe > readme
git add readme
git commit -qm base
git push -q origin main

reject() {
  git add -A
  git commit -qm fixture
  git rm -q -- "$1"
  git commit -qm 'remove fixture'
  if git push -q origin HEAD:refs/heads/rejected 2>"$tmp/log"; then
    echo 'Unexpected push of sensitive history' >&2
    exit 1
  fi
  grep -q 'Foothold blocked' "$tmp/log"
  if grep -q 'NEVER_PRINT' "$tmp/log"; then exit 1; fi
  git switch -q --detach main
}
git switch -q --detach
echo '{}' > owner.json
reject owner.json
printf 'PrivateKey = NEVER_PRINT%032d=\n' 0 > notes
reject notes
echo 'placeholder' > screenshot.png
reject screenshot.png
echo 'placeholder' > export.zip
reject export.zip
printf '\211PNG\r\n\032\n' > renamed
reject renamed
printf 'PK\003\004\000' > archive
reject archive
printf '{"%s":"NEVER_PRINT"}\n' Password > output
reject output
# Clean updates, including deletion, must keep working.
echo clean >> readme
git commit -qam 'clean update'
git push -q origin HEAD:refs/heads/main HEAD:refs/heads/other
git push -q origin --delete other
test "$(git --git-dir="$tmp/origin" for-each-ref --format='%(refname)')" = refs/heads/main
echo 'Private-file hook checks passed.'
