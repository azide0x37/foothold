package kit

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// Image prepares a private, verified copy of an uncompressed Raspberry Pi
// OS Lite MBR image. Only the optional Imager invocation touches hardware.
type Image struct {
	Source, Disk string
	offset       int64
	hash         [32]byte
	device       string
	size         int64
}

func cleanCommand(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = []string{}
	for _, v := range os.Environ() {
		if strings.HasPrefix(v, "UNIFI_") {
			continue
		}
		cmd.Env = append(cmd.Env, v)
	}
	return cmd
}

func InspectImage(ctx context.Context, src, disk string) (*Image, error) {
	if _, err := exec.LookPath("mcopy"); err != nil {
		return nil, errors.New("install mtools for uncompressed .img support")
	}
	path, err := filepath.Abs(src)
	if err != nil || !strings.HasSuffix(path, ".img") || strings.Contains(path, "@@") {
		return nil, errors.New("--image requires an uncompressed .img file")
	}
	if err := regular(path); err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	var mbr [512]byte
	if _, err = f.ReadAt(mbr[:], 0); err != nil {
		return nil, err
	}
	part := mbr[446:462]
	offset := int64(binary.LittleEndian.Uint32(part[8:])) * 512
	length := int64(binary.LittleEndian.Uint32(part[12:])) * 512
	if mbr[510] != 0x55 || mbr[511] != 0xaa || (part[4] != 0x0c && part[4] != 0x0b && part[4] != 0x0e && part[4] != 0x06) ||
		offset < 512 || length == 0 || offset+length > st.Size() {
		return nil, errors.New("expected a Raspberry Pi OS MBR image with a FAT first partition")
	}
	im := &Image{Source: path, offset: offset, Disk: disk, size: st.Size()}
	if disk != "" {
		im.device, err = identify(ctx, disk)
		if err != nil {
			return nil, err
		}
	}
	temp, err := os.MkdirTemp("", "foothold-check-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(temp)
	loc := fmt.Sprintf("%s@@%d", path, offset)
	for _, name := range []string{"config.txt", "cmdline.txt", "meta-data", "network-config", "user-data"} {
		if err := cleanCommand(ctx, "mcopy", "-i", loc, "::/"+name, temp).Run(); err != nil {
			return nil, fmt.Errorf("cannot read stock %s in image", name)
		}
	}
	if err := CheckBoot(temp); err != nil {
		return nil, err
	}
	listing, err := cleanCommand(ctx, "mdir", "-b", "-i", loc, "::/").Output()
	if err != nil {
		return nil, errors.New("cannot list FAT boot partition")
	}
	for _, entry := range strings.Fields(strings.ToLower(string(listing))) {
		switch filepath.Base(entry) {
		case "footholdd", "setup.json", "tunnel.json", "firstrun.sh", "ssh", "ssh.txt", "foothold-reset":
			return nil, errors.New("expected a fresh, uncustomized OS image")
		}
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return nil, err
	}
	copy(im.hash[:], h.Sum(nil))
	return im, nil
}

func (im *Image) Build(ctx context.Context, dir string) (string, error) {
	if err := CheckReady(dir); err != nil {
		return "", err
	}
	abs, err := filepath.Abs(dir)
	if err != nil || strings.Contains(abs, "@@") {
		return "", errors.New("invalid output directory")
	}
	if err := checkPrivateDir(abs); err != nil {
		return "", err
	}
	out := filepath.Join(abs, "foothold.img")
	if _, err := os.Lstat(out); !os.IsNotExist(err) {
		return "", errors.New("output image already exists")
	}
	f, err := os.Open(im.Source)
	if err != nil {
		return "", err
	}
	defer f.Close()
	temp, err := os.CreateTemp(abs, ".card-*.img")
	if err != nil {
		return "", err
	}
	defer os.Remove(temp.Name())
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(temp, h), f)
	if e := temp.Close(); err == nil {
		err = e
	}
	if err != nil {
		return "", err
	}
	if n != im.size || !bytes.Equal(h.Sum(nil), im.hash[:]) {
		return "", errors.New("OS image changed since preflight")
	}
	loc := fmt.Sprintf("%s@@%d", temp.Name(), im.offset)
	for _, name := range payload {
		path := filepath.Join(abs, "bootfs", name)
		if err := regular(path); err != nil {
			return "", err
		}
		if err := cleanCommand(ctx, "mcopy", "-o", "-i", loc, path, "::/"+name).Run(); err != nil {
			return "", fmt.Errorf("cannot add %s to boot image", name)
		}
		got, err := cleanCommand(ctx, "mcopy", "-i", loc, "::/"+name, "-").Output()
		if err != nil || checkFile(path, got) != nil {
			return "", fmt.Errorf("image readback failed for %s", name)
		}
	}
	if err := os.Rename(temp.Name(), out); err != nil {
		return "", err
	}
	return out, nil
}

const imager = "/Applications/Raspberry Pi Imager.app/Contents/MacOS/rpi-imager"

func identify(ctx context.Context, disk string) (string, error) {
	if runtime.GOOS != "darwin" || !regexp.MustCompile(`^/dev/disk[1-9][0-9]*$`).MatchString(disk) {
		return "", errors.New("automatic erasure requires an explicit macOS whole removable disk such as /dev/diskN")
	}
	if err := regular(imager); err != nil {
		return "", errors.New("install Raspberry Pi Imager in /Applications")
	}
	plist, err := cleanCommand(ctx, "/usr/sbin/diskutil", "info", "-plist", disk).Output()
	if err != nil {
		return "", errors.New("cannot read disk identity")
	}
	field := func(name string) string {
		cmd := cleanCommand(ctx, "/usr/bin/plutil", "-extract", name, "raw", "-o", "-", "-")
		cmd.Stdin = bytes.NewReader(plist)
		v, err := cmd.Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(v))
	}
	if field("Internal") != "false" || field("WholeDisk") != "true" || field("RemovableMedia") != "true" ||
		(field("VirtualOrPhysical") != "Physical" && field("VirtualOrPhysical") != "Unknown") || (field("BusProtocol") != "USB" && field("BusProtocol") != "Secure Digital") || field("DeviceNode") != disk || field("Writable") != "true" {
		return "", errors.New("refusing to erase a disk not confirmed external, physical, removable, writable and whole")
	}
	name, size, bus := field("MediaName"), field("TotalSize"), field("DeviceTreePath")
	if name == "" || size == "" || bus == "" {
		return "", errors.New("incomplete disk identity")
	}
	return fmt.Sprintf("%s (%s bytes) %s", name, size, bus), nil
}
func (im *Image) Destination() string { return im.device }

// Flash is called only by --apply together with an explicit --erase-disk.
// Imager's normal post-write verification and ejection stay enabled.
func (im *Image) Flash(ctx context.Context, path string) error {
	if im.Disk == "" || im.device == "" {
		return errors.New("no removable destination selected")
	}
	if err := regular(path); err != nil {
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(h, f)
	f.Close()
	if err != nil || n != im.size {
		return errors.New("cannot verify prepared image size")
	}
	device, err := identify(ctx, im.Disk)
	if err != nil || device != im.device {
		return errors.New("target disk identity changed, no write attempted")
	}
	cmd := cleanCommand(ctx, imager, "--cli", "--sha256", hex.EncodeToString(h.Sum(nil)), path, im.Disk)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
