// Package appliance owns two dedicated NetworkManager profiles on a fresh Pi.
package appliance

import (
	"context"
	"crypto/pbkdf2"
	"crypto/sha1"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/azide0x37/foothold/internal/config"
	"github.com/azide0x37/foothold/internal/portal"
	"github.com/azide0x37/foothold/internal/setupnet"
)

const (
	Interface  = "wlan0"
	setupID    = "foothold-setup"
	homeID     = "foothold-home"
	profileDir = "/run/NetworkManager/system-connections"
	stateDir   = "/var/lib/foothold"
	saved      = stateDir + "/wifi.nmconnection"
)

func profile(w portal.WiFi, ap bool, model string) ([]byte, error) {
	if err := w.Validate(); err != nil {
		return nil, err
	}
	// WPA2's standard PSK format. Treat the derived key as a password equivalent.
	key, err := pbkdf2.Key(sha1.New, w.Password, []byte(w.SSID), 4096, 32)
	if err != nil {
		return nil, err
	}
	// NetworkManager accepts a decimal byte list for arbitrary SSIDs. No user
	// input is interpreted as keyfile syntax, a command argument or shell text.
	var ssid strings.Builder
	for _, b := range []byte(w.SSID) {
		fmt.Fprintf(&ssid, "%d;", b)
	}
	id, mode, auto, ipv4 := homeID, "infrastructure", true, "method=auto\nmay-fail=false"
	security := ""
	if ap {
		id, mode, auto, ipv4 = setupID, "ap\nchannel=6", false, "method=manual\naddress1="+config.SetupIP+"/24\nnever-default=true"
		// Trixie's AP can advertise an SSID but fail while installing its
		// management key on the original Zero W (raspberrypi/linux#7247).
		// Keep WPA2-CCMP. Never disable PMF for the recipient's Wi-Fi.
		if strings.HasPrefix(model, "Raspberry Pi Zero W Rev ") {
			security = "pmf=1\npairwise=ccmp;\ngroup=ccmp;\n"
		}
	}
	return []byte(fmt.Sprintf(`[connection]
id=%s
type=wifi
interface-name=%s
autoconnect=%t
autoconnect-retries=0

[wifi]
ssid=%s
mode=%s
band=bg
powersave=2

[wifi-security]
key-mgmt=wpa-psk
proto=rsn;
%spsk=%x

[ipv4]
%s

[ipv6]
method=disabled
`, id, Interface, auto, ssid.String(), mode, security, key, ipv4)), nil
}

func run(ctx context.Context, bin string, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, 55*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	// Do not forward NetworkManager diagnostics that might include Wi-Fi details.
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s failed: %w", bin, args[0], err)
	}
	return nil
}

func atomicFile(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".foothold-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

type manager struct {
	profiles, saved, reset string
	model, status          string
	run                    func(context.Context, string, ...string) error
	scan                   func(context.Context, string) []string
	collect                func(context.Context, string, config.Setup, bool, []string) (portal.WiFi, error)
}

func (m manager) activate(ctx context.Context, id string, data []byte) error {
	path := filepath.Join(m.profiles, id+".nmconnection")
	if err := atomicFile(path, data); err != nil {
		return err
	}
	if err := m.run(ctx, "nmcli", "connection", "load", path); err != nil {
		return err
	}
	return m.run(ctx, "nmcli", "--wait", "40", "connection", "up", "id", id, "ifname", Interface)
}

func (m manager) forget(ctx context.Context, id string) error {
	// Stop NetworkManager retries before reusing the one radio.
	err := m.run(ctx, "nmcli", "connection", "delete", "id", id)
	e := os.Remove(filepath.Join(m.profiles, id+".nmconnection"))
	if e != nil && !os.IsNotExist(e) {
		return e
	}
	if err != nil {
		return m.run(ctx, "nmcli", "connection", "reload")
	}
	return nil
}

// Once paired, an outage alone must never re-open the portal. Physical access
// to the card (a reset marker) or the local console is needed for new Wi-Fi.
func WiFi(ctx context.Context, s config.Setup) error {
	model, _ := os.ReadFile("/proc/device-tree/model")
	m := manager{profiles: profileDir, saved: saved, reset: "/boot/firmware/foothold-reset",
		model: string(model), status: "/boot/firmware/foothold-status.txt", run: run, scan: scanNetworks, collect: setupnet.Collect}
	return m.connect(ctx, s)
}

// Keep only the last setup stage on the removable FAT volume. Never write
// nmcli output, network identifiers or credentials. Read-only boot is fine.
func (m manager) stage(label string) {
	if m.status == "" {
		return
	}
	line := label + "\n"
	if prev, err := os.ReadFile(m.status); err == nil && string(prev) == line {
		return
	}
	_ = atomicFile(m.status, []byte(line))
}

func (m manager) connect(ctx context.Context, s config.Setup) error {
	if err := s.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(m.profiles, 0700); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(m.saved), 0700); err != nil {
		return err
	}
	if err := m.run(ctx, "nmcli", "radio", "wifi", "on"); err != nil {
		return err
	}
	if _, err := os.Stat(m.reset); err == nil {
		if err := m.forget(ctx, homeID); err != nil {
			return err
		}
		if err := os.Remove(m.saved); err != nil && !os.IsNotExist(err) {
			return err
		}
		if err := os.Remove(m.reset); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	existing, err := os.ReadFile(m.saved)
	if err == nil {
		return m.activate(ctx, homeID, existing)
	}
	if !os.IsNotExist(err) {
		return err
	}
	if err := m.forget(ctx, homeID); err != nil {
		return err
	}
	ap, err := profile(portal.WiFi{SSID: s.SSID(), Password: s.Password}, true, m.model)
	if err != nil {
		return err
	}
	for retry := false; ctx.Err() == nil; retry = true {
		networks := m.scan(ctx, s.SSID())
		if err := m.activate(ctx, setupID, ap); err != nil {
			m.stage("Setup access point failed to start")
			return err
		}
		if retry {
			m.stage("Home Wi-Fi join failed. Setup access point restarted")
		} else {
			m.stage("Setup access point started")
		}
		w, err := m.collect(ctx, Interface, s, retry, networks)
		cleanup := m.forget(ctx, setupID)
		if err != nil || cleanup != nil {
			m.stage("Setup portal or access point cleanup failed")
			return errors.Join(err, cleanup)
		}
		home, err := profile(w, false, m.model)
		if err != nil {
			return err
		}
		if err := m.activate(ctx, homeID, home); err != nil {
			if err := m.forget(ctx, homeID); err != nil {
				return err
			}
			continue
		}
		if err := atomicFile(m.saved, home); err != nil {
			m.stage("Could not save home Wi-Fi")
			return err
		}
		m.stage("Home Wi-Fi joined and saved")
		return nil
	}
	return ctx.Err()
}
