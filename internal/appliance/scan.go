package appliance

import (
	"context"
	"encoding/hex"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Scan while the radio is still a station. Once the phone is attached,
// rescanning could interrupt setup. Never log or persist nearby networks.
func scanNetworks(ctx context.Context, ownSSID string) []string {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	// Hex avoids nmcli escaping or re-encoding punctuation, spaces and emoji.
	cmd := exec.CommandContext(ctx, "nmcli", "--terse", "--colors", "no",
		"--fields", "SSID-HEX,FREQ,SIGNAL,RSN-FLAGS", "device", "wifi", "list",
		"ifname", Interface, "--rescan", "yes")
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	data, err := cmd.Output()
	if err != nil {
		return nil // Manual entry and QR import are always available.
	}
	return nearby(string(data), ownSSID)
}

func nearby(output, ownSSID string) []string {
	best := make(map[string]int)
	for line := range strings.SplitSeq(output, "\n") {
		fields := strings.Split(line, ":")
		if len(fields) != 4 || len(fields[0]) > 64 || !slices.Contains(strings.Fields(fields[3]), "psk") {
			continue
		}
		mhz, err := strconv.Atoi(strings.TrimSuffix(fields[1], " MHz"))
		if err != nil || mhz < 2412 || mhz > 2484 {
			continue
		}
		signal, err := strconv.Atoi(fields[2])
		if err != nil || signal < 0 || signal > 100 {
			continue
		}
		b, err := hex.DecodeString(fields[0])
		name := string(b)
		if err != nil || !utf8.Valid(b) || strings.TrimSpace(name) == "" || name == ownSSID ||
			strings.IndexFunc(name, unicode.IsControl) >= 0 {
			continue
		}
		if old, ok := best[name]; !ok || signal > old {
			best[name] = signal
		}
	}
	names := make([]string, 0, len(best))
	for name := range best {
		names = append(names, name)
	}
	slices.SortFunc(names, func(a, b string) int {
		if best[a] == best[b] {
			return strings.Compare(a, b)
		}
		return best[b] - best[a]
	})
	return names[:min(64, len(names))]
}
