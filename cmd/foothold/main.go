// Command foothold prepares a Raspberry Pi as a Jellyfin-only WireGuard relay.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/azide0x37/foothold/internal/config"
	"github.com/azide0x37/foothold/internal/kit"
	"github.com/azide0x37/foothold/internal/portal"
	"github.com/azide0x37/foothold/internal/relay"
	"github.com/azide0x37/foothold/internal/unifi"
)

const usage = `Foothold · one Jellyfin library, another household's TV

  foothold unifi   --console https://gateway.example.org [--ca local.pem]
  foothold verify  --peer client.conf --jellyfin 192.168.20.10
  foothold prepare --peer client.conf --jellyfin 192.168.20.10 --country US [--arch armv6|arm64] [--out kit]
  foothold preview [--port 8787]

Use a local UNIFI_API_KEY for the optional, read-only console check.
Create a dedicated, firewall-restricted peer in UniFi Network and export it.
The client file is sufficient for offline provisioning. Never share it.
`

func main() {
	if err := run(os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "foothold:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Print(usage)
		return nil
	}
	f := flag.NewFlagSet(args[0], flag.ContinueOnError)
	parse := func() error {
		if err := f.Parse(args[1:]); err != nil {
			return err
		}
		if f.NArg() > 0 {
			return errors.New("unexpected positional arguments")
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	switch args[0] {
	case "unifi":
		console := f.String("console", "", "HTTPS origin of your local UniFi OS console")
		ca := f.String("ca", "", "PEM trust root for this console")
		if err := parse(); err != nil {
			return err
		}
		var pem []byte
		if *ca != "" {
			b, err := os.ReadFile(*ca)
			if err != nil {
				return err
			}
			if len(b) == 0 {
				return errors.New("empty CA file")
			}
			pem = b
		}
		sites, err := unifi.Inspect(ctx, *console, os.Getenv("UNIFI_API_KEY"), pem)
		if err != nil {
			return err
		}
		if len(sites) == 0 {
			return errors.New("no accessible sites")
		}
		for _, s := range sites {
			fmt.Printf("Site %q\n", s.Name)
			if len(s.Servers) == 0 {
				fmt.Println("  No VPN servers listed.")
			}
			for _, v := range s.Servers {
				fmt.Printf("  %q  %q  enabled=%t\n", v.Type, v.Name, v.Enabled)
			}
		}
		fmt.Println("In UniFi Network, add a dedicated WireGuard client and download its profile. Restrict the peer to Jellyfin TCP 8096.")
		return nil
	case "preview":
		port := f.Int("port", 8787, "loopback port")
		if err := parse(); err != nil {
			return err
		}
		l, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", *port))
		if err != nil {
			return err
		}
		defer l.Close()
		host := l.Addr().String()
		fmt.Printf("Setup preview at http://%s/ (sample details only, no network changes)\n", host)
		srv := &http.Server{Handler: portal.New(portal.Options{Host: host, ID: "7F2A19", Demo: true}), ReadHeaderTimeout: 5 * time.Second}
		return srv.Serve(l)
	case "verify", "prepare":
		peer := f.String("peer", "", "dedicated UniFi WireGuard client profile")
		media := f.String("jellyfin", "", "private IPv4 of the Jellyfin server on TCP 8096")
		var country, arch, out string
		if args[0] == "prepare" {
			f.StringVar(&country, "country", "", "two-letter country code at the viewing home")
			f.StringVar(&arch, "arch", "armv6", "armv6 for 32-bit Pi OS or arm64 for 64-bit Pi OS")
			f.StringVar(&out, "out", "kit", "new private output directory")
		}
		if err := parse(); err != nil {
			return err
		}
		if *peer == "" || *media == "" {
			return errors.New("--peer and --jellyfin are required")
		}
		file, err := os.Open(*peer)
		if err != nil {
			return err
		}
		defer file.Close()
		t, err := config.Parse(file, *media)
		if err != nil {
			return err
		}
		if args[0] == "verify" {
			wg, err := relay.Open(ctx, t)
			if err != nil {
				return err
			}
			defer wg.Close()
			id, err := wg.Probe(ctx)
			if err != nil {
				return err
			}
			fmt.Printf("Reached Jellyfin %q via WireGuard at %s:8096.\n", id.Name, t.Media)
			return nil
		}
		if arch != "armv6" && arch != "arm64" {
			return errors.New("use armv6 for 32-bit Pi OS or arm64 for 64-bit Pi OS")
		}
		s, err := config.NewSetup(country)
		if err != nil {
			return err
		}
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		binary := filepath.Join(filepath.Dir(exe), "footholdd-"+arch)
		if err := kit.Write(out, binary, s, t); err != nil {
			return err
		}
		fmt.Printf("Prepared %s for %s.\nCopy the contents of %s/bootfs/ to a fresh Raspberry Pi OS Lite boot partition before first boot.\nPrint %s/card.html for the Wi-Fi owner. Keep the entire kit private.\n", s.SSID(), arch, out, out)
		return nil
	}
	return errors.New("unknown command, see foothold help")
}
