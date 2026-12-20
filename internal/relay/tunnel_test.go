package relay

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/azide0x37/foothold/internal/config"
	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun/netstack"
)

// This fixture runs both peers on loopback UDP. The "remote" TCP server lives
// only inside the second network stack. Nothing touches an OS route or a LAN.
func loopbackPeer(t *testing.T, media http.Handler, setup ...func(*config.Tunnel, *netstack.Net)) *Tunnel {
	t.Helper()
	key := func() *ecdh.PrivateKey {
		k, err := ecdh.X25519().GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	server, client := key(), key()
	psk := make([]byte, 32)
	rand.Read(psk)
	tcfg := config.Tunnel{Address: netip.MustParseAddr("10.0.99.9"), Media: netip.MustParseAddr("192.168.1.10"),
		Endpoint:   "gateway.example.org:51820",
		PrivateKey: base64.StdEncoding.EncodeToString(client.Bytes()), PublicKey: base64.StdEncoding.EncodeToString(server.PublicKey().Bytes()),
		PresharedKey: base64.StdEncoding.EncodeToString(psk)}
	if err := tcfg.Validate(); err != nil {
		t.Fatal(err)
	}
	tun, stack, err := netstack.CreateNetTUN([]netip.Addr{tcfg.Media}, nil, 1320)
	if err != nil {
		t.Fatal(err)
	}
	d := device.NewDevice(tun, conn.NewDefaultBind(), device.NewLogger(device.LogLevelSilent, ""))
	t.Cleanup(d.Close)
	settings := fmt.Sprintf("private_key=%s\nlisten_port=0\npublic_key=%s\npreshared_key=%s\nallowed_ip=%s/32\n",
		hex.EncodeToString(server.Bytes()), hex.EncodeToString(client.PublicKey().Bytes()), hex.EncodeToString(psk), tcfg.Address)
	if d.IpcSet(settings) != nil || d.Up() != nil {
		t.Fatal("failed to start synthetic peer")
	}
	info, err := d.IpcGet()
	if err != nil {
		t.Fatal(err)
	}
	port := regexp.MustCompile(`listen_port=([0-9]+)`).FindStringSubmatch(info)
	if len(port) != 2 || port[1] == "0" {
		t.Fatal("no UDP port")
	}
	listener, err := stack.ListenTCPAddrPort(netip.AddrPortFrom(tcfg.Media, config.MediaPort))
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: media}
	go srv.Serve(listener)
	t.Cleanup(func() { srv.Close() })
	for _, setupExtra := range setup {
		setupExtra(&tcfg, stack)
	}
	if err := tcfg.Validate(); err != nil {
		t.Fatal(err)
	}
	wg, err := openAt(tcfg, "127.0.0.1:"+port[1])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(wg.Close)
	return wg
}

