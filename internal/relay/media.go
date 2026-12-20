package relay

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/azide0x37/foothold/internal/config"
)

type Identity struct {
	ID      string `json:"Id"`
	Name    string `json:"ServerName"`
	Product string `json:"ProductName"`
}

func (t *Tunnel) Probe(ctx context.Context) (Identity, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, t.target.String()+"/System/Info/Public", nil)
	if err != nil {
		return Identity{}, err
	}
	res, err := t.transport.RoundTrip(r) // no redirects
	if err != nil {
		return Identity{}, errors.New("no Jellyfin reply through WireGuard")
	}
	defer res.Body.Close()
	var id Identity
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&id) != nil ||
		id.ID == "" || len(id.ID) > 128 || len(id.Name) > 256 || !strings.HasPrefix(strings.ToLower(id.Product), "jellyfin") {
		return Identity{}, errors.New("the configured address did not return Jellyfin public info")
	}
	return id, nil
}

func serverInfo(path string) bool {
	return strings.EqualFold(path, "/System/Info/Public") || strings.EqualFold(path, "/System/Info")
}

// Some clients remember LocalAddress from the server itself. Keep those clients
// on the Pi even if both households have an identical media-server LAN address.
func (t *Tunnel) localize(res *http.Response, local string) error {
	if loc := res.Header.Get("Location"); loc != "" {
		u, err := url.Parse(loc)
		if err == nil && u.Host == t.target.Host {
			u.Scheme, u.Host, u.User = "", "", nil
			res.Header.Set("Location", u.String())
		}
	}
	if res.Request.Method != "GET" || !serverInfo(res.Request.URL.Path) || res.StatusCode != 200 {
		return nil
	}
	defer res.Body.Close()
	const limit = 256 << 10
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	var fields map[string]json.RawMessage
	if err != nil || len(b) > limit || json.Unmarshal(b, &fields) != nil || fields == nil {
		return errors.New("invalid server information")
	}
	fields["LocalAddress"], _ = json.Marshal(local)
	b, err = json.Marshal(fields)
	if err != nil {
		return err
	}
	res.Body = io.NopCloser(bytes.NewReader(b))
	res.ContentLength = int64(len(b))
	res.Header.Set("Content-Length", strconv.Itoa(len(b)))
	res.Header.Del("ETag")
	return nil
}

func (t *Tunnel) proxy(lan netip.Prefix) http.Handler {
	local := "http://" + netip.AddrPortFrom(lan.Addr(), config.MediaPort).String()
	return &httputil.ReverseProxy{
		Transport: t.transport,
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(t.target)
			if serverInfo(r.Out.URL.Path) {
				r.Out.Header.Set("Accept-Encoding", "identity")
			}
			// No forwarded identity from untrusted clients. Go also strips Forwarded and X-Forwarded-* defaults.
			for k := range r.Out.Header {
				if strings.HasPrefix(strings.ToLower(k), "x-forwarded-") || strings.EqualFold(k, "X-Real-IP") {
					r.Out.Header.Del(k)
				}
			}
		},
		ModifyResponse: func(res *http.Response) error { return t.localize(res, local) },
		ErrorLog:       log.New(io.Discard, "", 0), // Jellyfin URLs can include API keys
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, "The Jellyfin server is unavailable. Try again shortly.", http.StatusBadGateway)
		},
	}
}

func clientAllowed(addr string, lan netip.Prefix) bool {
	src, err := netip.ParseAddrPort(addr)
	return err == nil && lan.Contains(src.Addr()) && src.Addr().IsPrivate() && src.Addr() != lan.Addr()
}

func handler(lan netip.Prefix, host string, ready *atomic.Pointer[Identity], proxy http.Handler, listeners *atomic.Pointer[serviceStatus]) http.Handler {
	ip := lan.Addr().String()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.ToLower(strings.TrimSuffix(r.Host, ":8096"))
		if !clientAllowed(r.RemoteAddr, lan) || (name != ip && name != host+".local" && name != host) {
			http.Error(w, "Local clients only", http.StatusForbidden)
			return
		}
		if r.Method == http.MethodConnect || r.URL.IsAbs() || !strings.HasPrefix(r.URL.Path, "/") {
			http.Error(w, "Invalid request", http.StatusBadRequest)
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/tv" {
			status(w, ip, ready.Load() != nil, listeners.Load())
			return
		}
		if ready.Load() == nil {
			w.Header().Set("Retry-After", "10")
			http.Error(w, "Foothold joined Wi-Fi. Waiting for Jellyfin over WireGuard.", http.StatusServiceUnavailable)
			return
		}
		proxy.ServeHTTP(w, r)
	})
}

