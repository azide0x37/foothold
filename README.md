# Foothold

Watch a private Jellyfin library on a TV in another home. The TV stays on its normal Wi-Fi. A Raspberry Pi Zero W or Zero 2 W beside it handles WireGuard, serves the local Jellyfin address and answers discovery requests.

**Hardware preview.** The two-peer tunnel, browser workflow and cross-builds have been exercised in software. A complete first boot and playback on real hardware are still unverified. Use this only with the permission of both households.

<p>
  <img src="docs/portal.png" width="280" alt="Phone setup with local Wi-Fi QR import and manual entry">
  <img src="docs/handoff.png" width="280" alt="Instructions after the Pi switches from its setup network to home Wi-Fi">
</p>

## Try the phone flow

From source, install Go 1.25 or newer and Make, then run the following from the project root. With a binary bundle, skip the build.

```sh
make build
./dist/foothold preview
```

Open [the local preview](http://127.0.0.1:8787/) on that computer. Use sample credentials. This loopback preview discards submissions and makes no Wi-Fi changes.

## What you need

| Where | Requirements |
| --- | --- |
| Library home | A [UniFi gateway running a reachable WireGuard server](https://help.ui.com/hc/en-us/articles/115005445768-UniFi-Gateway-WireGuard-VPN-Server), a dedicated client profile, and a Jellyfin server at a stable private IPv4 address on HTTP port 8096 with an empty base URL |
| Viewing home | A trusted 2.4 GHz WPA2 Personal network, DHCP with a private IPv4 address, and a TV on the same subnet with client isolation off. Dual-band Wi-Fi works if both bands share that subnet. |
| Pi | Prefer a Zero 2 W for CPU headroom. Both [wireless Zero models](https://www.raspberrypi.com/documentation/computers/zero.html) have one 2.4 GHz radio. Use reliable power and a fresh microSD card. |

The appliance relays media. Jellyfin still handles sign-in, library permissions and transcoding. There is no cloud account for Foothold. See [security and deployment limits](SECURITY.md) before distributing a card.

## 1. Prepare the library home

1. Enable WireGuard Server in UniFi Network. Ensure its UDP port is reachable from outside. Upstream NAT may need a port forward to the gateway. A carrier NAT connection may require a public endpoint from the ISP. Keep Jellyfin itself private.
2. Add a **new client for this Pi** and download its WireGuard configuration. Keep a record of the client name for revocation. The [UniFi setup guide](https://help.ui.com/hc/en-us/articles/115005445768-UniFi-Gateway-WireGuard-VPN-Server) describes the export.
3. Limit the assigned peer address on the gateway. Allow TCP to the Jellyfin host on 8096 and return traffic. Deny other destinations including gateway administration, other peers, other LAN services and internet transit. Check effective rule order and both directions. **The exported key can be copied from the card. Enforce the boundary on UniFi.**
4. Give the household a non-admin Jellyfin account with a password and the appropriate libraries. Treat this peer as remote in Jellyfin. Check [local network and user settings](https://jellyfin.org/docs/general/post-install/networking/) explicitly.

### Optional console check

Create a local Network integration key in the console's Integrations settings. Supply it through `UNIFI_API_KEY` using your secret manager. The command lists [sites](https://developer.ui.com/network/v10.6.109/getsiteoverviewpage) and [VPN servers](https://developer.ui.com/network/v10.6.102/getvpnserverpage) using HTTPS GET requests. It accepts a private CA with `--ca path/to/ca.pem`. Use a hostname covered by the certificate.

```sh
./dist/foothold unifi --console https://gateway.example.org
```

This is an inventory check. Client creation, export and firewall policy remain in UniFi. If your Network version lacks these endpoints, proceed with the exported profile. The console credential is unnecessary for all other commands.

## 2. Build the kit

Replace the profile path, Jellyfin address and country with your own values. Use the country where the Pi will operate. If possible, run `verify` on an outside network before handing over the Pi. It uses the exported peer temporarily to fetch Jellyfin's public server information. Stop any other instance using the same peer first.

```sh
./dist/foothold verify --peer ~/Downloads/living-room.conf --jellyfin 192.168.20.10

./dist/foothold prepare --peer ~/Downloads/living-room.conf \
  --jellyfin 192.168.20.10 --country US --arch armv6 --out kit
```

`prepare` runs offline and requires a new output directory. Keep the three executables in `dist/` together.

| Raspberry Pi OS Lite | Flag | Hardware |
| --- | --- | --- |
| 32-bit | `--arch armv6` (default) | Zero W or Zero 2 W |
| 64-bit | `--arch arm64` | Zero 2 W |

1. Flash **Raspberry Pi OS Lite (Trixie) with cloud-init**. Skip Imager customisation, Wi-Fi and SSH. Use a fresh image and keep the card unbooted. Confirm that the FAT boot partition contains `meta-data`, `network-config` and `user-data` as shown in [Raspberry Pi's instructions](https://www.raspberrypi.com/news/cloud-init-on-raspberry-pi-os/).
2. Copy the **contents** of `kit/bootfs/` into the root of that partition. Replace the stock `user-data` only on this new card. Leave the OS's `meta-data`, `network-config` and other files in place. Eject safely. The Pi installs from these files without an initial internet connection.
3. Print `kit/card.html` locally for the Wi-Fi owner. It has a setup QR code and a smaller TV help code. Keep the kit, peer export and card private. Avoid shared printers or cloud print services.

## 3. Connect at the TV

1. Power up the Pi. Scan the large code on the card and join `Foothold-XXXXXX`. Stay connected if the phone warns about internet access. If the portal doesn't open automatically, open **http://10.77.0.1/** in Safari or another browser.
2. Enter the TV network's Wi-Fi details. On iPhone, [Passwords → Wi-Fi → network → Show Network QR Code](https://support.apple.com/en-euro/guide/iphone/iph96e6aa9bb/ios) lets you take a screenshot to select in the portal. A photo of another screen or printed code also works. The browser decodes the image locally. Review the name and tap **Connect Foothold**. You can also paste the password. Delete sensitive screenshots, including any synced copies.
3. The Pi switches its single radio to the TV's Wi-Fi. Rejoin that network on your phone. If association fails, the setup network returns and you can retry.
4. Open [Jellyfin for Roku or another Jellyfin client](https://jellyfin.org/clients/). Select the discovered server and sign in. If it's missing, scan the smaller code on your phone to get the numeric address. Enter that address in the TV app.

Apple's nearby Share Password prompt is designed for Apple devices. Foothold supports Wi-Fi QR images and manual entry. If the captive window blocks image selection, open the setup address in Safari.

## Recovery

- **Changed Wi-Fi** — With the Pi powered off, place an empty file named `foothold-reset` on the root of its FAT boot partition. Boot and use the original setup card. This clears saved Wi-Fi and keeps the peer. A normal network outage leaves setup closed.
- **Missing TV server** — Visit `http://foothold-xxxxxx.local:8096/tv` from a phone on the same LAN. If mDNS is unavailable, find the Pi's address in the router's DHCP list and use `http://<pi-ip>:8096/tv`. Reserve that IP if the TV saves it.
- **Waiting for Jellyfin** — Check the public endpoint, peer, firewall, server and account settings. Running `verify` with the active Pi's profile can move its WireGuard session to your laptop. Power the Pi off first.
- **Lost device or card** — Revoke the client on UniFi immediately. Rotate any credentials accessible on a missing card. Reimage to update, using a fresh peer if the old one is no longer trusted.

See the [hardware test plan](docs/hardware.md) and [contributing guide](CONTRIBUTING.md). Foothold is independent of Ubiquiti, Jellyfin, Roku, Apple and Raspberry Pi. The project uses the [MIT license](LICENSE) with [third-party components](THIRD_PARTY.md).
