package relay

import (
	"context"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
)

// Only one HTTP origin is reachable. DialContext pins its address inside the
// WireGuard stack, independently of both the Host header and the local Wi-Fi.
func (t *Tunnel) ProbeWeb(ctx context.Context) error {
	if t.web == nil {
		return errors.New("no web app selected")
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, t.target.String()+"/", nil)
	if err != nil {
		return err
	}
	req.Host = t.web.Host
	res, err := t.transport.RoundTrip(req)
	if err != nil {
		return errors.New("no web app reply through WireGuard")
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 400 && res.StatusCode != http.StatusUnauthorized {
		return errors.New("web app rejected the status check")
	}
	return nil
}

func stripIdentity(h http.Header) {
	for k := range h {
		if strings.HasPrefix(strings.ToLower(k), "x-forwarded-") {
			h.Del(k)
		}
	}
	for _, k := range []string{"X-Real-IP", "Remote-User", "X-Remote-User", "X-Auth-Request-User", "X-Original-URL", "X-Rewrite-URL"} {
		h.Del(k)
	}
}

func (t *Tunnel) webHandler(lan netip.Prefix, host string) http.Handler {
	upstream := t.web.Host
	proxy := &httputil.ReverseProxy{
		Transport: t.transport,
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(t.target)
			r.Out.Host = upstream
			stripIdentity(r.Out.Header)
			// Never turn a third-party Origin into a trusted one. Only the
			// exact local origin has already passed the browser boundary below.
			if r.In.Header.Get("Origin") != "" {
				r.Out.Header.Set("Origin", "http://"+upstream)
			}
			r.Out.Header.Del("Referer")
		},
		ModifyResponse: func(res *http.Response) error {
			if loc := res.Header.Get("Location"); loc != "" {
				if u, err := url.Parse(loc); err == nil && (u.Host == upstream || u.Host == t.target.Host) && (u.Scheme == "http" || u.Scheme == "https" || u.Scheme == "") {
					if strings.HasPrefix(u.Path, "//") || strings.Contains(u.Path, `\`) {
						return errors.New("invalid upstream redirect")
					}
					u.Host, u.Scheme, u.User = "", "", nil
					if u.Path == "" {
						u.Path = "/"
					}
					res.Header.Set("Location", u.String())
				}
			}
			return nil
		},
		ErrorLog: log.New(io.Discard, "", 0),
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, "Web app unavailable", http.StatusBadGateway)
		},
	}
	port := ":" + t.target.Port()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.ToLower(r.Host)
		if !clientAllowed(r.RemoteAddr, lan) || (name != lan.Addr().String()+port && name != host+".local"+port && name != host+port) {
			http.Error(w, "Local clients only", http.StatusForbidden)
			return
		}
		if r.Method == http.MethodConnect || r.URL.IsAbs() || !strings.HasPrefix(r.URL.Path, "/") || strings.HasPrefix(r.URL.Path, "//") {
			http.Error(w, "Invalid request", http.StatusBadRequest)
			return
		}
		origins := r.Header.Values("Origin")
		needsOrigin := (r.Method != "GET" && r.Method != "HEAD" && r.Method != "OPTIONS") || r.Header.Get("Upgrade") != ""
		if len(origins) > 1 || (len(origins) == 1 && origins[0] != "http://"+name) || (len(origins) == 0 && needsOrigin) {
			http.Error(w, "Expected the local app origin", http.StatusForbidden)
			return
		}
		proxy.ServeHTTP(w, r)
	})
}

// A web-only Pi starts neither a Jellyfin listener nor UDP discovery.
func (t *Tunnel) serveWeb(ctx context.Context, iface, host string, lan netip.Prefix) error {
	var ready atomic.Pointer[Identity]
	failures := make(chan error, 2)
	for port, handler := range map[uint16]http.Handler{80: t.directory(lan, host, &ready), t.web.Port: t.webHandler(lan, host)} {
		l, err := net.ListenTCP("tcp4", net.TCPAddrFromAddrPort(netip.AddrPortFrom(lan.Addr(), port)))
		if err != nil {
			return err
		}
		defer l.Close()
		srv := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 64 << 10, ErrorLog: log.New(io.Discard, "", 0)}
		defer srv.Close()
		go func() { failures <- srv.Serve(l) }()
	}
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	misses := 0
	for {
		if err := t.ProbeWeb(ctx); err != nil {
			ready.Store(nil)
			misses++
			if misses >= 4 {
				return err
			}
		} else {
			ready.Store(&Identity{Name: t.web.Name})
			misses = 0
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
