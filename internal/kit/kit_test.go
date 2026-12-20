package kit

import (
	"bytes"
	"os/exec"
	"strings"
	"testing"

	"github.com/azide0x37/foothold/internal/config"
)

func TestFirstBoot(t *testing.T) {
	s, err := config.NewSetup("GB")
	if err != nil {
		t.Fatal(err)
	}
	b := bootConfig(s)
	if bytes.Contains(b, []byte(s.Password)) || bytes.Contains(b, []byte("@COUNTRY@")) || bytes.Contains(b, []byte("@HOST@")) {
		t.Fatal("secret in cloud-init or unresolved template variable")
	}
	for _, required := range []string{"#cloud-config", s.Host(), "do_wifi_country GB", "net.ipv4.ip_forward=0", "DynamicUser=yes", "AmbientCapabilities=CAP_NET_BIND_SERVICE", "SocketBindAllow=ipv4:tcp:80", "SocketBindDeny=1-1023", "LoadCredential=tunnel.json:", "rm -- setup.json tunnel.json", "enable --now --no-block foothold-wifi.service"} {
		if !bytes.Contains(b, []byte(required)) {
			t.Fatal("missing", required)
		}
	}
	_, script, ok := strings.Cut(string(b), "runcmd:\n  - |\n")
	if !ok {
		t.Fatal("missing first boot script")
	}
	cmd := exec.Command("sh", "-n")
	cmd.Stdin = strings.NewReader(script)
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if _, err := exec.LookPath("ruby"); err == nil {
		check := exec.Command("ruby", "-ryaml", "-e", `c=YAML.safe_load(STDIN.read); abort unless c.fetch("write_files").size==3 && c.fetch("runcmd").size==1`)
		check.Stdin = bytes.NewReader(b)
		if err := check.Run(); err != nil {
			t.Fatal("invalid cloud-config YAML", err)
		}
	}
	html, err := card(s)
	if err != nil || !bytes.Contains(html, []byte(s.SSID())) || !bytes.Contains(html, []byte("data:image/png;base64,")) || !bytes.Contains(html, []byte(s.HomeURL())) {
		t.Fatal("missing card instructions")
	}
}

func TestWebOnlyCard(t *testing.T) {
	s, err := config.NewSetup("US")
	if err != nil {
		t.Fatal(err)
	}
	s.WebApp = "Paperless-ngx"
	html, err := card(s)
	if err != nil || !bytes.Contains(html, []byte(s.WebApp)) || bytes.Contains(html, []byte("Jellyfin")) || bytes.Contains(html, []byte(" TV")) || !bytes.Contains(html, []byte(s.HomeURL())) {
		t.Fatal("wrong web-only setup card")
	}
}

func TestPasswordHints(t *testing.T) {
	for pass, hint := range map[string]string{
		"ABCDEFGHIJKLMNOP":           "O is always a letter",
		"snowfern.moonkite.rainbell": "lowercase letters and both dots",
	} {
		s := config.Setup{ID: "calm-fox", Password: pass, Country: "US"}
		html, err := card(s)
		if err != nil || !bytes.Contains(html, []byte(hint)) || !bytes.Contains(html, []byte(">"+pass+"</code>")) {
			t.Fatal("missing password or hint on setup card")
		}
	}
}
