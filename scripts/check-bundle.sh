#!/usr/bin/env bash
# Inspect an archive built in this checkout without installing it.
set -euo pipefail
go_bin=${1:-go}
os=$("$go_bin" env GOOS)
arch=$("$go_bin" env GOARCH)
bundle="foothold-$os-$arch.tar.gz"
(cd dist && shasum -a 256 "$bundle" | diff -u "$bundle.sha256" -)
tar -tzf "dist/$bundle" | diff -u scripts/bundle-files.txt -
tar -tvzf "dist/$bundle" | awk 'substr($1,1,1) != "-" { exit 1 }'
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
tar -xzf "dist/$bundle" -C "$tmp"
while IFS= read -r path; do
    cmp "$path" "$tmp/$path"
done <scripts/bundle-files.txt
cd "$tmp"
check_target() {
    local info
    test -x "dist/$1"
    info=$("$go_bin" version -m "dist/$1")
    grep -Eq "path[[:space:]]+github[.]com/azide0x37/foothold/cmd/$2$" <<<"$info"
    grep -Eq "GOOS=$3$" <<<"$info"
    grep -Eq "GOARCH=$4$" <<<"$info"
    grep -Eq 'CGO_ENABLED=0$' <<<"$info"
    if [[ $4 == arm ]]; then grep -Eq 'GOARM=6(,.*)?$' <<<"$info"; fi
}
check_target foothold foothold "$os" "$arch"
check_target foothold-linux-amd64 foothold linux amd64
check_target foothold-linux-arm64 foothold linux arm64
check_target footholdd-arm64 footholdd linux arm64
check_target footholdd-armv6 footholdd linux arm
./dist/foothold help > help.txt
grep -Fq 'foothold provision' help.txt
grep -Fq 'golang.zx2c4.com/wireguard' dist/THIRD_PARTY_NOTICES.txt
grep -Fq 'jsQR' dist/THIRD_PARTY_NOTICES.txt
grep -Fq 'Copyright 2020 Josh Bleecher Snyder' dist/THIRD_PARTY_NOTICES.txt
