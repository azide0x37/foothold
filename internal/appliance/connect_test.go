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
	s, _ := config.NewSetup("US")
	attempts, prompts := 0, 0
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
	m.collect = func(_ context.Context, iface string, setup config.Setup, retry bool) (portal.WiFi, error) {
		prompts++
		if prompts > 3 || iface != "wlan0" || setup.ID != s.ID || retry != (prompts == 2) {
			t.Fatal("unexpected setup prompt")
		}
		if _, err := os.Stat(m.saved); !os.IsNotExist(err) {
			t.Fatal("failed credentials persisted")
		}
		return portal.WiFi{SSID: "Sample", Password: "secret-test"}, nil
	}
	if err := m.connect(t.Context(), s); err != nil || attempts != 2 || prompts != 2 {
		t.Fatalf("first boot: %v", err)
	}
	if err := m.connect(t.Context(), s); err != nil || attempts != 3 || prompts != 2 {
		t.Fatalf("reboot: %v", err)
	}
	if err := m.connect(t.Context(), s); err == nil || prompts != 2 {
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
		p, err := profile(portal.WiFi{SSID: "Test; Home", Password: "test-fixture"}, ap)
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
