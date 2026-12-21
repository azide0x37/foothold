// Command foothold prepares a WireGuard appliance for explicitly shared services.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"time"

	"github.com/azide0x37/foothold/internal/config"
	"github.com/azide0x37/foothold/internal/kit"
	"github.com/azide0x37/foothold/internal/portal"
	"github.com/azide0x37/foothold/internal/relay"
)

const usage = `Foothold · private services between households

  foothold provision --name bob --out ~/foothold-bob --jellyfin 192.168.20.10 --country US --boot /Volumes/bootfs --reserve 1883,2283 [--apply]
  foothold grant   --owner ~/foothold-bob/owner.json --ports 1883,2283 [--apply]
  foothold revoke  --owner ~/foothold-bob/owner.json --ports 1883 [--apply]
  foothold catalog --owner ~/foothold-bob/owner.json
  foothold write   --kit ~/foothold-bob --boot /Volumes/bootfs [--apply]

  foothold unifi   --console https://gateway.example.org [--ca local.pem]
  foothold verify  --kit ~/foothold-bob
  foothold verify  --peer ~/client.conf --jellyfin 192.168.20.10
  foothold prepare --peer ~/client.conf --jellyfin 192.168.20.10 --country US [--arch armv6|arm64] --out ~/foothold-kit
  foothold prepare --peer ~/client.conf --web 192.168.20.10:8000 --web-host recipes.example.org --web-name Recipes --country US --out ~/foothold-kit
  foothold preview [--port 8787] [--services | --home]

Set UNIFI_CONSOLE and either UNIFI_API_KEY or UNIFI_API_KEY_FILE. Use UNIFI_CA for a private CA.
Provision, grant, revoke and write are previews unless you specify --apply.
Use prepare for offline imports. Choose a private output path outside Git.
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
	switch args[0] {
	case "provision", "grant", "revoke", "write", "catalog":
		return managed(args)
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
		console := f.String("console", os.Getenv("UNIFI_CONSOLE"), "HTTPS origin of your local UniFi OS console")
		ca := f.String("ca", "", "PEM trust root for this console")
		if err := parse(); err != nil {
			return err
		}
		client, err := consoleClient(*console, *ca)
		if err != nil {
			return err
		}
		defer client.Close()
		sites, err := client.Inventory(ctx)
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
		fmt.Println("Use foothold provision to create a scoped peer, or prepare to import a profile offline.")
		return nil
	case "preview":
		port := f.Int("port", 8787, "loopback port")
		extra := f.Bool("services", false, "show the optional service sharing notice")
		home := f.Bool("home", false, "preview the shared services page with sample apps")
		if err := parse(); err != nil {
			return err
		}
		l, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", *port))
		if err != nil {
			return err
		}
		defer l.Close()
		host := l.Addr().String()
		if *home {
			if *extra {
				return errors.New("use --home for the service page or --services for the Wi-Fi notice")
			}
			fmt.Printf("Service preview at http://%s/ (sample services only)\n", host)
			page := portal.Directory("foothold-calm-fox.local", "192.168.1.42", true, func() portal.DirectoryState {
				return portal.DirectoryState{Ready: true, Ports: []uint16{1883, 2283}}
			})
			srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Host != host {
					http.Error(w, "Local preview only", 403)
					return
				}
				page.ServeHTTP(w, r)
			}), ReadHeaderTimeout: 5 * time.Second}
			return srv.Serve(l)
		}
		fmt.Printf("Setup preview at http://%s/ (sample details only, no network changes)\n", host)
		notice := ""
		if *extra {
			targets, err := config.Targets("1883,2283", netip.MustParseAddr("192.168.20.10"))
			if err != nil {
				return err
			}
			notice = config.Shares{Fixed: targets}.Notice()
		}
		srv := &http.Server{Handler: portal.New(portal.Options{
			Host: host, ID: "calm-fox", Demo: true, Services: notice,
			Networks: []string{"Cedar House", "Studio & Loft", "Garden 🌿"},
		}), ReadHeaderTimeout: 5 * time.Second}
		return srv.Serve(l)
	case "verify", "prepare":
		peer := f.String("peer", "", "dedicated UniFi WireGuard client profile")
		media := f.String("jellyfin", "", "private IPv4 of the Jellyfin server on TCP 8096")
		web := f.String("web", "", "only relay this HTTP service at private-IPv4:port")
		webHost := f.String("web-host", "", "upstream HTTP hostname")
		webName := f.String("web-name", "", "display name of the web application")
		var country, arch, out, prepared string
		if args[0] == "verify" {
			f.StringVar(&prepared, "kit", "", "test a prepared kit with the Pi powered off")
		}
		if args[0] == "prepare" {
			f.StringVar(&country, "country", "", "two-letter country code at the viewing home")
			f.StringVar(&arch, "arch", "armv6", "armv6 for 32-bit Pi OS or arm64 for 64-bit Pi OS")
			f.StringVar(&out, "out", "kit", "new private output directory outside Git")
		}
		if err := parse(); err != nil {
			return err
		}
		if args[0] == "prepare" {
			if err := kit.CheckOutput(out); err != nil {
				return err
			}
		}
		var t config.Tunnel
		if prepared != "" {
			if *peer != "" || *media != "" || *web != "" || *webHost != "" || *webName != "" {
				return errors.New("--kit already contains the peer and media address")
			}
			if err := kit.CheckReady(prepared); err != nil {
				return err
			}
			data, err := os.ReadFile(filepath.Join(prepared, "bootfs", "tunnel.json"))
			if err != nil || json.Unmarshal(data, &t) != nil {
				return errors.New("cannot read kit tunnel")
			}
		} else {
			var app *config.WebApp
			if *web != "" || *webHost != "" || *webName != "" {
				dst, err := netip.ParseAddrPort(*web)
				if err != nil || *media != "" || !dst.Addr().Is4() || !dst.Addr().IsPrivate() {
					return errors.New("use --web private-IPv4:port with --web-host and --web-name instead of --jellyfin")
				}
				app = &config.WebApp{Host: *webHost, Name: *webName, Port: dst.Port()}
				if err := app.Validate(); err != nil {
					return err
				}
				*media = dst.Addr().String()
			}
			if *peer == "" || *media == "" {
				return errors.New("--peer and either --jellyfin or --web are required")
			}
			file, err := os.Open(*peer)
			if err != nil {
				return err
			}
			defer file.Close()
			t, err = config.Parse(file, *media)
			t.Web = app
			if err != nil {
				return err
			}
		}
		if args[0] == "verify" {
			wg, err := relay.Open(ctx, t)
			if err != nil {
				return err
			}
			defer wg.Close()
			if t.Web != nil {
				if err := wg.ProbeWeb(ctx); err != nil {
					return err
				}
				fmt.Printf("Reached %s via WireGuard at %s:%d.\n", t.Web.Name, t.Media, t.Port())
				return nil
			}
			id, err := wg.Probe(ctx)
			if err != nil {
				return err
			}
			fmt.Printf("Reached Jellyfin %q via WireGuard at %s:8096.\n", id.Name, t.Media)
			if t.Shares.Dynamic() {
				list, err := wg.Grants(ctx)
				if err != nil {
					return err
				}
				fmt.Printf("Verified signed service list with %d extra TCP grants.\n", len(list.Services))
			}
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
		fmt.Printf("Prepared %s for %s.\nOpen %s on the same Wi-Fi.\nCopy the contents of %s/bootfs/ to a fresh Raspberry Pi OS Lite boot partition before first boot.\nPrint %s/card.html for the Wi-Fi owner. Keep the entire kit private.\n", s.SSID(), arch, s.HomeURL(), out, out)
		return nil
	}
	return errors.New("unknown command, see foothold help")
}
