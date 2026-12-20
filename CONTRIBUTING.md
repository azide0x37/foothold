# Contributing

Use Go 1.25 or newer on macOS or Linux. Run commands at the repository root.

```sh
make check build
npm ci --prefix tests --ignore-scripts
node tests/portal.mjs
```

- `make check` runs the Go race detector, vet, module verification and the formatter check. The tests use synthetic inputs, two real userspace WireGuard peers over loopback, a mock Jellyfin origin, an HTTPS UniFi fixture and an in-memory network manager. They exercise seeking with HTTP ranges, bidirectional upgrades, forwarded-header handling, health gating, server address substitution, captive DNS, DHCP, pairing and recovery.
- With `nmcli` available, the profile test invokes its offline parser. The cloud-init test checks shell syntax and parses YAML if Ruby is installed. The CI workflow includes the Linux NetworkManager package.
- `make build` places the host CLI and both Linux ARM daemons in `dist/`. `make bundle` packages those files with notices and documentation. Go module versions are pinned in `go.mod` and `go.sum`.
- The optional browser test uses Node 22 or newer and a local Chrome installation. It creates and removes a temporary kit with synthetic keys, decodes both card images, exercises a bad image and escaped QR values, checks the manual path without JavaScript, and verifies that no external HTTP requests occur. It saves screenshots in `dist/`.
- `make preview` runs the setup form on loopback. Use synthetic inputs. Preview mode makes no network changes.

## Code map

| Location | Responsibility |
| --- | --- |
| `cmd/foothold` | Operator CLI with console inventory, peer verification, kit preparation and phone preview |
| `internal/config` and `internal/unifi` | Profile allowlist, address validation, setup identity and the local console client |
| `internal/kit` | Cloud-init, systemd units and the printable card |
| `cmd/footholdd` and `internal/appliance` | Pi service entry points and NetworkManager state transitions |
| `internal/setupnet` and `internal/portal` | Setup-only address leases, DNS, form and offline QR decoding |
| `internal/relay` | In-process WireGuard, fixed-destination HTTP relay, health checks, UDP discovery and TV status |

Keep both households' credentials separate. New network behavior needs a working positive case and a boundary test. Do not include real profiles, images of Wi-Fi codes, exported kits or access tokens in commits or bug reports. Use the [hardware checklist](docs/hardware.md) to report which physical behaviors you verified.
