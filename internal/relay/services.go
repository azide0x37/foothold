package relay

import (
	"context"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"sync"
	"time"

	"github.com/azide0x37/foothold/internal/catalog"
	"github.com/azide0x37/foothold/internal/config"
)

// A listener has exactly one pinned target. Clients do not supply a URL,
// address, port or forwarding instruction. No listener exists inside the tunnel.
type binding struct {
	listener net.Listener
	cancel   context.CancelFunc
}
type ports struct {
	lan    netip.Prefix
	active map[netip.AddrPort]binding
	dial   func(context.Context, netip.AddrPort) (net.Conn, error)
	slots  chan struct{}
}

func (p *ports) apply(ctx context.Context, want []netip.AddrPort) error {
	for target, b := range p.active {
		if !slices.Contains(want, target) {
			b.cancel()
			b.listener.Close()
			delete(p.active, target)
		}
	}
	var failures error
	for _, target := range want {
		if _, ok := p.active[target]; ok {
			continue
		}
		local := netip.AddrPortFrom(p.lan.Addr(), target.Port())
		l, err := net.ListenTCP("tcp4", net.TCPAddrFromAddrPort(local))
		if err != nil {
			failures = errors.Join(failures, err)
			continue
		}
		child, cancel := context.WithCancel(ctx)
		p.active[target] = binding{l, cancel}
		go p.accept(child, l, target)
	}
	return failures
}

func (p *ports) accept(ctx context.Context, l net.Listener, target netip.AddrPort) {
	for {
		in, err := l.Accept()
		if err != nil {
			return
		}
		if !clientAllowed(in.RemoteAddr().String(), p.lan) {
			in.Close()
			continue
		}
		select {
		case p.slots <- struct{}{}:
			go func() {
				defer func() { <-p.slots }()
				p.serve(ctx, in, target)
			}()
		default:
			in.Close()
		}
	}
}
func (p *ports) serve(ctx context.Context, in net.Conn, target netip.AddrPort) {
	defer in.Close()
	deadline, cancel := context.WithTimeout(ctx, 10*time.Second)
	out, err := p.dial(deadline, target)
	cancel()
	if err != nil {
		return
	}
	defer out.Close()
	// Revocation interrupts active connections as well as new accepts.
	stop := context.AfterFunc(ctx, func() { in.Close(); out.Close() })
	defer stop()
	var wg sync.WaitGroup
	copyStream := func(dst, src net.Conn) {
		defer wg.Done()
		_, err := io.Copy(dst, src)
		if c, ok := dst.(interface{ CloseWrite() error }); ok && err == nil {
			_ = c.CloseWrite()
			_ = src.SetWriteDeadline(time.Now().Add(30 * time.Second))
			_ = dst.SetReadDeadline(time.Now().Add(30 * time.Second))
		} else {
			in.Close()
			out.Close()
		}
	}
	wg.Add(2)
	go copyStream(out, in)
	copyStream(in, out)
	wg.Wait()
}

type serviceStatus struct {
	Dynamic, Paused, Conflict bool
	Ports                     []uint16
	Listings                  config.Listings
	reachable                 func() []uint16
}

// Grants retrieves a fresh signed list through the same path on the Pi and during preflight.
func (t *Tunnel) Grants(ctx context.Context) (catalog.Snapshot, error) {
	if !t.shares.Dynamic() {
		return catalog.Snapshot{}, errors.New("no service catalog on this card")
	}
	via := &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		if network != "tcp" || address != t.shares.Catalog.String() {
			return nil, errors.New("unexpected catalog destination")
		}
		return t.dial(ctx, t.shares.Catalog)
	}}
	defer via.CloseIdleConnections()
	return catalog.Fetch(ctx, t.shares, via)
}

func (t *Tunnel) services(ctx context.Context, lan netip.Prefix, done chan<- struct{}) {
	defer close(done)
	p := ports{lan: lan, active: map[netip.AddrPort]binding{}, slots: make(chan struct{}, 48), dial: t.dial}
	defer p.apply(ctx, nil)
	shares := t.shares
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		status := &serviceStatus{Dynamic: shares.Dynamic(), Listings: shares.Listings}
		want := shares.Fixed
		if shares.Dynamic() {
			grants, err := t.Grants(ctx)
			want = grants.Services
			if grants.Listings != nil {
				status.Listings = grants.Listings
			}
			if err != nil {
				if ctx.Err() == nil {
					log.Print("additional TCP services paused: ", err)
				}
				status.Paused = true
				want = nil
			}
		}
		if ctx.Err() != nil {
			return
		}
		if err := p.apply(ctx, want); err != nil {
			log.Print("local service unavailable: ", err)
			status.Conflict = true
		}
		for addr := range p.active {
			status.Ports = append(status.Ports, addr.Port())
		}
		slices.Sort(status.Ports)
		if !shares.Dynamic() && len(status.Ports) > 0 {
			// Freeze the set of bound targets. A browser can never select
			// the destination or trigger more than one check per interval.
			targets := make([]netip.AddrPort, 0, len(p.active))
			for addr := range p.active {
				targets = append(targets, addr)
			}
			status.reachable = sync.OnceValue(func() []uint16 { return t.reachable(ctx, targets) })
		}
		if shares.Dynamic() || len(shares.Fixed) > 0 {
			t.listeners.Store(status)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// A reserved listener only proves that the Pi has a local socket. In fixed
// mode confirm the pinned service accepts TCP over WireGuard before listing it.
// No application bytes are sent. There is no background traffic without viewers.
func (t *Tunnel) reachable(ctx context.Context, targets []netip.AddrPort) []uint16 {
	var wg sync.WaitGroup
	slots := make(chan struct{}, 8)
	results := make(chan uint16, len(targets))
	for _, a := range targets {
		if ctx.Err() != nil {
			break
		}
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			connect, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
			defer cancel()
			c, err := t.dial(connect, a)
			if err == nil {
				c.Close()
				results <- a.Port()
			}
		})
	}
	wg.Wait()
	close(results)
	var active []uint16
	for port := range results {
		active = append(active, port)
	}
	slices.Sort(active)
	return active
}
