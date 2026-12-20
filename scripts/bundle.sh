#!/bin/sh
set -eu

# Collect license texts for dependencies linked into the bundled binaries.
go_bin=$1
format='{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}|{{.Dir}}{{end}}{{end}}'
CGO_ENABLED=0 "$go_bin" list -deps -f "$format" ./cmd/foothold >dist/modules.tmp
for arch in amd64 arm64; do
    CGO_ENABLED=0 GOOS=linux GOARCH=$arch "$go_bin" list -deps -f "$format" ./cmd/foothold >>dist/modules.tmp
done
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=6 "$go_bin" list -deps -f "$format" ./cmd/footholdd >>dist/modules.tmp
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 "$go_bin" list -deps -f "$format" ./cmd/footholdd >>dist/modules.tmp
LC_ALL=C sort -u dist/modules.tmp >dist/modules.sorted
{
    printf 'Go standard library\n\n'
    root=$("$go_bin" env GOROOT)
    if [ -f "$root/LICENSE" ]; then
        cat "$root/LICENSE"
    else
        # Homebrew keeps the license one level above libexec.
        cat "$root/../LICENSE"
    fi
    printf '\njsQR 1.4.0 by Cosmo Wolfe and contributors (minified with Terser)\n'
    cat internal/portal/web/jsQR.LICENSE
    while IFS='|' read -r version dir; do
        [ -n "$version" ] || continue
        printf '\n\n%s\n\n' "$version"
        case "$version" in
            golang.zx2c4.com/wireguard\ *) printf 'Copyright (C) 2017-2025 WireGuard LLC. All Rights Reserved.\n' ;;
        esac
        cat "$dir/LICENSE"
        if [ -f "$dir/NOTICE" ]; then cat "$dir/NOTICE"; fi
    done <dist/modules.sorted
} >dist/THIRD_PARTY_NOTICES.txt
rm -- dist/modules.tmp dist/modules.sorted

name="foothold-$("$go_bin" env GOOS)-$("$go_bin" env GOARCH)"
# An explicit manifest keeps operator-created kits and profiles out of bundles.
COPYFILE_DISABLE=1 tar -czf "dist/$name.tar.gz" README.md SECURITY.md LICENSE THIRD_PARTY.md \
    CONTRIBUTING.md docs/hardware.md docs/automation.md docs/portal.png docs/handoff.png docs/sharing.png docs/home.png \
    internal/portal/web/jsQR.LICENSE dist/THIRD_PARTY_NOTICES.txt \
    examples/foothold-catalog@.service dist/foothold-linux-amd64 dist/foothold-linux-arm64 \
    dist/foothold dist/footholdd-armv6 dist/footholdd-arm64
(cd dist && shasum -a 256 "$name.tar.gz" > "$name.tar.gz.sha256")
