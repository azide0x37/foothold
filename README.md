# Foothold

Watch a private Jellyfin library on a Roku in another home. A Raspberry Pi Zero W or Zero 2 W joins the TV’s Wi-Fi, connects to the library through WireGuard and announces Jellyfin on the local network. You can also share specific TCP services through the same Pi.

**Hardware preview.** Software tests cover two real WireGuard peers on loopback, a simulated UniFi console, a disposable FAT image and the mobile setup flow. Physical flashing, a live gateway, Pi radio setup and TV playback still need [hardware checks](docs/hardware.md). Both households must opt in.

<p>
  <img src="docs/sharing.png" width="255" alt="Phone setup showing the two additional ports and an unchecked permission box">
  <img src="docs/handoff.png" width="255" alt="Instructions after the Pi switches to home Wi-Fi">
  <img src="docs/home.png" width="255" alt="Bob’s shared services page with links to Jellyfin and Immich and a copy button for MQTT">
</p>

## Give Bob a Pi

Alice runs Jellyfin and administers the UniFi gateway. Bob controls the Wi-Fi at the TV. Each household gets a separate peer, its own setup code and its own destination rules.

| Where | Requirements |
| --- | --- |
| Alice | A [reachable UniFi WireGuard server](https://help.ui.com/hc/en-us/articles/115005445768-UniFi-Gateway-WireGuard-VPN-Server) with a dedicated IPv4 subnet, zone-based firewall and local API access. Jellyfin serves HTTP at a stable private IPv4 address on port 8096 with an empty base URL. Give Bob a non-admin account. |
| Bob | Trusted 2.4 GHz WPA2 Personal Wi-Fi and private IPv4 DHCP. The TV and Pi must be able to reach each other on the same subnet. A dual-band network can work. |
| Pi | A fresh microSD card and reliable power. Prefer a Zero 2 W for CPU headroom. [Both models](https://www.raspberrypi.com/documentation/computers/zero.html) have a single 2.4 GHz radio. |

Build with Go 1.25+ and Make, or use the bundled `dist/` directory. Try `./dist/foothold preview --services` to see setup on [loopback](http://127.0.0.1:8787/). Use sample credentials. Run `./dist/foothold preview --home` separately to see the service directory with example data.

### 1. Authenticate on Alice’s computer

Create a local UniFi Network API key and keep it in a private file or secret manager. Use the console’s HTTPS origin with a trusted certificate. Set `UNIFI_CA` to your PEM trust root if needed. Use `UNIFI_API_KEY` instead of `UNIFI_API_KEY_FILE` if your secret manager provides it directly.

```sh
make build
export UNIFI_CONSOLE=https://gateway.example.org
export UNIFI_API_KEY_FILE="$HOME/.config/foothold/unifi.key"
./dist/foothold unifi
```

The last command only lists sites and VPN servers. Foothold uses the [Network Integration API](https://developer.ui.com/network/v11.1.61/openapi.json) for firewall policy. Creating a WireGuard client uses a [community-documented local API](https://github.com/bolausson/add-WireGuard-client-via-Unifi-API) and depends on the console version and key permissions. If unavailable, add `--peer /path/to/bob.conf` to `provision` with a new, dedicated IPv4 client exported from UniFi. For older controllers, use the [offline workflow](docs/automation.md#offline-setup).

### 2. Prepare one card

Use fresh [Raspberry Pi OS Lite with cloud-init](https://www.raspberrypi.com/news/cloud-init-on-raspberry-pi-os/) and skip Imager customization. Choose 32-bit Lite for either Pi. For 64-bit Lite on a Zero 2 W add `--arch arm64`. Leave the card unbooted. The example assumes the boot partition is mounted at `/Volumes/bootfs`.

```sh
./dist/foothold provision --name bob --country US \
  --jellyfin 192.168.20.10 --reserve 1883,2283 \
  --boot /Volumes/bootfs
```

Review the preview and repeat with `--apply`. The command prepares an unused client address, installs and verifies the peer’s firewall rules, creates the peer, then writes and reads back the boot files. Use the country where Bob will run the Pi. To write a blank card from a stock image in the same command, see [SD card options](docs/automation.md#sd-card-options).

`--reserve` prepares both ports and leaves access blocked on Alice’s gateway. Omit the flag for Jellyfin alone. To add **unplanned ports later**, use [live sharing](docs/automation.md#live-sharing) with `--catalog` when provisioning.

Each kit gets a short name like `foothold-calm-fox.local`. The temporary Wi-Fi network is `Foothold-calm-fox`, and the same name appears on the card. A reboot, Wi-Fi reset or rewrite from the same kit preserves it. Alice’s `--name bob` stays on her side.

The large QR and the printed password both join the Pi’s setup Wi-Fi. New kits use three lowercase groups such as `snowfern.moonkite.rainbell`. Include both dots and no spaces. Older cards use capital letters and digits 2 through 7, so a round letter is always O. Keep using the card paired with the image you flashed.

Keep `bob/` private on Alice’s side. Print `bob/card.html` locally for Bob and safely eject the card. With the Pi off, Alice can test from an outside network using `./dist/foothold verify --kit bob`. This checks Jellyfin and, in live mode, the signed list of grants. Check effective firewall policy independently. See [trust boundaries](SECURITY.md).

### Share a single web app

For a Pi dedicated to one HTTP app, use a [web-only kit](docs/automation.md#one-web-app) with a dedicated, restricted WireGuard profile. The setup card, Wi-Fi consent and home page show only that app. The Pi skips the media listener and UDP discovery.

### 3. Add services later

On Alice’s computer, run either command as needed. Omit `--apply` to preview.

```sh
./dist/foothold grant  --owner bob/owner.json --ports 1883,2283 --apply
./dist/foothold revoke --owner bob/owner.json --ports 1883 --apply
```

Alice can also edit the destination TCP ports of **Foothold bob to 192.168.20.10** in UniFi. Keep 8096 for Jellyfin and the catalog port if present. Bob uses the Pi’s local address on the same port, for example `foothold-calm-fox.local:2283`. The smaller card QR opens the service directory. No new peer or visit to Bob is needed for these changes.

Everyone on Bob’s subnet can attempt to use the shared services. Configure each service’s own authentication and encryption. Read [the operator guide](docs/automation.md) for separate hosts, unplanned ports, revocation behavior and recovery.

## Bob’s home page

Once the Pi has joined the TV’s Wi-Fi, open the address printed on the card, for example `http://foothold-calm-fox.local/`. Bookmark it or scan the smaller QR. If the name doesn’t resolve, open `http://<pi-ip>/` instead. **Open** launches a web app. **Copy** puts a service’s host and port on the clipboard for use in an app. **Connect a TV to Jellyfin** shows the numeric server address.

The page refreshes while it’s visible. With live sharing it lists active grants. With fixed sharing it checks which prepared destinations accept a connection through the tunnel. [Label a custom app](docs/automation.md#service-directory) to add a web link on any approved extra port.

## At Bob’s TV

1. Power up the Pi. Scan the large code on the card and join the Wi-Fi name printed on the card, for example `Foothold-calm-fox`. Stay connected if the phone warns about internet access. If the portal doesn't open automatically, open **http://10.77.0.1/** in Safari or another browser.
2. Choose the TV’s Wi-Fi from the list and enter or paste its password. The Pi lists nearby 2.4 GHz WPA2 Personal networks, strongest first. Choose **Other network…** to type a name. If the scan finds nothing, the name field appears automatically. Review the network and any extra services, then tap **Connect Foothold**.
3. The Pi switches its single radio to the TV's Wi-Fi. Rejoin that network on your phone. If association fails, the setup network returns and you can retry.
4. Open [Jellyfin for Roku or another Jellyfin client](https://jellyfin.org/clients/). Select the discovered server and sign in. If it's missing, scan the smaller code on your phone and tap **Connect a TV to Jellyfin**. Enter that address in the TV app.

**To fill both fields on one iPhone**, open [Passwords → Wi-Fi → your home network → Show Network QR Code](https://support.apple.com/en-euro/guide/iphone/iph96e6aa9bb/ios) and take a screenshot. Back in setup, tap **Fill from a Wi-Fi QR image** and choose it. A photo of a printed Wi-Fi code also works. The browser decodes only the image you select, on your phone. Foothold can’t read saved passwords directly. If the captive window blocks image selection, use Safari. Delete sensitive screenshots, including any synced copies.

## Recovery

If the phone cannot join the setup network, check the **setup password** on the matching card. Forget any saved network with that name before trying a replacement card. With the Pi off, the boot volume’s `foothold-status.txt` shows the last recorded setup stage on new images. It contains no Wi-Fi credentials. See the [Zero W compatibility note](docs/hardware.md#original-zero-w).

- **“Local clients only” or HTTP 403** — Open the card address from a device on the same subnet as the Pi. A phone that switched back to a different VLAN can resolve the name and still get a 403. Use the network you selected during setup.
- **The directory opens but a service stays on Waiting** — Check the peer’s last handshake and the gateway’s traffic log for the Pi’s connection to the WireGuard UDP port. When testing at Alice’s home, the gateway may treat its own public endpoint as local gateway traffic. Check the app and the peer’s service rules separately.
- **Changed Wi-Fi** — With the Pi powered off, place an empty file named `foothold-reset` on the root of its FAT boot partition. Boot and use the original setup card. This clears saved Wi-Fi and keeps the peer. A normal network outage leaves setup closed.
- **Missing TV server** — Use the link printed on the card, for example `http://foothold-calm-fox.local/`, from a phone on the same LAN. If [multicast DNS](https://www.raspberrypi.com/documentation/computers/remote-access.html) is unavailable, find the Pi's address in the router's DHCP list and use `http://<pi-ip>/`. The previous `:8096/tv` page also works. Reserve that IP if the TV saves it.
- **Waiting for Jellyfin** — Check the public endpoint, peer, firewall, server and account settings. Running `verify --kit bob` with the active Pi's profile can move its WireGuard session to your laptop. Power the Pi off first.
- **Lost device or card** — Revoke the client on UniFi immediately. Rotate any credentials accessible on a missing card. Reimage to update, using a fresh peer if the old one is no longer trusted.

See the [hardware test plan](docs/hardware.md) and [contributing guide](CONTRIBUTING.md). Foothold is independent of Ubiquiti, Jellyfin, Roku, Apple and Raspberry Pi. The project uses the [MIT license](LICENSE) with [third-party components](THIRD_PARTY.md).
