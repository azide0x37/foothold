# Security and trust boundaries

**[Report a vulnerability privately on GitHub](https://github.com/azide0x37/foothold/security/advisories/new).** Share the revision, platform, affected feature, impact and steps using synthetic data. Keep peer files, API keys, setup cards, network lists, QR images and playback URLs private. If you exposed a credential, revoke or rotate it immediately.

During the hardware preview, security fixes target the latest `main`. Rebuild and reimage to pick up changes. See the [release process](docs/releasing.md) for how packages are checked.

Foothold is for a service owner and a receiving household that both opt in. The Pi owner controls the software on the card. Only give Wi-Fi credentials to a device you trust. A dedicated media network that can reach the TV can reduce that trust.

## Network path

```text
Viewing home                                        Library home

TV → Pi LAN IPv4, HTTP 8096  →  WireGuard UDP  →  UniFi → Jellyfin TCP 8096
       ↑         ↑
 local discovery  phone help at /tv
    UDP 7359
```

- During setup the Pi runs a password-protected WPA2 AP, temporary DHCP, captive DNS and HTTP. The setup page checks its host, origin when sent, a per-session form token and request size. It never asks for a Jellyfin or UniFi password. Wi-Fi QR images stay on the phone. The form sends the network name and password over HTTP **inside that setup Wi-Fi**. Keep the unique card private.
- The setup password uses six independent draws from 1,024 four-letter words with Go’s `crypto/rand`. Three pairs give 60 random bits. Older cards use 80 bits encoded in Base32. These temporary passwords are independent of the public name and WireGuard keys. The original Zero W [disables protected management frames only on the setup AP](docs/hardware.md#original-zero-w) to accommodate its radio. Nearby devices could interrupt setup by sending unauthenticated disconnect frames. WPA2-CCMP still protects data frames.
- Anyone on the password-protected setup network can see nearby compatible network names. Foothold keeps the list in memory during setup and escapes names for display. It does not log the scan, send it to the operator or expose it on the service directory.
- The Pi saves a WPA2 key in a root-only file after a successful join. This key grants Wi-Fi access. The boot overlay contains the WireGuard key and setup password. Installation copies them into root-only files and unlinks the temporary JSON files. Flash media may retain deleted data. The operator's original kit remains sensitive.
- The setup service and its DHCP/DNS/HTTP listeners stop before normal use. The media process runs as a systemd dynamic user. It receives its WireGuard profile via `LoadCredential`. No OS VPN interface is created. OS forwarding is disabled. No remote shell or remote management service is added.
- After setup, a separate read-only directory listens on the Pi’s current private Wi-Fi IPv4 address on port 80. The relay gets `CAP_NET_BIND_SERVICE` for this listener. Its unit requests [systemd bind restrictions](https://man7.org/linux/man-pages/man5/systemd.resource-control.5.html) on other privileged ports. Only clients on the same subnet using the Pi’s own hostname or IP can read the directory. Anyone on that subnet can see service labels. Never include secrets in the labels. The directory has no login form, control actions, forwarding parameters or arbitrary destination links.
- The userspace WireGuard peer uses IPv4 /32 routes for the selected hosts only. The Jellyfin HTTP dialer permits the configured media address on TCP 8096. Extra TCP listeners are separate and have one approved destination each. The export's DNS, routes, MTU and keepalive settings are discarded. Hooks, extra peers and out-of-scope media addresses are rejected. The host resolves a configured endpoint name using the viewing household's DNS. There is no direct media dial on tunnel failure.
- The Pi advertises the server only after a successful `/System/Info/Public` response. It answers the local discovery query with the server's identity and **the Pi's LAN URL**. It also substitutes this URL for `LocalAddress` in server-info responses. It rechecks health periodically and restarts on address changes. Extra services can keep running during a Jellyfin outage.
- The Wi-Fi segment and the hop from the UniFi gateway to Jellyfin use HTTP. WireGuard protects the leg between the Pi and gateway. Local devices on the same subnet can open Jellyfin's normal HTTP interface, including its sign-in page. Use trusted networks, non-admin accounts and unique passwords. Do not publish the Pi's ports on a WAN.

## Enforce policy at the library home

The network owner at the viewing home has physical access to the card and can extract its peer key. A copied peer can run different software. Limit its source address on UniFi independently of Foothold. Permit only the intended server addresses and TCP ports. Deny other internal services, gateway administration, other peers and general transit. Prevent new inbound connections from the library home to the viewing household. Verify the effective rules for your gateway version.

Jellyfin sees a single peer address for viewers behind the Pi. Foothold strips client-supplied forwarding headers. Do not make this peer a trusted proxy, grant it passwordless local access or rely on peer IP for individual identity. Configure each viewer's Jellyfin permissions and check local versus remote classification. See [Jellyfin networking](https://jellyfin.org/docs/general/post-install/networking/) and [proxy guidance](https://jellyfin.org/docs/general/post-install/networking/reverse-proxy/).

## Managed sharing

- Keep the local API key on Alice’s side. Use HTTPS with a verified hostname. Make the publisher’s key read-only and keep the write key on the operator’s computer. Keep the entire kit private, including disk images, backups, setup codes, the client private key and the live signing key in `owner.json`. The Pi receives only the public verification key for the catalog.
- Managed mode assumes one stable, dedicated IPv4 tunnel address, correctly assigned zones, an IPv4-only server and no source NAT between the VPN and the publisher. Review the effective policy after provisioning and when adding zones or changing gateway settings. The CLI checks API state. Only a real traffic test can confirm enforcement.
- Everyone on the same private subnet as the Pi can attempt to reach the shared ports. The setup form requires consent for extra sharing. The Pi relays bytes and does not authenticate users or add TLS to the LAN. Use application credentials, access controls and encryption on each service. Check local privileges and anonymous access, especially for MQTT. A TLS client still needs a name matching the actual service certificate. Avoid exposing services which rely on a trusted source IP.
- Fixed mode opens prepared listeners even while the gateway denies their destinations. Removing a port may leave established sessions running. Live mode requires a fresh signed response to a random challenge, and can close existing connections. The publisher verifies the zone and block inventory on startup and reads only the specific allow policies on each poll. It cannot detect every unrelated rule edit. Revoke the peer itself for immediate retirement.
- Use a dedicated blank SD or an unbooted stock volume. `--boot` replaces `user-data` and saves a local backup. The file checks do not establish that every other OS file is pristine. `--erase-disk` combined with `--image` and `--apply` destroys the selected disk’s contents. Verify the OS download and the target first. Operator kits and images must be kept in private, trusted directories.

## Scope and updates

This preview assumes a fresh stock OS, one wlan0 interface, private IPv4, WPA2 Personal, a reachable IPv4 WireGuard endpoint and, for media kits, Jellyfin at the root path on 8096. There is no automatic updater, secure boot or encrypted storage. Reimage for OS and Foothold updates. A Wi-Fi reset leaves WireGuard intact. Revoke the peer and reimage before reuse by a different household.
