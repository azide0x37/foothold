package config

import (
	"crypto/ed25519"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"
)

const MaxPorts = 32

// Shares is an immutable boundary installed with the card. Fixed entries are
// listeners whose authorization is enforced at the gateway. Catalog mode only
// listens for signed, active grants to one of the explicitly pinned hosts.
type Shares struct {
	Listings        Listings         `json:",omitempty"`
	Fixed           []netip.AddrPort `json:",omitempty"`
	Hosts           []netip.Addr     `json:",omitempty"`
	Catalog         netip.AddrPort   `json:",omitzero"`
	VerificationKey []byte           `json:",omitempty"`
}

func (s Shares) Dynamic() bool { return s.Catalog.IsValid() }
func (s Shares) Notice() string {
	if s.Dynamic() {
		return "The library owner can add more TCP services for everyone on this network. Foothold applies changes automatically."
	}
	if len(s.Fixed) == 0 {
		return ""
	}
	ports := make([]string, len(s.Fixed))
	for i, v := range s.Fixed {
		ports[i] = strconv.Itoa(int(v.Port()))
	}
	if len(ports) == 1 {
		return "The library owner can also share a service on TCP port " + ports[0] + "."
	}
	return "The library owner can also share services on TCP ports " + strings.Join(ports, ", ") + "."
}

func (s Shares) Validate(peer netip.Addr) error {
	if len(s.Hosts) > MaxPorts+1 {
		return errors.New("too many service hosts")
	}
	for i, h := range s.Hosts {
		if !h.Is4() || !h.IsPrivate() || h == peer || slices.Contains(s.Hosts[:i], h) {
			return errors.New("invalid or duplicate service host")
		}
	}
	if s.Dynamic() {
		if !s.Catalog.Addr().Is4() || !s.Catalog.Addr().IsPrivate() || s.Catalog.Addr() == peer || s.Catalog.Port() < 1024 || s.Catalog.Port() == MediaPort ||
			len(s.VerificationKey) != ed25519.PublicKeySize || len(s.Hosts) == 0 || len(s.Fixed) != 0 {
			return errors.New("invalid service catalog")
		}
	} else if len(s.VerificationKey) != 0 {
		return errors.New("unexpected catalog key")
	}
	if err := s.Listings.Validate(s.Catalog.Port()); err != nil {
		return err
	}
	if !s.Dynamic() && len(s.Listings.For(s.Fixed)) != len(s.Listings) {
		return errors.New("each service label needs a port in --allow or --reserve")
	}
	return s.Check(s.Fixed)
}

// Check rejects a whole update if any member violates the card's policy.
// There is no traffic-selected destination and no port translation.
func (s Shares) Check(entries []netip.AddrPort) error {
	if len(entries) > MaxPorts {
		return fmt.Errorf("at most %d additional services per Pi", MaxPorts)
	}
	seen := map[uint16]bool{}
	for _, a := range entries {
		if !slices.Contains(s.Hosts, a.Addr()) || a.Port() < 1024 || a.Port() == MediaPort || a.Port() == s.Catalog.Port() || seen[a.Port()] {
			return fmt.Errorf("unapproved host or reserved or duplicate TCP port %d", a.Port())
		}
		if !s.Dynamic() && !slices.Contains(s.Fixed, a) {
			return errors.New("port was not prepared on this card")
		}
		seen[a.Port()] = true
	}
	return nil
}

func Targets(input string, defaultIP netip.Addr) ([]netip.AddrPort, error) {
	if input == "" {
		return nil, nil
	}
	var entries []netip.AddrPort
	for _, spec := range strings.Split(input, ",") {
		spec = strings.TrimSpace(spec)
		if !strings.Contains(spec, ":") {
			spec = defaultIP.String() + ":" + spec
		}
		a, err := netip.ParseAddrPort(spec)
		if err != nil || !a.Addr().Is4() || !a.Addr().IsPrivate() || a.Port() < 1024 || a.Port() == MediaPort {
			return nil, errors.New("expected [private-IPv4:]port from 1024 to 65535, excluding 8096")
		}
		entries = append(entries, a)
	}
	return entries, nil
}
