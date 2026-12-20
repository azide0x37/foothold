package relay

import (
	"github.com/azide0x37/foothold/internal/config"
	"golang.zx2c4.com/wireguard/tun/netstack"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
)

func TestWebOnlyThroughWireGuard(t *testing.T) {
	const local = "foothold-calm-fox.local"
	const origin = "http://" + local + ":8000"
	const remote = "docs.example.org"
	var posts atomic.Int32
	wg := loopbackPeer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.RemoteAddr, "10.0.99.9:") || r.Host != remote || r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("Remote-User") != "" {
			t.Error("bad upstream identity")
		}
		switch r.URL.Path {
		case "/":
			w.Header().Set("Location", "https://"+remote+"/accounts/login/?next=/")
			w.WriteHeader(302)
		case "/accounts/login/":
			posts.Add(1)
			if r.Method != "POST" || r.Header.Get("Origin") != "http://"+remote || r.Header.Get("Cookie") != "csrftoken=fixture" || r.Header.Get("X-CSRFToken") != "fixture" {
				t.Error("invalid forwarded login")
			}
			w.WriteHeader(204)
		default:
			t.Error("unexpected service", r.URL.Path)
			w.WriteHeader(404)
		}
	}), func(cfg *config.Tunnel, _ *netstack.Net) {
		cfg.Web = &config.WebApp{Name: "Paperless-ngx", Port: 8000, Host: remote}
	})
	if err := wg.ProbeWeb(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"192.168.1.10:8096", "192.168.1.10:22", "192.168.1.11:8000", "docs.example.org:8000"} {
		if c, err := wg.transport.DialContext(t.Context(), "tcp", target); err == nil {
			c.Close()
			t.Fatal("unexpected target", target)
		}
	}
	lan := netip.MustParsePrefix("192.168.1.23/24")
	h := wg.webHandler(lan, "foothold-calm-fox")
	call := func(method, path, host, src string, origins ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		r.Host, r.RemoteAddr = host, src
		r.Header.Set("X-Forwarded-For", "192.168.1.10")
		r.Header.Set("Remote-User", "untrusted")
		r.Header.Set("X-CSRFToken", "fixture")
		r.Header.Set("Cookie", "csrftoken=fixture")
		for _, o := range origins {
			r.Header.Add("Origin", o)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	const good = "192.168.1.55:54000"
	const addr = local + ":8000"
	const login = "/accounts/login/"
	if w := call("GET", "/", addr, good); w.Code != 302 || w.Header().Get("Location") != "/accounts/login/?next=/" {
		t.Fatal("redirect escaped local host", w.Code, w.Header().Get("Location"))
	}
	if w := call("POST", login, addr, good, origin); w.Code != 204 {
		t.Fatal("same origin", w.Code)
	}
	for _, o := range [][]string{nil, {"null"}, {"https://other.example"}, {origin, "https://other.example"}, {"http://" + remote}} {
		if w := call("POST", login, addr, good, o...); w.Code != 403 {
			t.Error("accepted unexpected origin", o)
		}
	}
	if call("GET", "/", addr, "10.9.0.1:43000").Code != 403 || call("GET", "/", "evil.local:8000", good).Code != 403 || call("GET", "http://other.example/", addr, good).Code != 400 || posts.Load() != 1 {
		t.Fatal("local boundary failed")
	}
	var ready atomic.Pointer[Identity]
	ready.Store(&Identity{})
	h = wg.directory(lan, "foothold-calm-fox", &ready)
	for _, p := range []string{"/", "/services"} {
		w := call("GET", p, local, good)
		s := w.Body.String()
		if w.Code != 200 || strings.Contains(s, "Jellyfin") || strings.Contains(s, ":8096") || strings.Contains(s, remote) || !strings.Contains(s, origin+"/") || !strings.Contains(s, "Paperless-ngx") {
			t.Fatal("unexpected web-only directory")
		}
	}
}
