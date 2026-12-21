package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/azide0x37/foothold/internal/config"
	"github.com/azide0x37/foothold/internal/kit"
	"github.com/azide0x37/foothold/internal/provision"
	"github.com/azide0x37/foothold/internal/unifi"
)

func consoleClient(console, ca string) (*unifi.Client, error) {
	if ca == "" {
		ca = os.Getenv("UNIFI_CA")
	}
	var pem []byte
	if ca != "" {
		data, err := os.ReadFile(ca)
		if err != nil {
			return nil, err
		}
		if len(data) == 0 {
			return nil, errors.New("empty console CA file")
		}
		pem = data
	}
	key := os.Getenv("UNIFI_API_KEY")
	if file := os.Getenv("UNIFI_API_KEY_FILE"); file != "" {
		if key != "" {
			return nil, errors.New("set either UNIFI_API_KEY_FILE or UNIFI_API_KEY")
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		key = strings.TrimSpace(string(data))
	}
	return unifi.Connect(console, key, pem)
}

func managed(args []string) error {
	command := args[0]
	f := flag.NewFlagSet(command, flag.ContinueOnError)
	var opt provision.Options
	var apply bool
	var ca, owner, arch, host, ports, image, disk string
	if command != "catalog" {
		f.BoolVar(&apply, "apply", false, "execute the changes shown by the preview")
	}
	if command != "write" {
		f.StringVar(&opt.Console, "console", os.Getenv("UNIFI_CONSOLE"), "HTTPS origin of the UniFi OS console")
		f.StringVar(&ca, "ca", "", "PEM trust root for the console")
	}
	if command == "provision" || command == "write" {
		f.StringVar(&opt.Boot, "boot", "", "absolute path of a fresh Raspberry Pi OS Lite boot partition")
		f.StringVar(&image, "image", "", "stock uncompressed Raspberry Pi OS Lite .img to customize with mtools")
		f.StringVar(&disk, "erase-disk", "", "ERASE this explicit macOS removable whole disk using Raspberry Pi Imager (requires --image and --apply)")
	} else {
		f.StringVar(&owner, "owner", "", "private operator file for this household")
	}
	if command == "provision" || command == "catalog" {
		f.Func("service", "label a directory entry, e.g. '3000=http:Family recipes' (repeatable, http/https/tcp)", opt.Listings.Add)
	}
	switch command {
	case "provision":
		f.StringVar(&opt.Name, "name", "", "unique household name")
		f.StringVar(&opt.Site, "site", "", "site name, reference or ID if ambiguous")
		f.StringVar(&opt.Server, "server", "", "WireGuard server name or ID if ambiguous")
		f.StringVar(&opt.Endpoint, "endpoint", "", "override public WireGuard endpoint host:port")
		f.StringVar(&opt.VPN, "vpn-zone", "VPN", "WireGuard source zone name or ID")
		f.StringVar(&opt.Internal, "service-zone", "Internal", "zone containing all shared hosts")
		f.StringVar(&opt.Profile, "peer", "", "use existing exported client instead of automatic peer creation")
		f.StringVar(&opt.Media, "jellyfin", "", "private IPv4 of the Jellyfin server, also the default service host")
		f.StringVar(&opt.Country, "country", "", "two-letter regulatory country at the viewing home")
		f.StringVar(&opt.Allow, "allow", "", "additional TCP services to enable immediately, e.g. 1883,192.168.20.11:2283")
		f.StringVar(&opt.Reserve, "reserve", "", "prepare additional TCP ports without granting access")
		f.StringVar(&opt.Catalog, "catalog", "", "Alice-side live catalog private IPv4:port for future TCP services")
		f.StringVar(&opt.Out, "out", "", "new private directory outside Git, defaults to household name")
		f.StringVar(&arch, "arch", "armv6", "armv6 for 32-bit Pi OS or arm64 for 64-bit")
	case "write":
		f.StringVar(&opt.Out, "kit", "", "path to the private kit")
	case "grant", "revoke":
		f.StringVar(&host, "host", "", "pinned IPv4, defaults to the Jellyfin host")
		f.StringVar(&ports, "ports", "", "comma-separated TCP port numbers on that host")
	}
	if err := f.Parse(args[1:]); err != nil {
		return err
	}
	if f.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	root, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	ctx, stop := context.WithTimeout(root, 5*time.Minute)
	defer stop()
	if command != "catalog" && !apply {
		fmt.Println("Preview only. Add --apply to make changes.")
	}
	var im *kit.Image
	if image != "" {
		if opt.Boot != "" {
			return errors.New("select either --boot or --image")
		}
		var err error
		im, err = kit.InspectImage(root, image, disk)
		if err != nil {
			return err
		}
		fmt.Println("Build a private image from", image)
		if disk != "" {
			fmt.Printf("ERASE %s  %s\n", disk, im.Destination())
		}
	} else if disk != "" {
		return errors.New("--erase-disk requires --image")
	}
	finish := func() error {
		if im != nil {
			path, err := im.Build(root, opt.Out)
			if err != nil {
				return fmt.Errorf("kit retained, image preparation failed: %w", err)
			}
			fmt.Println("Verified image payload in", path)
			if disk != "" {
				if err := im.Flash(root, path); err != nil {
					return fmt.Errorf("kit retained, disk write not confirmed: %w", err)
				}
				fmt.Println("Raspberry Pi Imager confirmed write and verification on", disk)
			}
		}
		if opt.Boot != "" {
			fmt.Println("Read back all four boot files at", opt.Boot)
		}
		fmt.Println("Keep the kit private. Print", filepath.Join(opt.Out, "card.html"))
		return nil
	}
	if command == "write" {
		if opt.Out == "" || opt.Boot == "" && im == nil {
			return errors.New("specify --kit and either --boot or --image")
		}
		if err := kit.CheckReady(opt.Out); err != nil {
			return err
		}
		if opt.Boot != "" {
			if err := kit.CheckBoot(opt.Boot); err != nil {
				return err
			}
			fmt.Println("Replace stock user-data and install the kit at", opt.Boot)
		}
		if !apply {
			return nil
		}
		if opt.Boot != "" {
			if err := kit.Install(opt.Out, opt.Boot); err != nil {
				return err
			}
		}
		return finish()
	}
	client, err := consoleClient(opt.Console, ca)
	if err != nil {
		return err
	}
	defer client.Close()
	if command == "provision" {
		if opt.Out == "" {
			opt.Out = opt.Name
		}
		if arch != "armv6" && arch != "arm64" {
			return errors.New("expected armv6 or arm64")
		}
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		opt.Binary = filepath.Join(filepath.Dir(exe), "footholdd-"+arch)
		plan, err := provision.New(ctx, client, opt)
		if err != nil {
			return err
		}
		fmt.Print(plan.Summary())
		fmt.Println("Operator kit:", opt.Out)
		if !apply {
			return nil
		}
		if err = plan.Apply(ctx, client); err != nil {
			return err
		}
		fmt.Printf("Open http://%s/ on the TV network.\n", plan.Owner.LocalName)
		fmt.Println("Verified gateway policy. Keep", filepath.Join(opt.Out, "owner.json"), "on Alice's side.")
		return finish()
	}
	if owner == "" {
		return errors.New("specify --owner with the operator file")
	}
	state, err := provision.Load(owner, opt.Console)
	if err != nil {
		return err
	}
	if command == "catalog" {
		if err := opt.Listings.Validate(state.Shares.Catalog.Port()); err != nil {
			return err
		}
		if state.Shares.Listings == nil {
			state.Shares.Listings = make(config.Listings)
		}
		for port, item := range opt.Listings {
			state.Shares.Listings[port] = item
		}
		return state.Catalog(root, client)
	}
	summary, err := state.Change(ctx, client, host, ports, command == "grant", apply)
	if summary != "" {
		fmt.Println(summary)
	}
	if err == nil && apply {
		fmt.Println("Verified the gateway policy.")
	}
	return err
}
