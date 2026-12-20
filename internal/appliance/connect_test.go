package appliance

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azide0x37/foothold/internal/config"
	"github.com/azide0x37/foothold/internal/portal"
)

func TestSetupRetryRebootOutageAndReset(t *testing.T) {
	dir := t.TempDir()
	m := manager{profiles: filepath.Join(dir, "run"), saved: filepath.Join(dir, "state", "wifi"), reset: filepath.Join(dir, "reset")}
	m.status = filepath.Join(dir, "foothold-status.txt")
	s, _ := config.NewSetup("US")
	attempts, prompts, scans := 0, 0, 0
	m.scan = func(_ context.Context, own string) []string {
		if _, err := os.Stat(filepath.Join(m.profiles, setupID+".nmconnection")); !os.IsNotExist(err) || own != s.SSID() {
			t.Fatal("must scan before starting the setup network")
		}
		scans++
		if scans == 1 {
			return nil // The portal must still open on scan failure.
		}
		return []string{"Sample"}
	}
	m.run = func(_ context.Context, bin string, args ...string) error {
		text := strings.Join(args, " ")
		if bin != "nmcli" || strings.Contains(text, "secret") || strings.Contains(text, s.Password) {
			t.Fatal("unexpected command or credentials on the command line")
		}
		if strings.Contains(text, "up id "+homeID) {
			attempts++
			if _, err := os.Stat(filepath.Join(m.profiles, setupID+".nmconnection")); !os.IsNotExist(err) {
				t.Fatal("setup profile still present")
			}
			if attempts == 1 || attempts == 4 {
				return errors.New("simulated association failure")
			}
		}
		return nil
	}
	m.collect = func(_ context.Context, iface string, setup config.Setup, retry bool, networks []string) (portal.WiFi, error) {
		prompts++
		if scans != prompts || (prompts == 1 && len(networks) != 0) || (prompts > 1 && (len(networks) != 1 || networks[0] != "Sample")) {
			t.Fatal("portal did not receive its own scan")
		}
		if prompts > 3 || iface != "wlan0" || setup.ID != s.ID || retry != (prompts == 2) {
			t.Fatal("unexpected setup prompt")
		}
		status, err := os.ReadFile(m.status)
		if err != nil || strings.Contains(string(status), "join failed") != retry || strings.Contains(string(status), s.Password) {
			t.Fatal("incorrect boot volume status")
		}
		if _, err := os.Stat(m.saved); !os.IsNotExist(err) {
			t.Fatal("failed credentials persisted")
		}
		return portal.WiFi{SSID: "Sample", Password: "secret-test"}, nil
	}
	if err := m.connect(t.Context(), s); err != nil || attempts != 2 || prompts != 2 {
		t.Fatalf("first boot: %v", err)
	}
	if status, err := os.ReadFile(m.status); err != nil || string(status) != "Home Wi-Fi joined and saved\n" {
		t.Fatal("missing setup completion status")
	}
	if err := m.connect(t.Context(), s); err != nil || attempts != 3 || prompts != 2 {
		t.Fatalf("reboot: %v", err)
	}
	if err := m.connect(t.Context(), s); err == nil || prompts != 2 || scans != 2 {
		t.Fatal("outage reopened setup")
	}
	if err := os.WriteFile(m.reset, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := m.connect(t.Context(), s); err != nil || prompts != 3 || attempts != 5 {
		t.Fatalf("physical reset: %v", err)
	}
	if _, err := os.Stat(m.reset); !os.IsNotExist(err) {
		t.Fatal("reset marker not consumed")
	}
}

// Linux CI parses the profiles using NetworkManager's real, offline keyfile reader.
func TestNetworkManagerOffline(t *testing.T) {
	if _, err := exec.LookPath("nmcli"); err != nil {
		t.Skip("nmcli not installed")
	}
	for _, ap := range []bool{true, false} {
		p, err := profile(portal.WiFi{SSID: "Test; Home", Password: "test-fixture"}, ap, "Raspberry Pi Zero W Rev 1.1")
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("nmcli", "--offline", "connection", "modify", "connection.interface-name", Interface)
		cmd.Stdin = bytes.NewReader(p)
		if err := cmd.Run(); err != nil {
			t.Fatal("NetworkManager rejected generated profile", err)
		}
	}
}
