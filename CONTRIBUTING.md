# Contributing to Foothold

Pick a small behavior you can show with invented data. For example, demonstrate how an offline service appears in the directory or how a phone recovers after an unsuccessful join. Anyone can propose changes, test a build or review a pull request.

## Run the two phone screens

Fork the repository, clone your fork and make a branch from current `main`. Use Go 1.26.0 or newer and Make on macOS or Linux. At the repository root, run `make build`, then `./dist/foothold preview --services`. Open [the loopback preview](http://127.0.0.1:8787/) in a browser. Stop the process and run `./dist/foothold preview --home` for the shared services page.

## Protect private files before pushing

From trusted `main` with Node.js 22 or newer, run `make install-hooks` once per clone before creating a branch. Git does not distribute live hooks on clone. The installer copies the reviewed script into Git’s hooks directory and refuses to replace an existing hook or custom hooks path. To update it, inspect the diff against the installed copy first. If you maintain your own hook chain, install the reviewed copy as an executable named `pre-push` outside the working tree and forward Git’s input to it.

The hook checks each outgoing commit, even if a later commit removes the file. It blocks private kit paths, common key formats, unreviewed images, archives and binary files. Keep real credentials and screenshots outside the checkout. Only reviewed synthetic images at the recorded path and SHA-256 digest are accepted. Review new images locally and update the digest list and installed copy before pushing. A local hook is optional and cannot recognize every credential. Inspect staged changes yourself. Report exposure privately and rotate affected credentials immediately.

## Test a change

Install Node.js 22+ and Google Chrome for the two browser checks. You can run the Go tests and package checks without either. The race detector requires a C compiler.

```sh
bash scripts/check-source.sh
node scripts/guard-push.cjs
bash scripts/test-guard-push.sh
make check bundle
bash scripts/check-bundle.sh
npm ci --prefix tests --ignore-scripts
node tests/portal.mjs
node tests/directory.mjs
```

- `make check` runs the Go race detector, vet, module verification and the formatter check. The tests use synthetic inputs, two real userspace WireGuard peers over loopback, a mock Jellyfin origin, an HTTPS UniFi fixture and an in-memory network manager. They exercise seeking with HTTP ranges, bidirectional upgrades, forwarded-header handling, health gating, server address substitution, captive DNS, DHCP, pairing and recovery.
- With `nmcli` available, the profile test invokes its offline parser. The cloud-init test checks shell syntax and parses YAML if Ruby is installed. With mtools installed, the image test formats a disposable file, installs the payload and checks readback. CI installs both NetworkManager and mtools.
- Managed provisioning tests cover a GET-only preview, rule ordering, a lost peer creation response, duplicate prevention, rollback, host pinning and manual port edits. The live sharing test fetches a signed list and exchanges binary data on two ports over actual loopback WireGuard before withdrawing each grant. No test touches a real gateway or block device.
- `make build` places the host CLI and both Linux ARM daemons in `dist/`. `make catalog` cross-builds the Linux operator CLI for amd64 and arm64. `make bundle` packages all five binaries with notices and documentation. Go module versions are pinned in `go.mod` and `go.sum`.
- The optional browser tests use Node 22 or newer and a local Chrome installation. The setup test creates and removes a temporary kit with synthetic keys, decodes both card images, exercises a bad image and escaped QR values, checks the network picker and manual entry with and without JavaScript, and verifies that no external HTTP requests occur. The directory test covers light and dark layouts, changing grants, HTTP clipboard fallback, keyboard operation and a JavaScript-free page. Both save screenshots in `dist/`.
- `make preview` runs the setup form on loopback. Use synthetic inputs. Preview mode makes no network changes.

## Code map

| Location | Responsibility |
| --- | --- |
| `cmd/foothold` | Operator CLI for inventory, provisioning, port changes, catalog, verification, SD preparation and phone preview |
| `internal/config` and `internal/unifi` | Profile allowlist, address validation, setup identity and the local console client |
| `internal/kit` | Cloud-init, systemd units, printable card, FAT overlay and image writer |
| `cmd/footholdd` and `internal/appliance` | Pi service entry points and NetworkManager state transitions |
| `internal/setupnet` and `internal/portal` | Setup-only address leases, DNS, form and offline QR decoding, plus the separate home directory page |
| `internal/provision` and `internal/catalog` | Gateway planning and rollback, owner state, grants and signed service lists |
| `internal/relay` | In-process WireGuard, fixed-destination HTTP and TCP relays, health checks, UDP discovery and TV status |

Keep both households' credentials separate. New network behavior needs a working positive case and a boundary test. Do not include real profiles, images of Wi-Fi codes, exported kits or access tokens in commits or bug reports. Use the [hardware checklist](docs/hardware.md) to report which physical behaviors you verified.

## Open a pull request

1. Explain the change in terms of the operator or the person using the Pi. Include reproduction steps and the checks you ran. Flag anything that still needs hardware.
2. The browser tests capture the device screens in `dist/` with synthetic data. They hide the loopback warning during capture and restore it afterward. Inspect each image before adding it under a new path in `docs/screens/`. Keep the old digest for history and add the new one. Update the links and `scripts/bundle-files.txt` together. The [mark](internal/portal/web/mark.svg) and [README illustration](docs/foothold.svg) are hand-drawn SVGs.
3. Stage specific files, inspect `git diff --cached` and run `bash scripts/check-source.sh` again. The guard looks for ignored files and common key formats in the index. It cannot recognize every sensitive value. Never push a private kit and rely on CI to catch it.
4. Target `main`. First-time contributors may need a maintainer to authorize the run. Resolve conversations and keep the branch current. The [workflow](https://github.com/azide0x37/foothold/actions/workflows/check.yml) checks Go, the two browser flows and four macOS/Linux bundles. The repository owner, **@azide0x37**, authorizes merges after checks pass.

By submitting a contribution you agree to provide it under the [Apache License 2.0](LICENSE). Preserve [existing notices](NOTICE), attribute third-party code in [THIRD_PARTY.md](THIRD_PARTY.md) and include required license texts in bundles. Explain any added dependency and its runtime network access.

Use [Issues](https://github.com/azide0x37/foothold/issues) for reproducible bugs and design proposals. Follow the [security policy](SECURITY.md) for private reports. Maintainers can rehearse the [release process](docs/releasing.md) without creating a tag or publishing anything.
