# Hardware acceptance checklist

Software tests do not certify a Pi radio, the captive network assistant, gateway policy or playback. Run the following with two consenting households or two isolated lab networks. Use a dedicated test peer and a limited Jellyfin account. Keep a revocation path on the library gateway.

Record Pi model, image date and architecture, power supply, UniFi Network and gateway versions, Jellyfin version, iOS version, TV model, app version and results. Omit secrets, public addresses and playback URLs.

| Check | Expected observation |
| --- | --- |
| Console and disk | Compare the preview to a dedicated test site. Check both directions on every zone pair. Confirm unrelated rules retain their order. Record card reader identity, safe ejection and the outcome of Imager verification. |
| Outside-network check | With the Pi off, `foothold verify --kit ~/foothold-bob` reaches the expected server and the live catalog when configured. Confirm the gateway denies other destinations with isolated lab services and firewall logs. |
| Fresh boot | A unique WPA2 SSID matching the printed card appears without known Wi-Fi or an Ethernet cable. No download is required. |
| Phone | The large code joins the setup AP. The phone receives a 10.77.0.x lease. Captive HTTP opens setup or `http://10.77.0.1/` works manually. |
| Network picker | Check that the expected 2.4 GHz WPA2 Personal network appears once despite multiple access points. Check a name with punctuation. Select **Other network…** to type a name. Try a Wi-Fi QR for a listed network. Confirm that the list refreshes after a failed join and the phone stays connected while using the form. |
| Recovery | An incorrect test password drops the AP, then brings it back with a retry notice. A valid QR image or pasted password completes the next attempt. |
| Handoff | Setup disappears. The Pi gets a private LAN lease. No Foothold DHCP, captive DNS or setup page runs on the household LAN. |
| Local name | Compare the name on the card and setup handoff with the Pi hostname. On a phone with mDNS, open the small QR link and confirm the address belongs to this Pi. Repeat after a reboot and Wi-Fi reset. |
| TV | On the same subnet, a Jellyfin client discovers the correct server. The smaller code opens the home page and **Connect a TV to Jellyfin** shows the Pi address. Verify `:8096/tv` still works. Verify manual entry even when discovery works. |
| Playback | Sign in, play a representative direct-play title for at least 15 minutes, seek forward and back, change subtitles and resume after stop. Record bitrate, dropped frames and stalls. Test a server-transcoded title separately. |
| Directory | Open the root URL by hostname and IP. Test a browser link, MQTT copy and manual selection on the phone. Verify that a reserved but blocked port stays hidden. Change a live grant and confirm the list updates without collapsing the TV instructions. |
| Extra ports | Check that the portal requires agreement. On a fresh card with reserved ports, verify the app cannot reach the service before Alice’s grant. Apply 1883 and 2283 and confirm both apps work using the Pi’s address. Remove one grant and verify new sessions fail for only that service. |
| Live rules | Add a previously unplanned high port on a pinned host in UniFi. Check the numeric address on the Pi’s TV page. Remove it during a test stream and verify disconnection on the next update. Stop the catalog and check that extra services close while Jellyfin continues. |
| Outage | Disconnect the test server or disable the test peer. New discovery replies stop after the health check. The setup AP stays closed. Restore the service and confirm playback recovers. |
| Restart and reset | A power cycle rejoins saved Wi-Fi. Booting with the `foothold-reset` marker restores setup, consumes the marker and keeps the original peer. |
| Retire | Remove the test client from UniFi, confirm access ends and wipe or securely retain the card and any exports. |

Repeat on a Zero W with 32-bit Lite and a Zero 2 W with the chosen 32-bit or 64-bit Lite image. A single radio receives and retransmits each stream. Budget for Wi-Fi airtime, VPN CPU cost and the server home's upload speed. No bitrate or resolution is guaranteed.

## Setup scan

The Pi gives NetworkManager up to ten seconds to scan before starting the setup access point. It lists at most 64 compatible names, strongest first. A failed join triggers another scan while the access point is down. Refreshing the form uses the same list so the single radio can keep serving the phone. If the scan fails or finds no matches, try manual entry or a Wi-Fi QR image. A normal boot with saved credentials skips this setup scan.

## Original Zero W

On the original Zero W, 32-bit Trixie can [fail to start a secured hotspot](https://github.com/raspberrypi/linux/issues/7247) when the radio tries to install a protected management frame key. For this model alone, the temporary AP uses WPA2 Personal with CCMP and sets NetworkManager’s [PMF setting](https://networkmanager.dev/docs/api/latest/nm-settings-nmcli.html) to disabled. The home profile retains the system default. Verify both manual entry and the printed QR on a real phone. Seeing the SSID alone does not confirm that a phone can associate.

After powering down, check `foothold-status.txt` on the boot volume if needed. It records only the last setup stage, such as AP startup or a failed home Wi-Fi join. A saved home profile does not prove that the WireGuard peer is connected. Confirm the local page and an application response separately.

For a lab image with an explicitly configured local operator, inspect `cloud-init status --long`, `systemctl status foothold-wifi foothold` and `journalctl -b -u foothold-wifi -u foothold`. The stock kit has no enabled remote login. Keep diagnostic logs private.
