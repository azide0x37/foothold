package unifi

import (
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestIntegration(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "GET" || r.Header.Get("X-API-Key") != "sample" || r.URL.Query().Get("limit") != "100" {
			t.Error("wrong method or API credentials")
		}
		offset := r.URL.Query().Get("offset")
		switch r.URL.Path {
		case "/proxy/network/integration/v1/sites":
			fmt.Fprintf(w, `{"data":[{"id":"site-%s","name":"Test"}],"offset":%s,"totalCount":2}`, offset, offset)
		case "/proxy/network/integration/v1/sites/site-0/vpn/servers", "/proxy/network/integration/v1/sites/site-1/vpn/servers":
			fmt.Fprint(w, `{"data":[{"id":"vpn","name":"Home","type":"WIREGUARD","enabled":true}],"totalCount":1}`)
		default:
			t.Error("unexpected path", r.URL.Path)
		}
	}))
	defer srv.Close()
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
	sites, err := Inspect(t.Context(), srv.URL, "sample", ca)
	if err != nil || len(sites) != 2 || !sites[1].Servers[0].Enabled || sites[1].Servers[0].Type != "WIREGUARD" || calls.Load() != 4 {
		t.Fatalf("inventory failed: %v", err)
	}
	for _, bad := range []string{"http://gateway", "https://user:pass@example.org", srv.URL + "/other"} {
		if _, err := Inspect(t.Context(), bad, "sample", ca); err == nil {
			t.Fatal("unsafe console URL accepted")
		}
	}
}

func TestNeverFollowRedirect(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Location", "/other")
		w.WriteHeader(302)
		fmt.Fprint(w, "secret-body")
	}))
	defer srv.Close()
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
	_, err := Inspect(t.Context(), srv.URL, "sample", ca)
	if err == nil || calls.Load() != 1 || strings.Contains(err.Error(), "sample") || strings.Contains(err.Error(), "secret-body") {
		t.Fatal("redirect or credential leak")
	}
}
