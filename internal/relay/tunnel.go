// Package relay exposes Jellyfin and approved services via in-process WireGuard.
// No TUN device, OS routes, inbound tunnel listeners or IP forwarding are needed.
package relay

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"sync/atomic"
	"time"

	"github.com/azide0x37/foothold/internal/config"
	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun/netstack"
)

type Tunnel struct {
	web       *config.WebApp
	peer      *device.Device
	target    *url.URL
	transport *http.Transport
	shares    config.Shares
	listeners atomic.Pointer[serviceStatus]
	dial      func(context.Context, netip.AddrPort) (net.Conn, error)
}

func hexKey(s string) string {
	b, _ := base64.StdEncoding.DecodeString(s) // validated before use
	return hex.EncodeToString(b)
}

func Open(ctx context.Context, t config.Tunnel) (*Tunnel, error) {
	if err := t.Validate(); err != nil {
		return nil, err
	}
	host, port, _ := net.SplitHostPort(t.Endpoint)
	lookup, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupNetIP(lookup, "ip4", host)
	if err != nil || len(ips) == 0 {
		return nil, errors.New("cannot resolve the WireGuard endpoint")
	}
	ip := ips[0].Unmap()
	if !ip.Is4() || !ip.IsGlobalUnicast() {
		return nil, errors.New("expected a unicast WireGuard endpoint")
	}
	return openAt(t, net.JoinHostPort(ip.String(), port))
}

func openAt(t config.Tunnel, endpoint string) (*Tunnel, error) {
	tun, stack, err := netstack.CreateNetTUN([]netip.Addr{t.Address}, nil, 1320)
	if err != nil {
		return nil, errors.New("cannot create isolated network stack")
	}
	dev := device.NewDevice(tun, conn.NewDefaultBind(), device.NewLogger(device.LogLevelSilent, ""))
	settings := fmt.Sprintf("private_key=%s\npublic_key=%s\nendpoint=%s\nallowed_ip=%s/32\npersistent_keepalive_interval=25\n",
		hexKey(t.PrivateKey), hexKey(t.PublicKey), endpoint, t.Media)
	ips := map[netip.Addr]bool{t.Media: true}
	for _, ip := range append(t.Shares.Hosts[:len(t.Shares.Hosts):len(t.Shares.Hosts)], t.Shares.Catalog.Addr()) {
		if ip.IsValid() && !ips[ip] {
			settings += "allowed_ip=" + ip.String() + "/32\n"
			ips[ip] = true
		}
	}
	if t.PresharedKey != "" {
		settings += "preshared_key=" + hexKey(t.PresharedKey) + "\n"
	}
	if dev.IpcSet(settings) != nil || dev.Up() != nil {
		dev.Close()
		return nil, errors.New("WireGuard refused the peer settings")
	}
	dial := func(ctx context.Context, dst netip.AddrPort) (net.Conn, error) {
		c, err := stack.DialContextTCPAddrPort(ctx, dst)
		if err != nil {
			return nil, err
		}
		return c, nil
	}
	target := netip.AddrPortFrom(t.Media, t.Port())
	transport := &http.Transport{
		DisableCompression: true, IdleConnTimeout: 65 * time.Second, ResponseHeaderTimeout: 90 * time.Second,
		MaxIdleConnsPerHost: 8, MaxConnsPerHost: 32,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			if network != "tcp" || address != target.String() {
				return nil, errors.New("denied unexpected HTTP destination")
			}
			ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			return dial(ctx, target)
		},
	}
	return &Tunnel{peer: dev, web: t.Web, target: &url.URL{Scheme: "http", Host: target.String()}, transport: transport, shares: t.Shares,
		dial: func(ctx context.Context, dst netip.AddrPort) (net.Conn, error) {
			if dst != t.Shares.Catalog || !t.Shares.Dynamic() {
				if err := t.Shares.Check([]netip.AddrPort{dst}); err != nil {
					return nil, err
				}
			}
			return dial(ctx, dst)
		}}, nil
}

func (t *Tunnel) Close() {
	t.transport.CloseIdleConnections()
	t.peer.Close()
}
