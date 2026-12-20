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
        # github.com/josharian/native ships a lowercase license on Linux.
        if [ -s "$dir/LICENSE" ]; then
            cat "$dir/LICENSE"
        elif [ -s "$dir/license" ]; then
            cat "$dir/license"
        else
            printf 'Missing license for %s\n' "$version" >&2
            exit 1
        fi
        if [ -f "$dir/NOTICE" ]; then cat "$dir/NOTICE"; fi
    done <dist/modules.sorted
} >dist/THIRD_PARTY_NOTICES.txt
rm -- dist/modules.tmp dist/modules.sorted

name="foothold-$("$go_bin" env GOOS)-$("$go_bin" env GOARCH)"
# Never recurse into a kit, dist, or a symlink. All members are explicit.
manifest=scripts/bundle-files.txt
while IFS= read -r path; do
    if [ ! -f "$path" ] || [ -L "$path" ] || [ ! -s "$path" ]; then
        printf 'Unexpected or empty bundle input: %s\n' "$path" >&2
        exit 1
    fi
done <"$manifest"
COPYFILE_DISABLE=1 tar -czf "dist/$name.tar.gz" -T "$manifest"
(cd dist && shasum -a 256 "$name.tar.gz" > "$name.tar.gz.sha256")
