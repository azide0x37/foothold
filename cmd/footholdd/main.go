// footholdd is started by the two systemd units installed on the Pi.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/azide0x37/foothold/internal/appliance"
	"github.com/azide0x37/foothold/internal/config"
	"github.com/azide0x37/foothold/internal/relay"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx); err != nil && ctx.Err() == nil {
		log.Fatal(err)
	}
}

func read(path string, dest any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if json.Unmarshal(b, dest) != nil {
		return errors.New("invalid provisioned settings")
	}
	return nil
}

func run(ctx context.Context) error {
	if len(os.Args) != 2 {
		return errors.New("expected wifi or relay")
	}
	switch os.Args[1] {
	case "wifi":
		var s config.Setup
		if err := read("/etc/foothold/setup.json", &s); err != nil {
			return err
		}
		return appliance.WiFi(ctx, s)
	case "relay":
		var t config.Tunnel
		if err := read(filepath.Join(os.Getenv("CREDENTIALS_DIRECTORY"), "tunnel.json"), &t); err != nil {
			return err
		}
		host, err := os.Hostname()
		if err != nil {
			return err
		}
		wg, err := relay.Open(ctx, t)
		if err != nil {
			return err
		}
		defer wg.Close()
		return wg.Serve(ctx, appliance.Interface, strings.ToLower(host))
	default:
		return errors.New("unknown service")
	}
}
