package provision

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/azide0x37/foothold/internal/catalog"
	"github.com/azide0x37/foothold/internal/config"
	"github.com/azide0x37/foothold/internal/unifi"
)

// Additional services never include the media origin or the control endpoint.
func (o Owner) services(rules []unifi.Rule) ([]netip.AddrPort, error) {
	var active []netip.AddrPort
	for _, r := range rules {
		if !r.Policy.Enabled {
			continue
		}
		ports, err := r.Ports()
		if err != nil {
			return nil, err
		}
		for _, port := range ports {
			a := netip.AddrPortFrom(r.Host, port)
			if a == o.Shares.Catalog || (port == config.MediaPort && r.Host == o.Media) {
				continue
			}
			active = append(active, a)
		}
	}
	if err := o.Shares.Check(active); err != nil {
		return nil, err
	}
	return active, nil
}

func (o Owner) verified(ctx context.Context, c *unifi.Client) ([]unifi.Rule, error) {
	if o.Peer.ID != "" {
		if _, err := c.LookupPeer(ctx, o.Server, o.Peer); err != nil {
			return nil, err
		}
	}
	return c.Verify(ctx, o.Boundary, o.Allows, o.Blocks)
}

// Change edits one destination policy in place. Keeping a single PUT per
// operation avoids partially applying a multi-service change across hosts.
func (o Owner) Change(ctx context.Context, c *unifi.Client, host, input string, grant, apply bool) (string, error) {
	h := o.Media
	var err error
	if host != "" {
		h, err = netip.ParseAddr(host)
		if err != nil {
			return "", err
		}
	}
	if !slices.Contains(o.Shares.Hosts, h) {
		return "", errors.New("this host was not pinned on the Pi")
	}
	want, err := config.Targets(input, h)
	if err != nil || len(want) == 0 {
		return "", errors.New("provide --ports with one or more comma-separated TCP numbers")
	}
	for _, a := range want {
		if a.Addr() != h {
			return "", errors.New("use --host and one destination per change")
		}
	}
	if err = o.Shares.Check(want); err != nil {
		return "", err
	}
	actual, err := o.verified(ctx, c)
	if err != nil {
		return "", err
	}
	idx := slices.IndexFunc(actual, func(r unifi.Rule) bool { return r.Host == h })
	if idx < 0 {
		return "", errors.New("missing target policy")
	}
	old := actual[idx]
	before, err := old.Ports()
	if err != nil {
		return "", err
	}
	if !old.Policy.Enabled {
		before = nil
	}
	ports := slices.Clone(before)
	for _, a := range want {
		p := a.Port()
		if grant && !slices.Contains(ports, p) {
			ports = append(ports, p)
		}
		if !grant {
			ports = slices.DeleteFunc(ports, func(n uint16) bool { return n == p })
		}
	}
	slices.Sort(ports)
	next := o.Boundary.Allow(h, ports, len(ports) > 0)
	next.Policy.ID = old.Policy.ID
	actual[idx] = next
	if _, err = o.services(actual); err != nil {
		return "", err
	}
	summary := fmt.Sprintf("%s to %s, TCP %v → %v", o.Boundary.Label, h, before, ports)
	if !apply || slices.Equal(before, ports) {
		return summary, nil
	}
	if err := c.SetPorts(ctx, o.Boundary, old, ports); err != nil {
		return summary, fmt.Errorf("port update not confirmed, check the named rule before retrying: %w", err)
	}
	checked, err := o.verified(ctx, c)
	if err != nil {
		return summary, fmt.Errorf("port write completed, gateway recheck failed: %w", err)
	}
	got, err := checked[idx].Ports()
	if err != nil || checked[idx].Policy.Enabled != (len(ports) > 0) || (len(ports) > 0 && !slices.Equal(got, ports)) {
		return summary, errors.New("port change could not be verified")
	}
	return summary, nil
}

// Catalog is a read-only publisher on Alice's network. Only a healthy
// startup verification permits it to serve. Reject requests on other IPs
// before they can generate API traffic.
func (o Owner) Catalog(ctx context.Context, c *unifi.Client) error {
	if !o.Shares.Dynamic() {
		return errors.New("this card uses fixed ports")
	}
	initial, err := c.Verify(ctx, o.Boundary, o.Allows, o.Blocks)
	if err != nil {
		return err
	}
	if _, err := o.services(initial); err != nil {
		return err
	}
	ln, err := net.ListenTCP("tcp4", net.TCPAddrFromAddrPort(o.Shares.Catalog))
	if err != nil {
		return err
	}
	defer ln.Close()
	var mu sync.Mutex
	var last time.Time
	load := func(req context.Context) ([]netip.AddrPort, error) {
		if !mu.TryLock() {
			return nil, errors.New("busy")
		}
		defer mu.Unlock()
		if time.Since(last) < 5*time.Second {
			return nil, errors.New("already checked")
		}
		last = time.Now()
		rules, err := c.Live(req, o.Boundary, o.Allows)
		if err != nil {
			return nil, err
		}
		return o.services(rules)
	}
	handler := catalog.Handler(o.Boundary.Peer, ed25519.PrivateKey(o.SigningKey), o.Shares.Listings, load)
	srv := http.Server{Handler: handler, MaxHeaderBytes: 4096, ReadTimeout: 5 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 10 * time.Second}
	stop := context.AfterFunc(ctx, func() { srv.Close() })
	defer stop()
	fmt.Println("Serving signed TCP grants on", net.JoinHostPort(o.Shares.Catalog.Addr().String(), strconv.Itoa(int(o.Shares.Catalog.Port()))), "for", o.Boundary.Label)
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
