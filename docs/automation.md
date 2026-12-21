# Alice’s operator guide

Use a unique household name, WireGuard peer and card for each household. The household label in UniFi is separate from the Pi’s randomly assigned local name. You can find that address in `owner.json` as `LocalName` or on the printable card. Older kits retain their original hexadecimal names. Never distribute the kit directory. Only the boot files and the printed setup card go to Bob. The card is sensitive too.

## Choose how to share

| What Alice wants | Provisioning flags | What runs at Alice’s home |
| --- | --- | --- |
| Jellyfin alone | `--jellyfin 192.168.20.10` | UniFi and Jellyfin |
| Enable two known ports later | Add `--reserve 1883,2283` | UniFi and the shared services |
| Start with one extra port enabled | Add `--allow 2283 --reserve 1883` | UniFi and the shared services |
| Enable different ports over time | Add `--catalog 192.168.20.10:9477` | Also run `foothold catalog` on that address |

For fixed sharing, the Pi listens on the prepared ports. A connection only reaches the destination when Alice permits it on the gateway. A local TCP connect can therefore succeed and then close without delivering data. Check with the intended app. Removing a port governs new traffic. An established session may persist until it ends or the gateway expires it. For immediate disconnection, revoke the client on UniFi or terminate the session at the service.

For live sharing, only the latest confirmed grants have listeners. See [live sharing](#live-sharing). An older Jellyfin-only card needs a one-time reprovision for additional services. The peer’s private key stays the same across future port changes on a managed card.

## Before applying

1. In UniFi, enable a dedicated IPv4 WireGuard server. The public endpoint must be reachable over UDP. If needed, configure upstream forwarding or supply a public name using `--endpoint vpn.example.org:51820`. No inbound port on Bob’s router is needed.
2. Use a per-operator local API key with the minimum required site permissions. Set `UNIFI_CONSOLE` and one of `UNIFI_API_KEY_FILE` or `UNIFI_API_KEY`. Supply `UNIFI_CA` or `--ca` for a private certificate authority. The CLI verifies TLS and refuses redirects. Keys never go on the card.
3. Confirm the source zone for WireGuard is VPN and all shared hosts are in Internal. Use `--vpn-zone` and `--service-zone` for different zone names or IDs. Use `--site` or `--server` when more than one matches. The CLI cannot prove that your network is attached to the selected zone. Keep address assignments stable.
4. Run `provision` without `--apply`. Review the address, site, zones, destinations, ports and card target. Avoid simultaneous changes on the console. Previews use GET requests. An apply run performs its own preflight and may select a different free address.

The integration [schema](https://developer.ui.com/network/v11.1.61/openapi.json) describes zone, policy and ordering operations. Its VPN inventory does not include client creation. Foothold uses [local peer management endpoints](https://github.com/bolausson/add-WireGuard-client-via-Unifi-API) for that step. The key must be accepted there too. Client keys are generated locally. Only the public key, name and tunnel address are submitted. This integration still needs testing on real controller versions.

For unsupported peer creation, export a **new, unused** IPv4 client on that server and add `--peer /path/to/bob.conf`. Every selected host must be covered by the export. Do not use a general-purpose client or an already-distributed key. Foothold takes the address from the file and cannot independently validate this client’s identity on the gateway. If an earlier apply failed, review its state before trying again.

## One web app

For a dedicated HTTP service, create an IPv4 client on UniFi and restrict it to the service IP and TCP port. Allow return traffic and block other destinations before enabling the peer. Include only that IP as a /32 in the client profile. This offline workflow leaves gateway policy to the operator.

```sh
./dist/foothold prepare --peer ~/recipes.conf --country US --arch armv6 \
  --web 192.168.20.10:8000 --web-host recipes.example.org --web-name Recipes --out ~/foothold-kit
./dist/foothold verify --kit ~/foothold-kit
```

Use a private IPv4 address and port 1024–65535, excluding 8096. Set `--web-host` to the hostname the app already accepts. The Pi sends that HTTP Host header over WireGuard and never looks up the hostname for routing. It restricts form submissions and WebSocket upgrades to the local origin and keeps same-host redirects on the Pi. A successful check confirms an HTTP response at the root path. Test sign-in and the app’s main workflow separately.

The Pi serves the directory on port 80 and the app on the configured port. It runs no Jellyfin listener, discovery or additional shares. The app must provide its own authentication. Only use this mode on trusted Wi-Fi. Traffic between browser and Pi is plain HTTP, including login details and responses. Apps requiring a secure browser context, HTTPS-only cookies, absolute URLs or external identity providers may need a different setup.

## SD card options

Use these options on `provision` or `write --kit ~/foothold-bob`. Leave them off `provision` to create a private kit first. The default is a preview. All examples assume separate, trusted working directories and a fresh Raspberry Pi OS Lite Trixie image with cloud-init.

| Options | Action with `--apply` |
| --- | --- |
| `--boot /Volumes/bootfs` | Check boot files, preserve the previous `user-data` in the kit, install four files, replace `user-data` last and check readback. Eject the volume safely. |
| `--image /path/to/lite.img` | Copy the uncompressed MBR image, modify its first FAT partition with [mtools](https://www.gnu.org/software/mtools/) and verify each file. The result is `~/foothold-bob/foothold.img`. The source is unchanged. |
| `--image /path/to/lite.img --erase-disk /dev/diskN` | Also **erase the selected whole removable disk** on macOS with [Raspberry Pi Imager](https://github.com/raspberrypi/rpi-imager/blob/main/doc/man/rpi-imager.1). |

For a single command on macOS, install mtools and Raspberry Pi Imager in Applications. Verify the downloaded OS checksum against the publisher. Use `diskutil list external physical` to identify the SD card, substitute its actual identifier for `/dev/diskN` and check the preview. Adding `--apply` authorizes complete erasure of that target. Do not swap cards while the command is running.

```sh
./dist/foothold provision --name bob --out ~/foothold-bob --country US \
  --jellyfin 192.168.20.10 --reserve 1883,2283 \
  --image /path/to/lite.img --erase-disk /dev/diskN
```

Foothold checks the external removable media identity twice, hashes the prepared image and calls Imager with verification enabled. Some readers report incomplete attributes and will be refused. Use the mounted-volume path or write the prepared image with Imager in that case. Keep all private images out of shared storage. Physical erasure and verification have not been tested on hardware.

## Change access

WireGuard selects the peer and destination IPs. UniFi decides which TCP ports can pass. The Pi relays each local port to one pinned host at the same port number. It never scans Alice’s network for services. Choose up to 32 additional ports from 1024 through 65535. Reserve 8096 for Jellyfin and keep the catalog port separate. Reusing a port on two destinations is ambiguous and rejected. UDP applications and port translation are outside this version.

To target a different host, include its explicit address at provisioning. For example, `--reserve 192.168.20.11:1883,2283` pins TCP 1883 to .11 and 2283 to the Jellyfin server. All targets must be in the selected service zone.

```sh
./dist/foothold grant --owner ~/foothold-bob/owner.json --host 192.168.20.11 --ports 1883 --apply
./dist/foothold grant --owner ~/foothold-bob/owner.json --ports 2283 --apply
```

Each command updates a single host’s policy, verifies its contents and preserves other active ports. `revoke` accepts the same flags. A policy with no remaining ports is disabled. The last port values may still appear in that disabled rule.

For manual changes, find **Foothold bob to <address>** in the zone firewall. Edit its destination TCP port numbers and enable the policy if it was disabled. Keep required ports and the peer-specific blocks in place. Changing only the WireGuard allowed IPs will not add services. The Pi uses only its prepared hosts. New destination IPs require reprovisioning. For fixed cards, never grant ports beyond those prepared on the card. A copied key could still access anything the gateway allows.

## Live sharing

If you expect to add different ports over time, put a small read-only publisher on an always-on machine at Alice’s home. The following example puts it on the Jellyfin server. The service must bind this private address, reach the console over HTTPS and see Bob’s actual WireGuard source IP. Do not use source NAT or an HTTP reverse proxy in front of it. Allow the catalog TCP port on the host firewall from Bob’s dedicated tunnel address only.

```sh
./dist/foothold provision --name bob --out ~/foothold-bob --country US --jellyfin 192.168.20.10 \
  --catalog 192.168.20.10:9477 --boot /Volumes/bootfs --apply
```

On the publisher host, use the matching CLI binary from the bundle and a separate read-only console key. Transfer only `owner.json` securely. The owner file contains a per-household signing key. It has no WireGuard private key or console credential. A single instance serves one household. Assign each instance a distinct IP and port combination.

```sh
export UNIFI_CONSOLE=https://gateway.example.org
export UNIFI_API_KEY_FILE=/path/to/read-only.key
./foothold catalog --owner /path/to/bob/owner.json
```

For systemd, install the matching `dist/foothold-linux-amd64` or `dist/foothold-linux-arm64` as `/usr/local/bin/foothold`, and [the example unit](../examples/foothold-catalog@.service) in `/etc/systemd/system/`. Use a systemd version with `LoadCredential` and the `%d` credential directory specifier. Keep these files root-owned and private.

| File | Contents |
| --- | --- |
| `/etc/foothold/bob.json` | The operator’s `owner.json` for Bob |
| `/etc/foothold/bob.key` | Read-only UniFi key |
| `/etc/foothold/bob.env` | `UNIFI_CONSOLE=https://gateway.example.org` and optionally `UNIFI_CA=/path/to/readable/public-ca.pem` on a separate line |

Run `systemctl daemon-reload` and `systemctl enable --now foothold-catalog@bob.service`. With Bob’s Pi off, `foothold verify --kit ~/foothold-bob` on Alice’s prepared laptop outside her LAN checks both Jellyfin and the signed catalog. Never test with a second copy of a running peer.

The Pi requests a fresh signed list every 30 seconds through WireGuard. The publisher checks the source address and reads the named destination rules. The Pi validates the signature, request challenge, pinned hosts and unique ports. A withdrawal closes the listener and its open streams on the next update. An unavailable or invalid reply pauses extra services after the next poll and its timeout of up to 15 seconds. Jellyfin has a separate path. The publisher can be stopped to suspend live extras, but the gateway is the enforcement point for a device with a copied key.

To share TCP 1883 and 2283, run the same `grant` command as for fixed cards or add both to the UniFi rule alongside 8096 and 9477. Bob can scan the smaller QR to see his services.

## Service directory

The Pi serves its directory on HTTP port 80 after leaving setup mode. The CLI, setup handoff and smaller QR give Bob the complete address. The local hostname and numeric IP both work. When Bob visits by IP, the links use that IP so clients without mDNS can still open apps. The old TV address on port 8096 still works. Existing cards need an updated kit and first-boot configuration to add the port 80 listener.

The default entries use these conventions. Override a port’s label if your service differs.

| TCP port | Entry | Action |
| --- | --- | --- |
| 8096 | Jellyfin | Open when the library responds |
| 2283 | [Immich](https://docs.immich.app/overview/quick-start/) | Open via HTTP |
| 8123 | [Home Assistant](https://www.home-assistant.io/getting-started/onboarding/) | Open via HTTP |
| 1883 or 8883 | MQTT or MQTT over TLS | Copy host and port |
| Other | TCP and the port number | Copy host and port |

For custom services, repeat `--service 'PORT=PROTOCOL:Display name'` on `provision`. Use `http` or `https` for a browser link and `tcp` for a copy button. Only the Pi’s own host and port are used. HTTPS requires the service certificate to match the name used by Bob.

```sh
./dist/foothold provision --name bob --out ~/foothold-bob --country US --jellyfin 192.168.20.10 \
  --allow 3000,1883 --service '3000=http:Family recipes' --service '1883=tcp:Home sensors'
```

Adding a label alone never grants access. On a fixed card the corresponding port must also be allowed or reserved. For live cards you can label a new port later by running the publisher with `foothold catalog --owner ~/foothold-bob/owner.json --service '3000=http:Family recipes'`. Keep that option on the publisher command for future restarts. The publisher signs only labels for active ports. Older publishers and clients continue to exchange port lists.

The browser refreshes every 15 seconds while visible. The Pi updates its local snapshot every 30 seconds. Live mode shows the latest signed grants with working local listeners, even if an upstream application is briefly down. Fixed mode has no live policy feed. When somebody opens the page, it checks only prepared, bound destinations through WireGuard, once per snapshot. It opens and closes a TCP connection without sending application data. Blocked or unreachable destinations are hidden. Apps still handle sign-in. Jellyfin uses its existing health check in both modes.

## Failures and retirement

- Foothold installs peer-specific IPv4 blocks in both directions across the current zone inventory, then adds exact TCP allows ahead of the blocks. It rechecks policy contents and ordering before creating a new peer and again afterward. Inspect effective traffic and logs before handoff. Recheck isolation whenever you change zones or controller versions.
- A controller error triggers best-effort rollback. The private `owner.json` records progress. When the peer’s existence is uncertain or an imported peer may still be active, restrictions can remain. Check the peer name, address and public key plus every named policy before a retry. Never use a kit that stopped before `ready`.
- A card error after gateway verification leaves the kit intact. Retry `./dist/foothold write --kit ~/foothold-bob --boot /Volumes/bootfs --apply` on a fresh volume. For a completed image and failed flash, use Imager on that private image. Avoid duplicate active copies.
- To retire a household, revoke its client on UniFi first and confirm its traffic stops. Stop the publisher, remove that household’s specific allow rules, then its blocks. Keep the address unused until cleanup is complete. Wipe or securely retain copies of the kit and card. For a missing card, rotate any exposed credentials.

## Offline setup

If the firewall API is unavailable, create a dedicated WireGuard peer and restrict it manually. Permit TCP to the Jellyfin server on 8096 with return traffic, deny other destinations including the gateway and internet, and deny new inbound connections to the peer. Verify the rules. Export the client from [UniFi](https://help.ui.com/hc/en-us/articles/115005445768-UniFi-Gateway-WireGuard-VPN-Server).

```sh
./dist/foothold verify --peer ~/Downloads/bob.conf --jellyfin 192.168.20.10
./dist/foothold prepare --peer ~/Downloads/bob.conf --jellyfin 192.168.20.10 \
  --country US --out ~/foothold-kit
./dist/foothold write --kit ~/foothold-kit --boot /Volumes/bootfs --apply
```

`prepare` works offline with either Jellyfin or [one HTTP app](#one-web-app). The separate `verify` command uses the tunnel. Print `~/foothold-kit/card.html` privately. The [phone and TV instructions](setup.md#connect-at-the-tv) are the same.
