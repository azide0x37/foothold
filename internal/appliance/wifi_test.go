package appliance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azide0x37/foothold/internal/portal"
)

func TestWiFiProfile(t *testing.T) {
	data, err := profile(portal.WiFi{SSID: "IEEE", Password: "password"}, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"id=foothold-home", "ssid=73;69;69;69;", "method=auto", "autoconnect=true", "psk=f42c6fc52df0ebef9ebb4b90b38a5f902e83fe1b135a70e23aed762e9710a12e"} {
		if !strings.Contains(string(data), line+"\n") {
			t.Error("unexpected profile field", strings.Split(line, "=")[0])
		}
	}
	ap, err := profile(portal.WiFi{SSID: "Name; x", Password: "sample-pass"}, true)
	if err != nil || !strings.Contains(string(ap), "mode=ap\n") || !strings.Contains(string(ap), "address1=10.77.0.1/24") ||
		strings.Contains(string(ap), "sample-pass") || strings.Contains(string(ap), "shared") || strings.Contains(string(ap), "Name; x") {
		t.Fatal("incorrect setup profile")
	}
	dest := filepath.Join(t.TempDir(), "saved.nmconnection")
	if err := atomicFile(dest, data); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dest)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("saved profile is not private")
	}
}
