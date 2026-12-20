package relay

import (
	"context"
	"errors"
	"net"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/azide0x37/foothold/internal/config"
)

func TestDirectoryBoundariesAndRevocation(t *testing.T) {
	lan := netip.MustParsePrefix("192.168.0.40/24")
	const local = "foothold-calm-fox.local"
	const src = "192.168.0.55:50493"
	var ready atomic.Pointer[Identity]
	ready.Store(&Identity{Name: "Private server name", ID: "private-id"})
	tunnel := &Tunnel{shares: config.Shares{Catalog: netip.MustParseAddrPort("192.168.24.1:9477")}}
	h := tunnel.directory(lan, "foothold-calm-fox", &ready)
	get := func(method, path, host, remote string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		r.Host = host
		r.RemoteAddr = remote
		r.Header.Set("X-Forwarded-For", "192.168.0.99")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	check := func(path, host string) string {
		t.Helper()
		w := get("GET", path, host, src)
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("unexpected response", w.Code)
		}
		return w.Body.String()
	}
	if !strings.Contains(check("/", local), "Checking for more") {
		t.Fatal("missing initial catalog state")
	}
	names := config.Listings{
		3000: {Scheme: "https", Name: "Recipes & photos"},
		3099: {Scheme: "tcp", Name: "Inactive grant"},
		4100: {Scheme: "tcp", Name: "<script>alert(1)</script>"},
	}
	tunnel.listeners.Store(&serviceStatus{Dynamic: true, Ports: []uint16{1883, 2283, 3000, 4100, 8123, 8883, 9919}, Listings: names})
	body := check("/", local+":80")
	for _, want := range []string{`href="http://foothold-calm-fox.local:8096/"`, `href="http://foothold-calm-fox.local:2283/"`, `href="http://foothold-calm-fox.local:8123/"`, `href="https://foothold-calm-fox.local:3000/"`, "foothold-calm-fox.local:1883", "foothold-calm-fox.local:8883", "foothold-calm-fox.local:9919", "http://192.168.0.40:8096", "Recipes &amp; photos", "&lt;script&gt;"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, bad := range []string{"http://foothold-calm-fox.local:1883", "http://foothold-calm-fox.local:9919", "http://foothold-calm-fox.local:8883", "Private server name", "private-id", "192.168.24.1", "9477", "Inactive grant", "<script>alert", "/join", "password"} {
		if strings.Contains(body, bad) {
			t.Errorf("leaked or linked %q", bad)
		}
	}
	if !strings.Contains(check("/services", "192.168.0.40"), "http://192.168.0.40:2283/") {
		t.Fatal("IP fallback lost")
	}
	denied := get("GET", "/", local, "192.168.1.55:50493")
	if denied.Code != 403 || strings.TrimSpace(denied.Body.String()) != localOnly ||
		!strings.Contains(denied.Body.String(), "same subnet") {
		t.Fatal("a routed client should get Wi-Fi instructions without service details")
	}
	for _, test := range []struct {
		method, path, host, remote string
		code                       int
	}{
		{"GET", "/", "other.test", src, 403}, {"GET", "/", local + ":8096", src, 403},
		{"GET", "/services", local, "192.168.1.5:443", 403}, {"GET", "/", local, "192.168.0.40:5000", 403},
		{"GET", "http://other.test/", local, src, 400}, {"GET", "/?port=1234", local, src, 400},
		{"POST", "/join", local, src, 405}, {"CONNECT", "example.org:80", local, src, 405},
		{"GET", "/setup.json", local, src, 404}, {"GET", "/portal.js", local, src, 404},
	} {
		if w := get(test.method, test.path, test.host, test.remote); w.Code != test.code {
			t.Errorf("%+v got %d", test, w.Code)
		}
	}
	tunnel.listeners.Store(&serviceStatus{Dynamic: true, Ports: []uint16{1883}})
	if b := check("/services", local); strings.Contains(b, "2283") || !strings.Contains(b, "1883") {
		t.Fatal("stale service after withdrawal")
	}
	ready.Store(nil)
	tunnel.listeners.Store(&serviceStatus{Dynamic: true, Paused: true, Ports: []uint16{1883, 2283}})
	if b := check("/", local); strings.Contains(b, "2283") || strings.Contains(b, "1883") || strings.Contains(b, "open-8096") || !strings.Contains(b, "paused") {
		t.Fatal("unsafe offline state")
	}
}

func TestFixedDirectoryChecksOnlyBoundServices(t *testing.T) {
	lan := netip.MustParsePrefix("192.168.0.40/24")
	allowed := netip.MustParseAddrPort("192.168.55.5:2283")
	blocked := netip.MustParseAddrPort("192.168.55.5:1883")
	var calls atomic.Int32
	tunnel := &Tunnel{dial: func(_ context.Context, a netip.AddrPort) (net.Conn, error) {
		calls.Add(1)
		if a == blocked {
			return nil, errors.New("blocked")
		}
		if a != allowed {
			t.Errorf("unexpected target %s", a)
		}
		c, other := net.Pipe()
		other.Close()
		return c, nil
	}}
	tunnel.listeners.Store(&serviceStatus{Ports: []uint16{1883, 2283}, reachable: sync.OnceValue(func() []uint16 {
		return tunnel.reachable(t.Context(), []netip.AddrPort{allowed, blocked})
	})})
	h := tunnel.directory(lan, "foothold-calm-fox", new(atomic.Pointer[Identity]))
	fetch := func(path string) string {
		req := httptest.NewRequest("GET", path, nil)
		req.Host = "foothold-calm-fox.local"
		req.RemoteAddr = "192.168.0.32:4242"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w.Body.String()
	}
	fetch("/directory.css")
	fetch("/?target=other")
	if calls.Load() != 0 {
		t.Fatal("non-page triggered a connection")
	}
	for _, path := range []string{"/", "/services", "/"} {
		body := fetch(path)
		if !strings.Contains(body, "open-2283") || strings.Contains(body, "1883") || strings.Contains(body, "192.168.55.5") {
			t.Fatal("incorrect fixed listing")
		}
	}
	if calls.Load() != 2 {
		t.Fatal("checks repeated within a snapshot", calls.Load())
	}
}
