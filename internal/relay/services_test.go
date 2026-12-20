package relay

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/azide0x37/foothold/internal/catalog"
	"github.com/azide0x37/foothold/internal/config"
	"golang.zx2c4.com/wireguard/tun/netstack"
)

func TestGrantAndRevokeThroughWireGuard(t *testing.T) {
	want := []netip.AddrPort{netip.MustParseAddrPort("192.168.1.10:1883"), netip.MustParseAddrPort("192.168.1.10:2283")}
	wg := loopbackPeer(t, http.NotFoundHandler(), func(cfg *config.Tunnel, stack *netstack.Net) {
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		cfg.Shares = config.Shares{Hosts: []netip.Addr{cfg.Media}, VerificationKey: pub, Catalog: netip.AddrPortFrom(cfg.Media, 9477)}
		l, err := stack.ListenTCPAddrPort(cfg.Shares.Catalog)
		if err != nil {
			t.Fatal(err)
		}
		srv := http.Server{Handler: catalog.Handler(cfg.Address, priv, config.Listings{2283: {Name: "Photo albums", Scheme: "http"}}, func(context.Context) ([]netip.AddrPort, error) { return want, nil })}
		go srv.Serve(l)
		t.Cleanup(func() { srv.Close() })
		for _, a := range want {
			listener, err := stack.ListenTCPAddrPort(a)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { listener.Close() })
			go func() {
				c, err := listener.Accept()
				if err != nil {
					return
				}
				defer c.Close()
				c.SetDeadline(time.Now().Add(10 * time.Second))
				io.Copy(c, c)
			}()
		}
	})
	got, err := wg.Grants(t.Context())
	if err != nil || !slices.Equal(got.Services, want) || got.Listings[2283].Name != "Photo albums" {
		t.Fatal("catalog failed over WG", got, err)
	}
	p := ports{active: map[netip.AddrPort]binding{}, dial: wg.dial}
	for _, a := range got.Services {
		client, local := net.Pipe()
		child, cancel := context.WithCancel(t.Context())
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		p.active[a] = binding{ln, cancel}
		done := make(chan struct{})
		go func() { defer close(done); p.serve(child, local, a) }()
		client.SetDeadline(time.Now().Add(5 * time.Second))
		payload := []byte{0, 0xff, 1, 2, 0, 0, 4, 8, 7}
		if _, err := client.Write(payload); err != nil {
			t.Fatal(err)
		}
		buf := make([]byte, len(payload))
		if _, err := io.ReadFull(client, buf); err != nil || !bytes.Equal(payload, buf) {
			t.Fatal("failed exchange", a, err)
		}
		if err := p.apply(t.Context(), nil); err != nil {
			t.Fatal(err)
		}
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("revoked stream still active")
		}
		if _, err := client.Read(buf); err != io.EOF {
			t.Fatal("client not disconnected", err)
		}
		client.Close()
		if c, err := ln.Accept(); err == nil {
			c.Close()
			t.Fatal("listener still accepting")
		}
	}
	if _, err := wg.dial(t.Context(), netip.MustParseAddrPort("192.168.1.11:1883")); err == nil {
		t.Fatal("accepted unpinned destination")
	}
	if _, err := wg.transport.DialContext(t.Context(), "tcp", got.Services[0].String()); err == nil {
		t.Fatal("Jellyfin transport crossed into TCP shares")
	}
}
