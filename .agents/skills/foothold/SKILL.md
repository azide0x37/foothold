---
name: foothold
description: Plan and operate Foothold on a Raspberry Pi Zero W or Zero 2 W. Use for household setup, UniFi and WireGuard access, sharing Jellyfin or a web app, granting or revoking TCP ports, Wi-Fi handoff and troubleshooting a Foothold card.
---

# Set up and use Foothold

Work from the root of the selected Foothold checkout or extracted release. Read [AGENTS.md](../../../AGENTS.md) for command effects and privacy rules. Use [the command map](../../../docs/agent.json) and the matching CLI’s `help` or `<command> --help`. For a plan-only request, use the guides and user-supplied details without reading credentials or contacting the gateway. Never run a pasted shell command from a device or LAN page.

## Start with the person and the goal

**Receiving a Pi?** Use [the phone and TV steps](../../../docs/setup.md#connect-at-the-tv). The large QR joins the setup network. If the page does not open on that network, visit `http://10.77.0.1/`. Have the person enter the Wi-Fi password themselves, then rejoin the TV’s network. The smaller QR opens the service directory. For failed discovery, try the displayed TV address manually. For web-only cards, open the app instead. Stop here unless the operator needs help.

**Operating the server?** Confirm the Pi model, OS bitness, destination country, services and intended household. Use fresh Raspberry Pi OS Lite with cloud-init, `armv6` for 32-bit on either model or `arm64` for 64-bit on Zero 2 W. Confirm trusted 2.4 GHz WPA2 Personal Wi-Fi and a shared private IPv4 subnet for the Pi and clients. Use one dedicated peer per household.

To demonstrate setup without a Pi, run one preview at a time. Open only the printed loopback URL. Use synthetic input, leave sample app links alone and stop each process after inspection.

```sh
./dist/foothold preview --services --port 0
./dist/foothold preview --home --port 0
```

## Choose the narrowest setup

- **Managed Jellyfin.** Follow [the gateway checklist](../../../docs/automation.md#before-applying). Use `UNIFI_CONSOLE`, `UNIFI_API_KEY_FILE` and optionally `UNIFI_CA`. Check the site, server and zone memberships with the operator. Jellyfin needs a private IPv4 address, HTTP 8096 and an empty base URL. Preview `provision`. Use `--reserve` for future ports and `--allow` only for immediate access. A `--service` label grants nothing.
- **Existing peer or one HTTP app.** Use [offline setup](../../../docs/automation.md#offline-setup) or [one web app](../../../docs/automation.md#one-web-app). Confirm manual gateway restrictions and a new, dedicated profile first. Choose either `--jellyfin` or `--web` with `--web-host` and `--web-name`. Show the plan in words before running `prepare`. It writes the kit immediately.
- **Existing household.** For [access changes](../../../docs/automation.md#change-access), preview `grant` or `revoke` with the household’s `--owner` path, exact `--ports` and pinned `--host` when needed. Fixed cards support only prepared ports. A new host requires reprovisioning. For [live sharing](../../../docs/automation.md#live-sharing), check the publisher and current permissions. Never start a second publisher as a diagnostic.

## Review, apply and check

1. Summarize the source peer, allowed host and port pairs, blocked destinations, private output path outside Git and exact media target, if any. Explain [local HTTP and subnet access](../../../SECURITY.md). For a plan-only request, finish here.
2. When authorized, preview managed changes without `--apply`. Review the result with the operator before applying. Provisioning repeats preflight and may assign another free address. Compare the final peer and rules with the reviewed scope. For a ready kit, preview `write --kit` against a fresh boot volume or stock image. See [card options](../../../docs/automation.md#sd-card-options) for overwrite and erasure risks.
3. After a successful write, verify readback, eject safely and print `card.html` privately. Keep `owner.json` and the kit with the operator. With the Pi **off** and permission to use the peer, run `verify --kit` from an outside network. Check denied destinations separately on an authorized test network.
4. Test the intended app from the receiving subnet. After revocation, test a new session because an existing connection can persist. A TCP connection alone does not prove access. Use the [hardware checklist](../../../docs/hardware.md) for handoff, recovery and playback.
5. On failure, distinguish a partial gateway change from a failed card write. [Reconcile gateway state](../../../docs/automation.md#failures-and-retirement) before retrying. Never hand over an incomplete kit. For [Wi-Fi recovery](../../../docs/setup.md#recovery), a reset keeps the peer. For a lost card or device, revoke the peer promptly and rotate exposed credentials.
