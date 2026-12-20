package appliance

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestNearby(t *testing.T) {
	const own = "Foothold-calm-fox"
	const unusual = " A:B \\ & 🏡 "
	var sample strings.Builder
	row := func(name string, frequency, signal int, flags string) {
		fmt.Fprintf(&sample, "%X:%d MHz:%d:%s\n", name, frequency, signal, flags)
	}
	row("Home", 2412, 10, "psk")
	row(unusual, 2437, 77, "pair_ccmp group_ccmp psk sae")
	row("Home", 2462, 93, "psk")
	row("home", 2412, 43, "psk")
	row("Alpha", 2412, 43, "psk")
	row("Only 5", 5180, 99, "psk")
	row("Open", 2412, 95, "(none)")
	row("Office", 2412, 94, "pair_ccmp 802.1X")
	row("WPA3", 2412, 91, "sae")
	row("Bad flags", 2412, 92, "notpsk")
	row("Bad signal", 2412, 123, "psk")
	for _, name := range []string{own, "", "   ", "bad\x00", "a\nB", "\xff", strings.Repeat("x", 33)} {
		row(name, 2412, 100, "psk")
	}
	sample.WriteString("ABC:2412 MHz:80:psk\nXX:2412 MHz:82:psk\nmalformed\n")
	if got := nearby(sample.String(), own); !slices.Equal(got, []string{"Home", unusual, "Alpha", "home"}) {
		t.Fatalf("unexpected scan results %q", got)
	}
	sample.Reset()
	for i := range 90 {
		row(fmt.Sprintf("Test %02d", i), 2412, i, "psk")
	}
	if n := nearby(sample.String(), own); len(n) != 64 || n[0] != "Test 89" || n[63] != "Test 26" {
		t.Fatal("expected strongest 64 networks")
	}
}

func TestScanCommand(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	fake := `#!/bin/sh
test "$LC_ALL" = C || exit 2
test "$*" = "--terse --colors no --fields SSID-HEX,FREQ,SIGNAL,RSN-FLAGS device wifi list ifname wlan0 --rescan yes" || exit 3
echo "486F6D65:2437 MHz:90:pair_ccmp group_ccmp psk"
exit "$SCAN_EXIT"
`
	if err := os.WriteFile(filepath.Join(dir, "nmcli"), []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SCAN_EXIT", "0")
	if got := scanNetworks(t.Context(), "Foothold-test"); !slices.Equal(got, []string{"Home"}) {
		t.Fatal("scan command failed")
	}
	t.Setenv("SCAN_EXIT", "1")
	if got := scanNetworks(t.Context(), "Foothold-test"); len(got) != 0 {
		t.Fatal("used partial output on error")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if scanNetworks(ctx, "Foothold-test") != nil {
		t.Fatal("did not cancel scan")
	}
}
