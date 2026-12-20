# Contributing

Use Go 1.25 or newer on macOS or Linux. Run commands at the repository root.

```sh
make check bundle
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
