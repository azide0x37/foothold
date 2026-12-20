// Package kit creates a private, offline Raspberry Pi OS boot overlay.
package kit

import (
	"bytes"
	"debug/elf"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/azide0x37/foothold/internal/config"
	qrcode "github.com/skip2/go-qrcode"
)

//go:embed assets/*
var assets embed.FS

func bootConfig(s config.Setup) []byte {
	b, _ := assets.ReadFile("assets/user-data")
	return []byte(strings.NewReplacer("@HOST@", s.Host(), "@COUNTRY@", s.Country).Replace(string(b)))
}

func card(s config.Setup) ([]byte, error) {
	png, err := qrcode.Encode("WIFI:T:WPA;S:"+s.SSID()+";P:"+s.Password+";;", qrcode.Medium, 480)
	if err != nil {
		return nil, err
	}
	status, err := qrcode.Encode(s.HomeURL(), qrcode.Medium, 360)
	if err != nil {
		return nil, err
	}
	tpl, err := template.ParseFS(assets, "assets/card.html.tmpl")
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	err = tpl.Execute(&out, struct {
		config.Setup
		Image, Status template.URL
		WordPassword  bool
	}{s, template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(png)), template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(status)), strings.Contains(s.Password, ".")})
	return out.Bytes(), err
}

// Write requires a new directory. If interrupted, never mistake a partial kit
// for a complete one. The printable setup card stays outside the boot partition.
func Write(out, binary string, s config.Setup, t config.Tunnel) error {
	if t.Web != nil {
		s.WebApp = t.Web.Name
		s.Services = fmt.Sprintf("Everyone on this Wi-Fi can open %s on port %d. Only use this on a trusted network. The connection from your device to the Pi uses unencrypted HTTP.", t.Web.Name, t.Port())
	}
	if err := s.Validate(); err != nil {
		return err
	}
	if err := t.Validate(); err != nil {
		return err
	}
	f, err := os.Open(binary)
	if err != nil {
		return err
	}
	defer f.Close()
	arch, err := elf.NewFile(f)
	if err != nil || (arch.Machine != elf.EM_ARM && arch.Machine != elf.EM_AARCH64) {
		return errors.New("expected a Linux ARM footholdd binary from make build")
	}
	html, err := card(s)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(out); !os.IsNotExist(err) {
		return fmt.Errorf("choose an unused output directory: %s", out)
	}
	tmp, err := os.MkdirTemp(filepath.Dir(out), ".foothold-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	boot := filepath.Join(tmp, "bootfs")
	if err := os.Mkdir(boot, 0700); err != nil {
		return err
	}
	setup, err := json.Marshal(s)
	if err != nil {
		return err
	}
	tunnel, err := json.Marshal(t)
	if err != nil {
		return err
	}
	for name, data := range map[string][]byte{
		"card.html": html, "bootfs/user-data": bootConfig(s), "bootfs/setup.json": setup, "bootfs/tunnel.json": tunnel,
	} {
		if err := os.WriteFile(filepath.Join(tmp, name), data, 0600); err != nil {
			return err
		}
	}
	dest, err := os.OpenFile(filepath.Join(boot, "footholdd"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(dest, f)
	if e := dest.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, out)
}
