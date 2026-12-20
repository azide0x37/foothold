package kit

import (
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func testKit(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	dir := t.TempDir()
	for _, f := range []string{"config.txt", "cmdline.txt", "meta-data", "network-config", "user-data"} {
		if err := os.WriteFile(filepath.Join(root, f), []byte("#cloud-config\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "bootfs"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range payload {
		if err := os.WriteFile(filepath.Join(dir, "bootfs", name), []byte("#cloud-config\n# foothold-wifi.service\n# "+name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "bootfs", "tunnel.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	return root, dir
}

func TestInterruptedBootWrite(t *testing.T) {
	root, dir := testKit(t)
	tmp := filepath.Join(root, ".foothold-user-data.tmp")
	if err := os.WriteFile(tmp, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if Install(dir, root) == nil {
		t.Fatal("overwrote existing file")
	}
	if CheckBoot(root) != nil || checkFile(tmp, []byte("keep")) != nil || checkFile(filepath.Join(root, "user-data"), []byte("#cloud-config\n")) != nil {
		t.Fatal("did not roll back failed payload installation")
	}
	if err := os.Remove(tmp); err != nil {
		t.Fatal(err)
	}
	if err := Install(dir, root); err != nil {
		t.Fatal(err)
	}
	if err := checkFile(filepath.Join(dir, "original-user-data"), []byte("#cloud-config\n")); err != nil {
		t.Fatal(err)
	}
	if err := Install(dir, root); err == nil {
		t.Fatal("accepted already provisioned boot volume")
	}
	link := filepath.Join(t.TempDir(), "link")
	fresh, _ := testKit(t)
	if err := os.Symlink(fresh, link); err != nil {
		t.Fatal(err)
	}
	if CheckBoot(link) == nil {
		t.Fatal("accepted boot symlink")
	}
	for _, s := range []string{"/dev/disk0", "/dev/disk2s1", "/dev/rdisk3", "/dev/sda", ""} {
		if _, err := identify(t.Context(), s); err == nil {
			t.Fatal("accepted unsafe disk", s)
		}
	}
}

func TestImageWithDisposableFAT(t *testing.T) {
	if _, err := exec.LookPath("mformat"); err != nil {
		t.Skip("mtools unavailable")
	}
	root, dir := testKit(t)
	file := filepath.Join(t.TempDir(), "fresh OS.img")
	f, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	mbr := make([]byte, 512)
	mbr[510] = 0x55
	mbr[511] = 0xaa
	mbr[450] = 0x06
	binary.LittleEndian.PutUint32(mbr[454:458], 2048)
	binary.LittleEndian.PutUint32(mbr[458:462], 65536)
	if _, err = f.Write(mbr); err != nil {
		t.Fatal(err)
	}
	if err = f.Truncate(33 << 20); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	loc := file + "@@1048576"
	run := func(command string, args ...string) {
		t.Helper()
		if data, err := cleanCommand(t.Context(), command, args...).CombinedOutput(); err != nil {
			t.Fatal(command, err, string(data))
		}
	}
	run("mformat", "-i", loc, "-T", "65536", "::")
	for _, f := range []string{"config.txt", "cmdline.txt", "meta-data", "network-config", "user-data"} {
		run("mcopy", "-i", loc, filepath.Join(root, f), "::/"+f)
	}
	im, err := InspectImage(t.Context(), file, "")
	if err != nil {
		t.Fatal(err)
	}
	out, err := im.Build(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = im.Build(t.Context(), dir); err == nil {
		t.Fatal("overwrote private image")
	}
	if err = im.Flash(t.Context(), out); err == nil {
		t.Fatal("flashed without a target")
	}
	if _, err = InspectImage(t.Context(), out, ""); err == nil {
		t.Fatal("accepted customized image")
	}
	if _, err = InspectImage(t.Context(), file, ""); err != nil {
		t.Fatal("modified original", err)
	}
	run("mcopy", "-i", out+"@@1048576", "::/tunnel.json", root)
	data, err := os.ReadFile(filepath.Join(dir, "bootfs", "tunnel.json"))
	if err != nil || checkFile(filepath.Join(root, "tunnel.json"), data) != nil {
		t.Fatal("wrong payload")
	}
}