func TestMediaThroughRealWireGuard(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/System/Info/Public", func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.RemoteAddr, "10.0.99.9:") {
			t.Error("not from tunnel")
		}
		io.WriteString(w, `{"Id":"fixture","LocalAddress":"http://192.168.1.10:8096","ServerName":"Picture House","ProductName":"Jellyfin Server"}`)
	})
	movie := bytes.Repeat([]byte("synthetic movie frame\n"), 64*1024)
	mux.HandleFunc("/Videos/demo/stream", func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "192.168.1.10:8096" || r.URL.Query().Get("api_key") != "test" || r.Header.Get("X-Emby-Authorization") != "test" {
			t.Error("upstream identity or client authorization lost")
		}
		if r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("X-Real-IP") != "" || r.Header.Get("Forwarded") != "" {
			t.Error("untrusted proxy headers reached media server")
		}
		http.ServeContent(w, r, "movie.mp4", time.Time{}, bytes.NewReader(movie))
	})
	mux.HandleFunc("/socket", func(w http.ResponseWriter, r *http.Request) {
		c, b, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(5 * time.Second))
		fmt.Fprint(b, "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n")
		b.Flush()
		line, _ := b.ReadString('\n')
		io.WriteString(c, line)
	})
	wg := loopbackPeer(t, mux)
	id, err := wg.Probe(t.Context())
	if err != nil || id.ID != "fixture" {
		t.Fatalf("probe: %#v %v", id, err)
	}
	var ready atomic.Pointer[Identity]
	ready.Store(&id)
	lan := netip.MustParsePrefix("192.168.1.77/24") // same subnet at both homes
	h := handler(lan, "foothold-demo", &ready, wg.proxy(lan), &wg.listeners)
	// Replace the loopback metadata with the simulated Roku's LAN identity.
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.RemoteAddr = "192.168.1.10:1234"
		r.Host = "192.168.1.77:8096"
		h.ServeHTTP(w, r)
	}))
	defer front.Close()
	req, _ := http.NewRequest("GET", front.URL+"/Videos/demo/stream?api_key=test", nil)
	req.Header.Set("Range", "bytes=203-525777")
	req.Header.Set("X-Emby-Authorization", "test")
	req.Header.Set("X-Forwarded-For", "10.0.0.1")
	req.Header.Set("X-Real-IP", "10.0.0.1")
	req.Header.Set("Forwarded", "for=10.0.0.1")
	client := front.Client()
	client.Timeout = 15 * time.Second
	for path, expected := range map[string]string{"/System/Info/Public": "http://192.168.1.77:8096", "/tv": "http://192.168.1.77:8096"} {
		response, err := client.Get(front.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err != nil || response.StatusCode != 200 || !strings.Contains(string(body), expected) || strings.Contains(string(body), "192.168.1.10") {
			t.Fatal("advertised the wrong household address")
		}
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil || res.StatusCode != 206 || !bytes.Equal(data, movie[203:525778]) {
		t.Fatalf("range response %d, %d bytes, %v", res.StatusCode, len(data), err)
	}
	conn, err := net.DialTimeout("tcp", front.Listener.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	fmt.Fprint(conn, "GET /socket HTTP/1.1\r\nHost: 192.168.1.77:8096\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n")
	reader := bufio.NewReader(conn)
	upgrade, err := http.ReadResponse(reader, nil)
	if err != nil || upgrade.StatusCode != 101 {
		t.Fatalf("upgrade failed: %v", err)
	}
	fmt.Fprintln(conn, "upgraded stream")
	if line, _ := reader.ReadString('\n'); line != "upgraded stream\n" {
		t.Fatal("bidirectional stream did not survive upgrade")
	}
	for _, dst := range []string{"192.168.1.10:22", "192.168.1.11:8096", "example.org:8096"} {
		if c, err := wg.transport.DialContext(context.Background(), "tcp", dst); err == nil {
			c.Close()
			t.Fatal("allowed another service")
		}
	}
}

func TestRejectNonJellyfinAndRedirect(t *testing.T) {
	var hit atomic.Int32
	wg := loopbackPeer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hit.Add(1) == 1 {
			http.Redirect(w, r, "/admin", 302)
			return
		}
		io.WriteString(w, `{"Id":"not-a-media-server","ProductName":"Other"}`)
	}))
	for i := int32(1); i <= 2; i++ {
		if _, err := wg.Probe(t.Context()); err == nil || hit.Load() != i {
			t.Fatal("probe accepted or followed an unexpected response")
		}
	}
}

func TestLANAndDiscovery(t *testing.T) {
	var ready atomic.Pointer[Identity]
	lan := netip.MustParsePrefix("192.168.5.33/24")
	h := handler(lan, "foothold-demo", &ready, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }), new(atomic.Pointer[serviceStatus]))
	call := func(method, host, src string, abs bool) int {
		r := httptest.NewRequest(method, "/", nil)
		r.Host = host
		r.RemoteAddr = src
		if abs {
			r.URL.Scheme = "http"
			r.URL.Host = "other.test"
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	host, src := "foothold-demo.local:8096", "192.168.5.4:123"
	if call("GET", host, src, false) != 503 || discovery("Who is JellyfinServer?", nil, lan.Addr()) != nil {
		t.Fatal("advertised before health check")
	}
	ready.Store(&Identity{ID: "fixture", Name: "Home"})
	if call("GET", host, src, false) != 204 || call("GET", "192.168.5.33:8096", src, false) != 204 || call("GET", "other.test", src, false) != 403 ||
		call("GET", host, "192.168.4.7:123", false) != 403 || call("GET", host, src, true) != 400 || call("CONNECT", host, src, false) != 400 {
		t.Fatal("incorrect proxy boundary")
	}
	var got map[string]any
	reply := discovery("who is JellyfinServer?", ready.Load(), lan.Addr())
	if json.Unmarshal(reply, &got) != nil || got["Address"] != "http://192.168.5.33:8096" || got["Id"] != "fixture" || got["Name"] != "Home" || discovery("other", ready.Load(), lan.Addr()) != nil {
		t.Fatal("unexpected discovery response")
	}
}

func TestServiceAddresses(t *testing.T) {
	for _, tt := range []struct {
		state      *serviceStatus
		show, hide string
	}{
		{nil, "Jellyfin is ready", "Shared services"},
		{&serviceStatus{Ports: []uint16{1883, 2283}}, "192.168.0.2:2283", "Shared services"},
		{&serviceStatus{Dynamic: true, Ports: []uint16{1883}}, "192.168.0.2:1883", "Prepared ports"},
		{&serviceStatus{Dynamic: true, Paused: true}, "paused", "1883"},
	} {
		w := httptest.NewRecorder()
		status(w, "192.168.0.2", true, tt.state)
		if b := w.Body.String(); !strings.Contains(b, tt.show) || strings.Contains(b, tt.hide) {
			t.Fatalf("unexpected viewer status for %+v", tt.state)
		}
	}
}
