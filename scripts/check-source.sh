#!/usr/bin/env bash
# Check the index. Only print paths on failure, including on public CI.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
blocked=$(git ls-files -ci --exclude-per-directory=.gitignore)
if [[ -n $blocked ]]; then
  printf 'Ignored files are tracked. Review these paths before pushing.\n%s\n' "$blocked" >&2
  exit 1
fi
# The single allowlisted value is the 32-byte 0x01 fixture in config_test.go.
pattern='-----BEGIN ([A-Z0-9 ]+ )?PRIVATE KEY-----|((private|preshared)key[[:space:]"]*[=:][[:space:]"]*[A-Za-z0-9+/]{43}=)|github_pat_[A-Za-z0-9_]{30,}|gh[pousr]_[A-Za-z0-9]{30,}'
fixture=AQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQE=
if git grep --cached -IlEi -e "$pattern" --and --not -e "^PrivateKey = $fixture$" -- .; then
  echo 'Potential key material in tracked source.' >&2
  exit 1
else
  code=$?
  if [[ $code != 1 ]]; then exit "$code"; fi
fi
