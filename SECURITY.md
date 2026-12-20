# Trust boundaries

Foothold is for a library owner and a viewing household that both opt in. The Pi owner controls the software on the card. Only give Wi-Fi credentials to a device you trust. A dedicated media network that can reach the TV can reduce that trust.

## Network path

```text
Viewing home                                        Library home

TV → Pi LAN IPv4, HTTP 8096  →  WireGuard UDP  →  UniFi → Jellyfin TCP 8096
       ↑         ↑
 local discovery  phone help at /tv
    UDP 7359
```

- During setup the Pi runs a password-protected WPA2 AP, temporary DHCP, captive DNS and HTTP. The setup page checks its host, origin when sent, a per-session form token and request size. It never asks for a Jellyfin or UniFi password. Wi-Fi QR images stay on the phone. The form sends the network name and password over HTTP **inside that setup Wi-Fi**. Keep the unique card private.
- The Pi saves a WPA2 key in a root-only file after a successful join. This key grants Wi-Fi access. The boot overlay contains the WireGuard key and setup password. Installation copies them into root-only files and unlinks the temporary JSON files. Flash media may retain deleted data. The operator's original kit remains sensitive.
- The setup service and its DHCP/DNS/HTTP listeners stop before normal use. The media process runs as a systemd dynamic user. It receives its WireGuard profile via `LoadCredential`. No OS VPN interface is created. OS forwarding is disabled. No remote shell or remote management service is added.
- The userspace WireGuard peer accepts just the media IPv4 /32. Its TCP dialer permits that address on port 8096 only. The peer's DNS, routes, MTU and keepalive settings are discarded. Hooks, extra peers and out-of-scope media addresses are rejected. The host resolves a configured endpoint name using the viewing household's DNS. There is no direct media dial on tunnel failure.
- The Pi advertises the server only after a successful `/System/Info/Public` response. It answers the local discovery query with the server's identity and **the Pi's LAN URL**. It also substitutes this URL for `LocalAddress` in server-info responses. It checks health periodically and restarts the relay on persistent failure or address change.
- The Wi-Fi segment and the hop from the UniFi gateway to Jellyfin use HTTP. WireGuard protects the leg between the Pi and gateway. Local devices on the same subnet can open Jellyfin's normal HTTP interface, including its sign-in page. Use trusted networks, non-admin accounts and unique passwords. Do not publish the Pi's ports on a WAN.

## Enforce policy at the library home

The network owner at the viewing home has physical access to the card and can extract its peer key. A copied peer can run different software. Limit its source address on UniFi independently of Foothold. Permit the one server and TCP port, deny other internal services, administration, other peers and general transit. Prevent new inbound connections from the library home to the viewing household. Verify the effective rules for your gateway version.

Jellyfin sees a single peer address for viewers behind the Pi. Foothold strips client-supplied forwarding headers. Do not make this peer a trusted proxy, grant it passwordless local access or rely on peer IP for individual identity. Configure each viewer's Jellyfin permissions and check local versus remote classification. See [Jellyfin networking](https://jellyfin.org/docs/general/post-install/networking/) and [proxy guidance](https://jellyfin.org/docs/general/post-install/networking/reverse-proxy/).

## Scope and reporting

This preview assumes a fresh stock OS, one wlan0 interface, private IPv4, WPA2 Personal, a reachable IPv4 WireGuard endpoint and Jellyfin at the root path on 8096. There is no automatic updater, secure boot or encrypted storage. Reimage for OS and Foothold updates. A Wi-Fi reset leaves WireGuard intact. Revoke the peer and reimage before reuse by a different household.

Report problems privately to the project maintainer. Include the affected revision, OS and steps using synthetic data. Never include peer files, Wi-Fi codes, card images, account tokens, setup forms or playback URLs containing tokens.
