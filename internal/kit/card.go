package kit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The mounted FAT writer never opens a block device. It accepts a dedicated
// Raspberry Pi OS boot root with a stock cloud-init layout only.
var payload = []string{"footholdd", "setup.json", "tunnel.json", "user-data"}

func regular(path string) error {
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() {
		return fmt.Errorf("expected regular file %s", path)
	}
	return nil
}

func CheckBoot(root string) error {
	st, err := os.Lstat(filepath.Clean(root))
	if err != nil || !st.IsDir() || !filepath.IsAbs(root) || filepath.Clean(root) == "/" {
		return errors.New("--boot must be the absolute path of a mounted Raspberry Pi OS boot partition")
	}
	if err := checkPrivateDir(filepath.Clean(root)); err != nil {
		return err
	}
	for _, name := range []string{"config.txt", "cmdline.txt", "meta-data", "network-config", "user-data"} {
		if err := regular(filepath.Join(root, name)); err != nil {
			return err
		}
	}
	for _, name := range []string{"footholdd", "setup.json", "tunnel.json", "foothold-reset", "ssh", "ssh.txt", "firstrun.sh"} {
		if _, err := os.Lstat(filepath.Join(root, name)); !os.IsNotExist(err) {
			return fmt.Errorf("use a fresh SD card, found %s", name)
		}
	}
	old, err := os.ReadFile(filepath.Join(root, "user-data"))
	if err != nil || len(old) > 256<<10 {
		return errors.New("cannot back up boot user-data")
	}
	for _, line := range strings.Split(string(old), "\n") {
		if strings.Contains(line, "foothold-wifi.service") {
			return errors.New("card already provisioned")
		}
	}
	return nil
}

func checkFile(path string, want []byte) error {
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, want) {
		return fmt.Errorf("readback failed for %s", filepath.Base(path))
	}
	return nil
}

func writeExclusive(path string, buf []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if n, e := f.Write(buf); e != nil {
		err = e
	} else if n != len(buf) {
		err = io.ErrShortWrite
	}
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = checkFile(path, buf)
	}
	if err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}

// CheckReady refuses incomplete managed kits, including a lost owner record.
func CheckReady(kit string) error {
	for _, name := range payload {
		if err := regular(filepath.Join(kit, "bootfs", name)); err != nil {
			return err
		}
	}
	b, err := os.ReadFile(filepath.Join(kit, "owner.json"))
	if os.IsNotExist(err) {
		// Only managed kits pin hosts, even for Jellyfin by itself.
		var t struct{ Shares struct{ Hosts []string } }
		data, e := os.ReadFile(filepath.Join(kit, "bootfs", "tunnel.json"))
		if e == nil && json.Unmarshal(data, &t) == nil && len(t.Shares.Hosts) == 0 {
			return nil
		}
		return errors.New("missing managed kit record or unreadable tunnel")
	}
	var o struct{ Status string }
	if err != nil || json.Unmarshal(b, &o) != nil || o.Status != "ready" {
		return errors.New("managed kit has no confirmed gateway policy")
	}
	return nil
}

// Install commits user-data last. Before the final rename, no partial copy
// can execute on boot. The original is kept only in the private operator kit.
func Install(kit, root string) (err error) {
	if err = checkPrivateDir(filepath.Clean(kit)); err != nil {
		return err
	}
	if err = CheckReady(kit); err != nil {
		return err
	}
	if err = CheckBoot(root); err != nil {
		return err
	}
	contents := map[string][]byte{}
	for _, name := range payload {
		path := filepath.Join(kit, "bootfs", name)
		if err = regular(path); err != nil {
			return err
		}
		data, e := os.ReadFile(path)
		if e != nil || len(data) == 0 {
			return fmt.Errorf("empty or unreadable %s", name)
		}
		contents[name] = data
	}
	if !bytes.HasPrefix(contents["user-data"], []byte("#cloud-config")) || !bytes.Contains(contents["user-data"], []byte("foothold-wifi.service")) {
		return errors.New("invalid first-boot settings")
	}
	target := filepath.Join(root, "user-data")
	original, e := os.ReadFile(target)
	if e != nil {
		return e
	}
	backup := filepath.Join(kit, "original-user-data")
	if e = writeExclusive(backup, original); e != nil {
		if !os.IsExist(e) || regular(backup) != nil || checkFile(backup, original) != nil {
			return fmt.Errorf("cannot safely preserve existing user-data: %w", e)
		}
	}
	var created []string
	committed := false
	tmp := filepath.Join(root, ".foothold-user-data.tmp")
	defer func() {
		if err == nil {
			return
		}
		if committed {
			if e := writeExclusive(tmp, original); e != nil {
				err = errors.Join(err, e)
				return
			}
			if e := os.Rename(tmp, target); e != nil {
				err = errors.Join(err, e)
				return
			}
		}
		for _, p := range slices.Backward(created) {
			if e := os.Remove(p); e != nil && !os.IsNotExist(e) {
				err = errors.Join(err, e)
			}
		}
	}()
	for _, name := range payload {
		path := filepath.Join(root, name)
		if name == "user-data" {
			path = tmp
		}
		if err = writeExclusive(path, contents[name]); err != nil {
			return err
		}
		created = append(created, path)
	}
	if err = checkFile(target, original); err != nil {
		return err
	}
	if err = os.Rename(tmp, target); err != nil {
		return err
	}
	committed = true
	for _, name := range payload {
		if err = checkFile(filepath.Join(root, name), contents[name]); err != nil {
			return err
		}
	}
	return nil
}
