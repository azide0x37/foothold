package appliance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azide0x37/foothold/internal/portal"
)

func TestWiFiProfile(t *testing.T) {
	data, err := profile(portal.WiFi{SSID: "IEEE", Password: "password"}, false, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"id=foothold-home", "ssid=73;69;69;69;", "method=auto", "autoconnect=true", "psk=f42c6fc52df0ebef9ebb4b90b38a5f902e83fe1b135a70e23aed762e9710a12e"} {
		if !strings.Contains(string(data), line+"\n") {
			t.Error("unexpected profile field", strings.Split(line, "=")[0])
		}
	}
	ap, err := profile(portal.WiFi{SSID: "Name; x", Password: "sample-pass"}, true, "")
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

func TestZeroWSetupCompatibility(t *testing.T) {
	const original = "Raspberry Pi Zero W Rev 1.1\x00"
	for _, tc := range []struct {
		model          string
		ap, workaround bool
	}{
		{original, true, true},
		{original, false, false},
		{"Raspberry Pi Zero 2 W Rev 1.0\x00", true, false},
		{"", true, false},
	} {
		w := portal.WiFi{SSID: "Foothold-calm-fox", Password: "snowfern.moonkite.rainbell"}
		b, err := profile(w, tc.ap, tc.model)
		p := string(b)
		if err != nil || strings.Contains(p, w.Password) ||
			!strings.Contains(p, "key-mgmt=wpa-psk\nproto=rsn;\n") ||
			strings.Contains(p, "pmf=") != tc.workaround ||
			strings.Contains(p, "pmf=1\npairwise=ccmp;\ngroup=ccmp;\npsk=") != tc.workaround {
			t.Fatalf("unexpected security profile for %+v", tc)
		}
	}
}
