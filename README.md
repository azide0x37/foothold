# ![Foothold](docs/foothold.svg)

[![Build and test](https://github.com/azide0x37/foothold/actions/workflows/check.yml/badge.svg?branch=main)](https://github.com/azide0x37/foothold/actions/workflows/check.yml)
[![Apache 2.0 license](https://img.shields.io/badge/license-Apache%202.0-155149)](LICENSE)
[![Hardware preview](https://img.shields.io/badge/status-hardware%20preview-bcfb60?labelColor=103a34)](docs/hardware.md)

**Watch your Jellyfin library on a TV in another home.** Give someone a Raspberry Pi Zero W or Zero 2 W and a setup card. They join the Pi to their Wi-Fi with a phone, then sign in through the Jellyfin app they already use. The TV needs no VPN software.

The same Pi can share selected TCP services. For a household that only needs one HTTP app, [prepare a single-app card](docs/automation.md#one-web-app) and skip Jellyfin entirely.

| 1 · Choose Wi-Fi | 2 · Rejoin home Wi-Fi | 3 · Open a service |
| --- | --- | --- |
| [![Setup screen with a nearby network selected and a consent box for extra services](docs/sharing.png)](docs/sharing.png) | [![Handoff screen showing the local address and TV instructions](docs/handoff.png)](docs/handoff.png) | [![Directory with links for Jellyfin and Immich, an MQTT address and TV setup](docs/home.png)](docs/home.png) |

These screens use sample data. [Try the preview](#try-it-without-a-pi) · [Prepare a card](#give-bob-a-pi) · [Set up the TV](#at-bobs-tv) · [Troubleshoot](#recovery)

## How it works

Alice runs a server at home. Bob wants to watch on his Roku. Alice prepares one card for Bob with a dedicated WireGuard peer and rules for the services she chooses. Bob decides whether to put it on his network. The Pi connects out to Alice’s gateway, so Bob has no router settings to change.

```text
Bob’s home                                      Alice’s home

Roku ───┐                                      ┌── Jellyfin
        ├── Pi Zero ═════ WireGuard ═══ UniFi ─┤
Phone ──┘                                      └── Approved services
```

**Use a trusted network at both ends.** Anyone on the Pi’s subnet can try to use the shared ports. WireGuard protects the link between homes. Local HTTP traffic, including sign-in and app data, is unencrypted. Keep application authentication enabled and enforce access at the gateway. [Trust boundaries and private reporting](SECURITY.md)

## Try it without a Pi

This is a **source preview**. Use macOS or Linux with Git, Go 1.26.0+ and Make. The previews bind to your computer’s loopback interface and use sample services. You need no gateway, SD card or account.

```sh
git clone https://github.com/azide0x37/foothold.git
cd foothold
make build
./dist/foothold preview --services
```

Open [the setup preview](http://127.0.0.1:8787/) and enter invented details. Try selecting **Cedar House** or choosing **Other network…**. Stop it with Ctrl+C, run `./dist/foothold preview --home` and reload the page to try the directory. The [hardware checklist](docs/hardware.md) covers the real radio, gateway and playback tests that software checks can’t establish.

## Give Bob a Pi

| Where | Requirements |
| --- | --- |
| Alice | A [reachable UniFi WireGuard server](https://help.ui.com/hc/en-us/articles/115005445768-UniFi-Gateway-WireGuard-VPN-Server) with a dedicated IPv4 subnet, zone-based firewall and local API access. Jellyfin serves HTTP at a stable private IPv4 address on port 8096 with an empty base URL. Give Bob a non-admin account. |
| Bob | Trusted 2.4 GHz WPA2 Personal Wi-Fi and private IPv4 DHCP. The TV and Pi must be able to reach each other on the same subnet. A dual-band network can work. |
| Pi | A fresh microSD card and reliable power. Prefer a Zero 2 W for CPU headroom. [Both models](https://www.raspberrypi.com/documentation/computers/zero.html) have a single 2.4 GHz radio. |

For a headerless Zero W or Zero 2 W, [print the snap-fit case](hardware/pi-zero-case/README.md) with a captive power lead and passive vents.

Read [Before applying](docs/automation.md#before-applying) first. The walkthrough uses a dedicated server and a fresh card. If you already have a client profile, see [offline setup](docs/automation.md#offline-setup).

### 1. Authenticate on Alice’s computer

Create a local UniFi Network API key and keep it in a private file or secret manager. Use the console’s HTTPS origin with a trusted certificate. Set `UNIFI_CA` to your PEM trust root if needed. Use `UNIFI_API_KEY` instead of `UNIFI_API_KEY_FILE` if your secret manager provides it directly.

```sh
export UNIFI_CONSOLE=https://gateway.example.org
export UNIFI_API_KEY_FILE="$HOME/.config/foothold/unifi.key"
./dist/foothold unifi
```

The last command only lists sites and VPN servers. Foothold uses the [Network Integration API](https://developer.ui.com/network/v11.1.61/openapi.json) for firewall policy. Creating a WireGuard client uses a [community-documented local API](https://github.com/bolausson/add-WireGuard-client-via-Unifi-API) and depends on the console version and key permissions. If unavailable, add `--peer /path/to/bob.conf` to `provision` with a new, dedicated IPv4 client exported from UniFi. For older controllers, use the [offline workflow](docs/automation.md#offline-setup).

### 2. Prepare one card

Use fresh [Raspberry Pi OS Lite with cloud-init](https://www.raspberrypi.com/news/cloud-init-on-raspberry-pi-os/) and skip Imager customization. Choose 32-bit Lite for either Pi. For 64-bit Lite on a Zero 2 W add `--arch arm64`. Leave the card unbooted. The example assumes the boot partition is mounted at `/Volumes/bootfs`.

```sh
./dist/foothold provision --name bob --out ~/foothold-bob --country US \
  --jellyfin 192.168.20.10 --reserve 1883,2283 \
  --boot /Volumes/bootfs
```

Choose a new, private directory outside any Git checkout for `--out`. The parent must exist. Foothold refuses to create a kit in a checkout even when the path is ignored. Review the preview and repeat with `--apply`. The command prepares an unused client address, installs and verifies the peer’s firewall rules, creates the peer, then writes and reads back the boot files. Use the country where Bob will run the Pi. To write a blank card from a stock image in the same command, see [SD card options](docs/automation.md#sd-card-options).

`--reserve` prepares both ports and leaves access blocked on Alice’s gateway. Omit the flag for Jellyfin alone. To add **unplanned ports later**, use [live sharing](docs/automation.md#live-sharing) with `--catalog` when provisioning.

Each kit gets a short name like `foothold-calm-fox.local`. The temporary Wi-Fi network is `Foothold-calm-fox`, and the same name appears on the card. A reboot, Wi-Fi reset or rewrite from the same kit preserves it. Alice’s `--name bob` stays on her side.

The large QR and the printed password both join the Pi’s setup Wi-Fi. New kits use three lowercase groups such as `snowfern.moonkite.rainbell`. Include both dots and no spaces. Older cards use capital letters and digits 2 through 7, so a round letter is always O. Keep using the card paired with the image you flashed.

Keep `~/foothold-bob/` private on Alice’s side. Print `~/foothold-bob/card.html` locally for Bob and safely eject the card. With the Pi off, Alice can test from an outside network using `./dist/foothold verify --kit ~/foothold-bob`. This checks Jellyfin and, in live mode, the signed list of grants. Check effective firewall policy independently. See [trust boundaries](SECURITY.md).

## At Bob’s TV

1. Power up the Pi. Scan the large code on the card and join the Wi-Fi name printed on the card, for example `Foothold-calm-fox`. Stay connected if the phone warns about internet access. If the portal doesn't open automatically, open **http://10.77.0.1/** in Safari or another browser.
2. Choose the TV’s Wi-Fi from the list and enter or paste its password. The Pi lists nearby 2.4 GHz WPA2 Personal networks, strongest first. Choose **Other network…** to type a name. If the scan finds nothing, the name field appears automatically. Review the network and any extra services, then tap **Connect Foothold**.
3. The Pi switches its single radio to the TV's Wi-Fi. Rejoin that network on your phone. If association fails, the setup network returns and you can retry.
4. Open [Jellyfin for Roku or another Jellyfin client](https://jellyfin.org/clients/). Select the discovered server and sign in. If it's missing, scan the smaller code on your phone and tap **Connect a TV to Jellyfin**. Enter that address in the TV app.

**To fill both fields on one iPhone**, open [Passwords → Wi-Fi → your home network → Show Network QR Code](https://support.apple.com/en-euro/guide/iphone/iph96e6aa9bb/ios) and take a screenshot. Back in setup, tap **Fill from a Wi-Fi QR image** and choose it. A photo of a printed Wi-Fi code also works. The browser decodes only the image you select, on your phone. Foothold can’t read saved passwords directly. If the captive window blocks image selection, use Safari. Delete sensitive screenshots, including any synced copies.

## Bob’s home page

Once the Pi has joined the TV’s Wi-Fi, open the address printed on the card, for example `http://foothold-calm-fox.local/`. Bookmark it or scan the smaller QR. If the name doesn’t resolve, open `http://<pi-ip>/` instead. **Open** launches a web app. **Copy** puts a service’s host and port on the clipboard for use in an app. **Connect a TV to Jellyfin** shows the numeric server address.

The page refreshes while it’s visible. With live sharing it lists active grants. With fixed sharing it checks which prepared destinations accept a connection through the tunnel. [Label a custom app](docs/automation.md#service-directory) to add a web link on any approved extra port.

## Add services later

On Alice’s computer, run either command as needed. Omit `--apply` to preview.

```sh
./dist/foothold grant  --owner ~/foothold-bob/owner.json --ports 1883,2283 --apply
./dist/foothold revoke --owner ~/foothold-bob/owner.json --ports 1883 --apply
```

Alice can also edit the destination TCP ports of **Foothold bob to 192.168.20.10** in UniFi. Keep 8096 for Jellyfin and the catalog port if present. Bob uses the Pi’s local address on the same port, for example `foothold-calm-fox.local:2283`. The smaller card QR opens the service directory. No new peer or visit to Bob is needed for these changes.

Everyone on Bob’s subnet can attempt to use the shared services. Configure each service’s own authentication and encryption. Read [the operator guide](docs/automation.md) for separate hosts, unplanned ports, revocation behavior and recovery.

## Recovery

If the phone cannot join the setup network, check the **setup password** on the matching card. Forget any saved network with that name before trying a replacement card. With the Pi off, the boot volume’s `foothold-status.txt` shows the last recorded setup stage on new images. It contains no Wi-Fi credentials. See the [Zero W compatibility note](docs/hardware.md#original-zero-w).

- **“Local clients only” or HTTP 403** — Open the card address from a device on the same subnet as the Pi. A phone that switched back to a different VLAN can resolve the name and still get a 403. Use the network you selected during setup.
- **The directory opens but a service stays on Waiting** — Check the peer’s last handshake and the gateway’s traffic log for the Pi’s connection to the WireGuard UDP port. When testing at Alice’s home, the gateway may treat its own public endpoint as local gateway traffic. Check the app and the peer’s service rules separately.
- **Changed Wi-Fi** — With the Pi powered off, place an empty file named `foothold-reset` on the root of its FAT boot partition. Boot and use the original setup card. This clears saved Wi-Fi and keeps the peer. A normal network outage leaves setup closed.
- **Missing TV server** — Use the link printed on the card, for example `http://foothold-calm-fox.local/`, from a phone on the same LAN. If [multicast DNS](https://www.raspberrypi.com/documentation/computers/remote-access.html) is unavailable, find the Pi's address in the router's DHCP list and use `http://<pi-ip>/`. The previous `:8096/tv` page also works. Reserve that IP if the TV saves it.
- **Waiting for Jellyfin** — Check the public endpoint, peer, firewall, server and account settings. Running `verify --kit ~/foothold-bob` with the active Pi's profile can move its WireGuard session to your laptop. Power the Pi off first.
- **Lost device or card** — Revoke the client on UniFi immediately. Rotate any credentials accessible on a missing card. Reimage to update, using a fresh peer if the old one is no longer trusted.

## Contribute

Start with the [contributor guide](CONTRIBUTING.md) to run tests, find the relevant code and propose a change. Use [Issues](https://github.com/azide0x37/foothold/issues) for ordinary bugs and [private reporting](https://github.com/azide0x37/foothold/security/advisories/new) for security concerns. Keep real profiles, network names, card images, QR codes and logs private.

[Apache License 2.0](LICENSE) · [Original MIT notice](NOTICE) · [Third-party software](THIRD_PARTY.md) · [Release process](docs/releasing.md)

Foothold is independent of Ubiquiti, Jellyfin, Roku, Apple and Raspberry Pi.
