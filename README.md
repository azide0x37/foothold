# ![Foothold connecting two homes](docs/two-homes.webp)

**What would you share if you were all on the same Wi-Fi?**

| Friends | Family | Team |
| :--- | :--- | :--- |
| Road trip photos in **Immich** | Home movies on **Jellyfin** | Project links in **Karakeep** |
| Film club picks on **Jellyfin** | Recipes saved in **Karakeep** | Lab sensors in **Home Assistant** |

Keep your apps on your local network and off the public internet. **Take a Pi over and establish a Foothold.**

Give someone a Raspberry Pi Zero W or Zero 2 W configured for the apps you choose. They plug it in and scan the setup card to connect it to their Wi-Fi. The Pi connects back to your UniFi gateway over WireGuard.

They can watch Jellyfin on TV or [browse shared apps](docs/automation.md#service-directory) on their phone without installing a VPN or changing their router. Each app handles sign-in.

[Set up a Pi](docs/setup.md) · [Print the case](https://github.com/azide0x37/foothold/blob/d0542905c33aad236bb8caaa0dd3e957fe4dc617/hardware/pi-zero-case/README.md) · [Share a web app](docs/automation.md#one-web-app)

## At the TV

1. **Join the setup network.** Scan the large code on the card with your phone. Choose the Wi-Fi your TV uses, enter its password and review what will be shared.
2. **Rejoin your Wi-Fi.** Give the Pi a minute to connect. Open Jellyfin on the TV, select the server and sign in.
3. **Open shared services.** Scan the smaller code to open the Pi’s local page. Launch a web app, copy a service address or find the server address for your TV.

<p>
  <a href="docs/screens/sharing.png"><img src="docs/screens/sharing.png" width="32%" alt="Wi-Fi setup with a network selected and permission to share extra services"></a>
  <a href="docs/screens/handoff.png"><img src="docs/screens/handoff.png" width="32%" alt="Reconnecting the phone and opening the local services page"></a>
  <a href="docs/screens/home.png"><img src="docs/screens/home.png" width="32%" alt="Jellyfin, Immich and MQTT with the TV server address expanded"></a>
</p>

## At the server

On macOS or Linux, [download a verified release](docs/setup.md#download-the-tools) or [build from source](docs/setup.md#build-the-tools) with Git, Go 1.26.0+ and Make. [Prepare one card per household](docs/setup.md#prepare-the-card). Each Pi gets a dedicated WireGuard peer and its own firewall rules.

Reserve extra TCP ports to [grant or revoke access later](docs/automation.md#change-access), or use [live sharing](docs/automation.md#live-sharing) to add ports on approved hosts. For a single HTTP app such as Paperless-ngx, [skip Jellyfin](docs/automation.md#one-web-app).

**Use trusted networks.** Anyone on the Pi’s subnet can reach the shared ports. WireGuard encrypts the link between homes. Local HTTP traffic, including sign-in details, travels in plain text. Keep app authentication enabled and restrict the peer at the gateway.

## Set up with an assistant

Open the extracted release or checkout in Codex and try the [Foothold skill](.agents/skills/foothold/SKILL.md). For another assistant, point it to [AGENTS.md](AGENTS.md) and the [command map](docs/agent.json).

> Use $foothold to plan a Zero 2 W for my family. Share Jellyfin now and reserve Immich for later. Show who can connect and how to revoke access. Stop before contacting my gateway or changing anything.

Keep passwords, keys and QR codes out of chat. Enter Wi-Fi details on the phone during setup.

## Print the case

[![The green Foothold case, closed and open to show the Pi Zero, board clips and captive power lead](docs/foothold-case.jpg)](https://github.com/azide0x37/foothold/blob/d0542905c33aad236bb8caaa0dd3e957fe4dc617/hardware/pi-zero-case/README.md)

The snap-fit case holds a headerless Pi and a straight micro-USB plug. Only the cord comes out. Print both halves together with the [three-color A1 mini project](https://github.com/azide0x37/foothold/raw/d0542905c33aad236bb8caaa0dd3e957fe4dc617/hardware/pi-zero-case/v3/Foothold-Trio-A1-mini-0.4.3mf), or choose [embossed or plain STLs](https://github.com/azide0x37/foothold/blob/d0542905c33aad236bb8caaa0dd3e957fe4dc617/hardware/pi-zero-case/README.md).

[Troubleshooting](docs/setup.md#recovery) · [Operator guide](docs/automation.md) · [Security](SECURITY.md) · [Contributing](CONTRIBUTING.md) · [Apache 2.0](LICENSE) · [Notices](THIRD_PARTY.md)