func discovery(payload string, id *Identity, addr netip.Addr) []byte {
	if id == nil || !strings.EqualFold(strings.TrimSpace(payload), "Who is JellyfinServer?") {
		return nil
	}
	response := struct {
		Address, Id, Name string
		EndpointAddress   *string
	}{
		"http://" + netip.AddrPortFrom(addr, config.MediaPort).String(), id.ID, id.Name, nil}
	data, _ := json.Marshal(response)
	return data
}

func answerDiscovery(c *net.UDPConn, lan netip.Prefix, ready *atomic.Pointer[Identity]) error {
	var buf [128]byte
	var start time.Time
	count := 0
	for {
		n, src, err := c.ReadFromUDPAddrPort(buf[:])
		if err != nil {
			return err
		}
		if time.Since(start) > time.Second {
			start = time.Now()
			count = 0
		}
		if count >= 24 || !clientAllowed(src.String(), lan) {
			continue
		}
		if reply := discovery(string(buf[:n]), ready.Load(), lan.Addr()); reply != nil {
			count++
			_, _ = c.WriteToUDPAddrPort(reply, src)
		}
	}
}

// LAN returns the current address with its prefix length, not the masked network.
func LAN(iface string) (netip.Prefix, error) {
	i, err := net.InterfaceByName(iface)
	if err != nil {
		return netip.Prefix{}, err
	}
	addrs, err := i.Addrs()
	if err != nil {
		return netip.Prefix{}, err
	}
	for _, a := range addrs {
		p, err := netip.ParsePrefix(a.String())
		if err == nil && p.Addr().Is4() && p.Addr().IsPrivate() && p.Bits() >= 8 && p.Addr().String() != config.SetupIP {
			return p, nil
		}
	}
	return netip.Prefix{}, errors.New("waiting for a private Wi-Fi address")
}

// Serve is run by systemd. Restart on lease changes or persistent outages to
// re-resolve a dynamic endpoint without ever attempting a cleartext fallback.
func (t *Tunnel) Serve(ctx context.Context, iface, host string) error {
	lan, err := LAN(iface)
	if err != nil {
		return err
	}
	tcp, err := net.ListenTCP("tcp4", net.TCPAddrFromAddrPort(netip.AddrPortFrom(lan.Addr(), config.MediaPort)))
	if err != nil {
		return err
	}
	defer tcp.Close()
	udp, err := net.ListenUDP("udp4", &net.UDPAddr{Port: config.DiscoveryPort})
	if err != nil {
		return err
	}
	defer udp.Close()
	services, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go t.services(services, lan, done)
	defer func() { stop(); <-done }()
	var ready atomic.Pointer[Identity]
	srv := &http.Server{Handler: handler(lan, host, &ready, t.proxy(lan), &t.listeners), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 64 << 10, ErrorLog: log.New(io.Discard, "", 0)}
	defer srv.Close()
	failures := make(chan error, 3)
	// The setup AP and its HTTP server have stopped. Bind only the current
	// Wi-Fi address. An occupied port must not take down playback or discovery.
	if web, err := net.ListenTCP("tcp4", net.TCPAddrFromAddrPort(netip.AddrPortFrom(lan.Addr(), 80))); err != nil {
		log.Print("Service page unavailable: ", err)
	} else {
		home := &http.Server{Handler: t.directory(lan, host, &ready), ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192, ErrorLog: log.New(io.Discard, "", 0)}
		defer home.Close()
		go func() { failures <- home.Serve(web) }()
	}
	go func() { failures <- srv.Serve(tcp) }()
	go func() { failures <- answerDiscovery(udp, lan, &ready) }()
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	misses := 0
	for {
		id, err := t.Probe(ctx)
		if err == nil {
			if ready.Swap(&id) == nil {
				log.Print("Jellyfin ready on ", tcp.Addr())
			}
			misses = 0
		} else {
			ready.Store(nil)
			misses++
			if misses >= 4 && len(t.shares.Fixed) == 0 && !t.shares.Dynamic() {
				return err
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case err := <-failures:
			return err
		case <-ticker.C:
			if current, err := LAN(iface); err != nil || current != lan {
				return errors.New("Wi-Fi address changed")
			}
		}
	}
}
