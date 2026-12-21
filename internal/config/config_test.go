package config

import (
	"encoding/json"
	"net/netip"
	"regexp"
	"strings"
	"testing"
)

const sample = `# Fixture only
[Interface]
PrivateKey = AQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQE=
Address = 10.0.99.5/32, fd00::1/128
DNS = 192.168.12.1
MTU = 1420
[Peer]
PublicKey = AgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgI=
AllowedIPs = 0.0.0.0/0, ::/0
Endpoint = vpn.example.org:51820
PersistentKeepalive = 25
`

func TestProfile(t *testing.T) {
	const media = "192.168.12.3"
	c, err := Parse(strings.NewReader(strings.ReplaceAll(sample, "\n", "\r\n")), media)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(c)
	if c.Address.String() != "10.0.99.5" || c.Media.String() != media || strings.Contains(string(data), "0.0.0.0/0") || strings.Contains(string(data), "192.168.12.1") {
		t.Fatal("imported unrelated settings")
	}
	for _, invalid := range []string{
		sample + "[Peer]\n", sample + "Endpoint = vpn2.example.org:123\n",
		sample + "PostUp = SecretText", sample + "PresharedKey = SecretText",
		strings.Replace(sample, "0.0.0.0/0", "10.0.0.0/8", 1),
		strings.Replace(sample, "51820", "0", 1),
		strings.Replace(sample, "vpn.example.org", "hostname;SecretText", 1),
		strings.Replace(sample, "10.0.99.5", "127.0.0.1", 1),
		strings.Replace(sample, "PrivateKey", "Private", 1),
		sample + strings.Repeat(" ", 65536),
	} {
		_, err := Parse(strings.NewReader(invalid), media)
		if err == nil || strings.Contains(err.Error(), "SecretText") {
			t.Fatal("accepted unsafe profile or echoed input")
		}
	}
	for _, m := range []string{"127.0.0.1", "8.8.8.8", "192.168.12.3:8096", "10.0.99.5", "169.254.169.254", "::1", "media.home"} {
		if _, err := Parse(strings.NewReader(sample), m); err == nil {
			t.Fatal("allowed", m)
		}
	}
}
func TestSetup(t *testing.T) {
	a, err := NewSetup("us")
	if err != nil || a.Country != "US" {
		t.Fatal("invalid setup")
	}
	b, _ := NewSetup("US")
	if a.Password == b.Password {
		t.Fatal("shared setup password")
	}
	if _, err := NewSetup("ZZ"); err == nil {
		t.Fatal("accepted unknown country")
	}
	if _, err := NewSetup("US\nx"); err == nil {
		t.Fatal("accepted invalid country")
	}
}

func TestSetupWords(t *testing.T) {
	word := regexp.MustCompile("^[a-z]{4}$")
	dict := make(map[string]bool)
	for _, w := range strings.Fields(setupWords) {
		if !word.MatchString(w) || dict[w] {
			t.Fatalf("bad or duplicated setup word %q", w)
		}
		dict[w] = true
	}
	if len(dict) != 1024 {
		t.Fatalf("expected 1024 words, got %d", len(dict))
	}
	for range 64 {
		s, err := NewSetup("US")
		parts := strings.Split(s.Password, ".")
		if err != nil || len(parts) != 3 {
			t.Fatal("expected three dot-separated groups")
		}
		for _, pair := range parts {
			if len(pair) != 8 || !dict[pair[:4]] || !dict[pair[4:]] {
				t.Fatal("unexpected setup password format")
			}
		}
	}
	s := Setup{ID: "calm-fox", Country: "US", Password: "ABCDEFGHIJKLMNOP"}
	if s.Validate() != nil {
		t.Fatal("legacy card rejected")
	}
	for _, bad := range []string{"", "snowfern", "snowfern.moonkite", "snowfern.moonkite.rainbel0", "snowfern;moonkite.rainbell", "snowfern.moonkite.rainbell\n"} {
		s.Password = bad
		if s.Validate() == nil {
			t.Fatal("accepted invalid setup password")
		}
	}
}

func TestExclusiveWebOrigin(t *testing.T) {
	tunnel, err := Parse(strings.NewReader(sample), "192.168.1.12")
	if err != nil {
		t.Fatal(err)
	}
	app := WebApp{Port: 8000, Host: "recipes.example.org", Name: "Recipes"}
	tunnel.Web = &app
	if err := tunnel.Validate(); err != nil || tunnel.Port() != 8000 {
		t.Fatal("invalid web app", err)
	}
	tunnel.Shares.Hosts = []netip.Addr{tunnel.Media}
	if tunnel.Validate() == nil {
		t.Fatal("permitted additional service host")
	}
	for _, host := range []string{"", "recipes.example.org:8000", "https://example.org", "recipes.example.org\r\nBad: value", "../file", "alice@recipes.example.org"} {
		bad := app
		bad.Host = host
		if bad.Validate() == nil {
			t.Errorf("accepted invalid web host %q", host)
		}
	}
	for _, p := range []uint16{0, 80, 443, 8096} {
		bad := app
		bad.Port = p
		if bad.Validate() == nil {
			t.Errorf("accepted reserved port %d", p)
		}
	}
}
