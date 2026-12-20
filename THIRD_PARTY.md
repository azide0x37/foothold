# Third-party components

Foothold uses the [Apache License 2.0](LICENSE). [NOTICE](NOTICE) preserves the original MIT terms for the earlier source. The Go module graph is recorded in `go.mod` and `go.sum`. The bundle includes license texts from the Go toolchain, the linked modules and the embedded QR reader in `dist/THIRD_PARTY_NOTICES.txt`.

- [WireGuard for Go](https://git.zx2c4.com/wireguard-go/) and [gVisor](https://github.com/google/gvisor) provide the in-process tunnel and TCP stack. WireGuard implementation copyright 2017–2025 WireGuard LLC.
- [insomniacslk/dhcp](https://github.com/insomniacslk/dhcp) implements the DHCP packet format and interface-bound socket. [Go network packages](https://pkg.go.dev/golang.org/x/net/dns/dnsmessage) supply DNS message handling.
- [go-qrcode](https://github.com/skip2/go-qrcode) draws the setup and TV codes.
- [jsQR 1.4.0](https://github.com/cozmo/jsQR) by Cosmo Wolfe and contributors is embedded for offline decoding under the [Apache 2.0 license](internal/portal/web/jsQR.LICENSE). The distributed JavaScript is minified from the npm release with Terser 5.51.4 using `--compress --mangle`. No runtime download or CDN is involved.

The [Raspberry Pi OS cloud-init guide](https://www.raspberrypi.com/news/cloud-init-on-raspberry-pi-os/), [NetworkManager keyfile reference](https://networkmanager.dev/docs/api/latest/nm-settings-keyfile.html), [WireGuard netstack example](https://git.zx2c4.com/wireguard-go/tree/tun/netstack/examples/http_client.go) and [Jellyfin networking documentation](https://jellyfin.org/docs/general/post-install/networking/) describe the interfaces the appliance uses. Raspberry Pi OS, Jellyfin, UniFi software and the optional [mtools](https://www.gnu.org/software/mtools/) and [Raspberry Pi Imager](https://github.com/raspberrypi/rpi-imager) executables are supplied separately by the operator.

The [Network Integration schema](https://developer.ui.com/network/v11.1.61/openapi.json) documents zone and policy operations. The separate local WireGuard client adapter follows the [community endpoint description](https://github.com/bolausson/add-WireGuard-client-via-Unifi-API). These endpoints are version-dependent.
