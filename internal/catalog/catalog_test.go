package catalog

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"testing"

	"github.com/azide0x37/foothold/internal/config"
)

type route func(*http.Request) (*http.Response, error)

func (r route) RoundTrip(q *http.Request) (*http.Response, error) { return r(q) }

func TestFreshPeerBoundResponse(t *testing.T) {
	peer := netip.MustParseAddr("10.2.2.3")
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	shares := config.Shares{Hosts: []netip.Addr{netip.MustParseAddr("192.168.0.4")}, Catalog: netip.MustParseAddrPort("192.168.0.4:9477"), VerificationKey: pub}
	active := []netip.AddrPort{netip.MustParseAddrPort("192.168.0.4:1883")}
	var loadErr error
	hits := 0
	labels := config.Listings{1883: {Scheme: "tcp", Name: "MQTT"}, 2283: {Scheme: "http", Name: "Photos"}}
	h := Handler(peer, priv, labels, func(context.Context) ([]netip.AddrPort, error) { hits++; return active, loadErr })
	remote := peer.String() + ":12345"
	var recorded []byte
	via := route(func(r *http.Request) (*http.Response, error) {
		r.RemoteAddr = remote
		r.Header.Set("X-Forwarded-For", peer.String())
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		recorded = bytes.Clone(w.Body.Bytes())
		return w.Result(), nil
	})
	got, err := Fetch(t.Context(), shares, via)
	if err != nil || !slices.Equal(got.Services, active) || len(got.Listings) != 1 || got.Listings[1883] != labels[1883] {
		t.Fatal(got, err)
	}
	reject := func(via route) {
		t.Helper()
		got, err := Fetch(t.Context(), shares, via)
		if err == nil || got.Services != nil {
			t.Fatal("accepted invalid response", got, err)
		}
	}
	reject(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(recorded))}, nil
	})
	// A valid signed list must also cover any display metadata.
	reject(func(r *http.Request) (*http.Response, error) {
		res, err := via(r)
		if err != nil {
			return nil, err
		}
		res.Body.Close()
		res.Body = io.NopCloser(bytes.NewReader(bytes.Replace(recorded, []byte("MQTT"), []byte("Other"), 1)))
		return res, nil
	})
	// Older appliances do not send the directory feature header.
	legacy, err := Fetch(t.Context(), shares, route(func(r *http.Request) (*http.Response, error) {
		r.Header.Del("Foothold-Directory")
		return via(r)
	}))
	if err != nil || legacy.Listings != nil || !slices.Equal(legacy.Services, active) {
		t.Fatal("old catalog format changed")
	}
	before := hits
	remote = "10.2.2.4:12345"
	reject(via)
	if hits != before {
		t.Fatal("unauthorized source triggered controller read")
	}
	remote = peer.String() + ":12345"
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	shares.VerificationKey = other
	reject(via)
	shares.VerificationKey = pub
	for _, bad := range []string{"192.168.0.5:1883", "192.168.0.4:9477", "192.168.0.4:8096", "192.168.0.4:22", "192.168.0.4:1883"} {
		active = append(active[:1], netip.MustParseAddrPort(bad))
		reject(via)
	}
	active = nil
	loadErr = errors.New("offline")
	reject(via)
}
