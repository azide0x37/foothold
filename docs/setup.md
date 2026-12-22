# Set up Foothold

Each household gets a Pi, a microSD card and a printed setup card. The Pi connects out to the library over WireGuard. The TV and phone connect to the Pi on their own network.

| Location | What you need |
| --- | --- |
| Library | A [reachable UniFi WireGuard server](https://help.ui.com/hc/en-us/articles/115005445768-UniFi-Gateway-WireGuard-VPN-Server) with a dedicated IPv4 subnet and firewall rules for the peer. Managed setup uses a zone-based firewall and local API access. For TV playback, run Jellyfin at a stable private IPv4 address on HTTP port 8096 with an empty base URL. Create a non-admin account for the viewer. For [one web app](automation.md#one-web-app), skip Jellyfin. |
| TV | Trusted 2.4 GHz WPA2 Personal Wi-Fi and private IPv4 DHCP. The Pi, phone and TV must be able to reach each other on the same subnet. On a dual-band network, the TV can use 5 GHz. |
| Device | Raspberry Pi Zero W or Zero 2 W, a fresh microSD card and reliable micro-USB power. The [snap-fit case](https://github.com/azide0x37/foothold/blob/d0542905c33aad236bb8caaa0dd3e957fe4dc617/hardware/pi-zero-case/README.md) fits either board without headers. |

Use trusted networks at both ends. Anyone on the Pi’s subnet can try the shared ports. WireGuard protects the connection between homes. Local HTTP sign-in and app data are unencrypted. Enforce the peer’s access at the gateway and require sign-in for every service. Read the [security guide](../SECURITY.md) before sharing.

## Download the tools

Choose a published tag on [Releases](https://github.com/azide0x37/foothold/releases). Check its hardware notes first. If there is no suitable build, [build from source](#build-the-tools).

Choose the archive for the computer preparing the card. Each one includes both Pi builds.

| Operator computer | Archive |
| --- | --- |
| macOS on Apple silicon | `foothold-darwin-arm64.tar.gz` |
| macOS on Intel | `foothold-darwin-amd64.tar.gz` |
| Linux on ARM64 | `foothold-linux-arm64.tar.gz` |
| Linux on x86-64 | `foothold-linux-amd64.tar.gz` |

In a new private directory, set `TAG` to the exact tag and `ARCHIVE` to the filename above. Use a current [GitHub CLI](https://cli.github.com/) with attestation support. Run the following in a shell and stop on any error. On Linux, substitute `sha256sum` for `shasum -a 256` if needed.

```sh
repo=azide0x37/foothold
gh release download "${TAG:?Set TAG}" --repo "$repo" \
  --pattern "${ARCHIVE:?Set ARCHIVE}" --pattern "$ARCHIVE.sha256" &&
gh release verify-asset "$TAG" "$ARCHIVE" --repo "$repo" &&
gh release verify-asset "$TAG" "$ARCHIVE.sha256" --repo "$repo" &&
gh attestation verify "$ARCHIVE" --repo "$repo" --deny-self-hosted-runners \
  --signer-workflow "$repo/.github/workflows/check.yml" --source-ref "refs/tags/$TAG" &&
shasum -a 256 -c "$ARCHIVE.sha256" &&
tar -xzf "$ARCHIVE" &&
./dist/foothold help
```

Keep the extracted folder together, including `dist/` and the hidden `.agents/` folder. Run commands from its root. The [assistant instructions](../AGENTS.md) and [command map](agent.json) work from the same directory. You still need Raspberry Pi OS Lite. [Choose a setup](#choose-a-setup) to continue.

## Build the tools

On macOS or Linux, install Git, Go 1.26.0 or newer and Make.

```sh
git clone https://github.com/azide0x37/foothold.git
cd foothold
make build
```

## Choose a setup

For Jellyfin with managed gateway rules, continue below. For an existing dedicated client profile, use [offline setup](automation.md#offline-setup). To share one HTTP app without Jellyfin, follow [one web app](automation.md#one-web-app). Both paths leave firewall configuration to you.

## Connect to UniFi

Follow the [gateway checklist](automation.md#before-applying). Create a local Network API key and store it in a private file. Set the console’s HTTPS origin and the path to that file. For a private certificate authority, set `UNIFI_CA` to your PEM trust root.

```sh
export UNIFI_CONSOLE=https://gateway.example.org
export UNIFI_API_KEY_FILE="$HOME/.config/foothold/unifi.key"
./dist/foothold unifi
```

This lists sites and VPN servers. Select the correct site and server before provisioning. If the console accepts firewall changes but does not support peer creation, export a **new, unused** IPv4 client and add `--peer /path/to/bob.conf` to the command below.

## Prepare the card

Write [Raspberry Pi OS Lite with cloud-init](https://www.raspberrypi.com/news/cloud-init-on-raspberry-pi-os/) to the microSD card. Skip Imager customization and leave the card unbooted. Use 32-bit Lite for either board. For 64-bit Lite on a Zero 2 W, add `--arch arm64`.

Replace the example address, country and boot volume with your Jellyfin host, the country where the Pi will run and the mounted card’s boot partition. Choose a new private output directory outside any Git checkout. Its parent must exist.

```sh
./dist/foothold provision --name bob --out ~/foothold-bob --country US \
  --jellyfin 192.168.20.10 --reserve 1883,2283 \
  --boot /Volumes/bootfs
```

The first run shows the plan. Check the site, peer address, firewall zones, destinations and card. **Repeat the same command with `--apply`** to install and verify the rules, create the peer and write the boot files. For a blank card, see [SD card options](automation.md#sd-card-options).

- `--reserve` prepares both ports and leaves them blocked at the gateway. Omit it for Jellyfin alone. For future ports on approved hosts, configure [live sharing](automation.md#live-sharing) when you provision the card.
- Keep the kit directory private. Print `~/foothold-bob/card.html` locally and eject the microSD card safely. Give the viewer the Pi with its matching card. The name `bob` stays on the operator’s side.
- With the Pi powered off, run `./dist/foothold verify --kit ~/foothold-bob` from an outside network. Check gateway restrictions separately. Use the [hardware checklist](hardware.md) for first boot and playback.

## Connect at the TV

1. Power on the Pi. Scan the large QR code on the printed card to join its setup network, for example `Foothold-calm-fox`. Stay connected if the phone warns about internet access. If setup doesn’t open, visit **http://10.77.0.1/** in your browser.
2. Choose the TV’s Wi-Fi or select **Other network…** to enter a name. Enter the home Wi-Fi password. Read the sharing permissions and tap **Connect Foothold**.
3. Reconnect your phone to the same Wi-Fi. Give the Pi a minute to join. If its setup network returns, scan the large code again and check the password.
4. Open [Jellyfin](https://jellyfin.org/clients/) on the TV, choose the server and sign in. If the server is missing, scan the smaller code with your phone. Tap **Connect a TV to Jellyfin**, then enter that address under **Add Server** on the TV.

**For a web-only card**, scan the smaller code after step 3 and tap **Open** beside the app.

[See the Wi-Fi screen for a Jellyfin-only card](screens/portal.png).

**On iPhone**, open [Passwords → Wi-Fi → your network → Show Network QR Code](https://support.apple.com/en-euro/guide/iphone/iph96e6aa9bb/ios) and take a screenshot. In setup, tap **Use a Wi-Fi QR code** and choose that image or a photo of a printed Wi-Fi code. The browser reads the selected image on the phone. Foothold has no direct access to saved passwords. If the captive window blocks image selection, open setup in Safari. Delete the screenshot and any synced copies after use.

## Shared services

Bookmark the address printed on the card, for example `http://foothold-calm-fox.local/`. **Open** launches a web app. **Copy** copies a host and port for a client such as MQTT. The [directory](automation.md#service-directory) refreshes while visible. Each app handles its own sign-in.

For a kit with reserved ports, run these commands on the operator’s computer as needed. Run without `--apply` first to check the proposed change.

```sh
./dist/foothold grant  --owner ~/foothold-bob/owner.json --ports 1883,2283 --apply
./dist/foothold revoke --owner ~/foothold-bob/owner.json --ports 1883 --apply
```

The household uses the same local address and port, for example `foothold-calm-fox.local:2283`. See [change access](automation.md#change-access) for UniFi edits, separate hosts and revocation.

## Recovery

- **Phone won’t join setup.** Forget any old network with the same name. Check the matching card’s setup password. Include both dots between its three lowercase groups. Older cards use capital letters and digits 2 through 7. With the Pi off, read `foothold-status.txt` on the boot volume for the last recorded stage. See [original Zero W](hardware.md#original-zero-w).
- **“Local clients only” or HTTP 403.** Connect your phone to the Pi’s subnet. A name can resolve across VLANs even when the Pi rejects the connection.
- **Local name won’t open.** Find the Pi’s address in the router’s DHCP list. Open `http://<pi-ip>/` on the same network. Reserve the IP if the TV saves it.
- **Service offline or missing.** Check the peer’s latest handshake, the gateway’s WireGuard UDP rule and the destination service rules. A gateway can treat its own public endpoint as local traffic during same-site testing. Check the app and account separately. Power off the Pi before running `verify --kit` because that command uses the same peer.
- **New Wi-Fi.** Power off the Pi. Put an empty file named `foothold-reset` at the root of the FAT boot partition. Boot with the original setup card handy. This clears saved Wi-Fi and preserves the peer. An ordinary outage leaves setup closed.
- **Lost device or card.** Revoke the client in UniFi immediately. Rotate exposed credentials. Use a fresh peer for a replacement device.
