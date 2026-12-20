// Package provision coordinates gateway, operator and card state. Planning
// uses GET only. No console credentials are written to the kit.
package provision

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/azide0x37/foothold/internal/config"
	"github.com/azide0x37/foothold/internal/kit"
	"github.com/azide0x37/foothold/internal/unifi"
)

type Options struct {
	Listings                                             config.Listings
	Name, Console, Site, Server, Endpoint, VPN, Internal string
	Media, Country, Profile                              string
	Allow, Reserve, Catalog                              string
	Out, Binary, Boot                                    string
}

type Owner struct {
	Version         int
	Status, Console string
	LocalName       string `json:",omitempty"`
	Media           netip.Addr
	Boundary        unifi.Boundary
	Server          unifi.Server
	Peer            unifi.Peer
	Allows, Blocks  []unifi.Rule
	Shares          config.Shares
	SigningKey      []byte `json:",omitempty"`
}
type Plan struct {
	Owner   Owner
	setup   config.Setup
	tunnel  config.Tunnel
	options Options
}

func New(ctx context.Context, c *unifi.Client, o Options) (*Plan, error) {
	if !regexp.MustCompile("^[a-zA-Z0-9_-]{1,24}$").MatchString(o.Name) {
		return nil, errors.New("use --name with 1–24 letters, numbers, hyphens or underscores")
	}
	if o.Boot != "" {
		if err := kit.CheckBoot(o.Boot); err != nil {
			return nil, err
		}
	}
	if _, err := os.Lstat(o.Out); !os.IsNotExist(err) {
		return nil, errors.New("choose a new private output directory")
	}
	media, err := netip.ParseAddr(o.Media)
	if err != nil || !media.Is4() || !media.IsPrivate() {
		return nil, errors.New("use a private Jellyfin IPv4 address")
	}
	setup, err := config.NewSetup(o.Country)
	if err != nil {
		return nil, err
	}
	p := &Plan{setup: setup, options: o, Owner: Owner{Version: 1, Status: "planned", Media: media, Console: strings.TrimRight(o.Console, "/")}}
	owner := &p.Owner
	owner.LocalName = setup.LocalName()
	enabled, err := config.Targets(o.Allow, media)
	if err != nil {
		return nil, err
	}
	standby, err := config.Targets(o.Reserve, media)
	if err != nil {
		return nil, err
	}
	all := append(slices.Clone(enabled), standby...)
	shares := config.Shares{Hosts: []netip.Addr{media}, Listings: o.Listings}
	for _, a := range all {
		if !slices.Contains(shares.Hosts, a.Addr()) {
			shares.Hosts = append(shares.Hosts, a.Addr())
		}
	}
	if o.Catalog != "" {
		shares.Catalog, err = netip.ParseAddrPort(o.Catalog)
		if err != nil {
			return nil, errors.New("use --catalog with the private IPv4 address and TCP port of Alice's catalog service")
		}
		shares.VerificationKey, owner.SigningKey, err = ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil, err
		}
	} else {
		shares.Fixed = all
	}
	if err := shares.Check(all); err != nil {
		return nil, err
	}
	if err := shares.Validate(netip.Addr{}); err != nil {
		return nil, err
	}
	site, err := c.Site(ctx, o.Site)
	if err != nil {
		return nil, err
	}
	label := "Foothold " + o.Name
	if o.Profile == "" {
		owner.Server, owner.Peer, p.tunnel, err = c.PlanPeer(ctx, site, o.Server, o.Endpoint, label, media)
		if err != nil {
			return nil, err
		}
	} else {
		if o.Server != "" || o.Endpoint != "" {
			return nil, errors.New("--peer already supplies the WireGuard server and endpoint")
		}
		profile, err := os.ReadFile(o.Profile)
		if err != nil {
			return nil, err
		}
		p.tunnel, err = config.Parse(bytes.NewReader(profile), o.Media)
		if err != nil {
			return nil, err
		}
		for _, addr := range append(slices.Clone(shares.Hosts), shares.Catalog.Addr()) {
			if !addr.IsValid() {
				continue
			}
			if _, err = config.Parse(bytes.NewReader(profile), addr.String()); err != nil {
				return nil, fmt.Errorf("profile does not cover %s: %w", addr, err)
			}
		}
	}
	p.tunnel.Shares = shares
	if err := p.tunnel.Validate(); err != nil {
		return nil, err
	}
	p.setup.Services = shares.Notice()
	owner.Shares = shares
	if o.VPN == "" {
		o.VPN = "VPN"
	}
	if o.Internal == "" {
		o.Internal = "Internal"
	}
	b, err := c.Boundary(ctx, site, o.VPN, o.Internal, label, p.tunnel.Address)
	if err != nil {
		return nil, err
	}
	owner.Boundary = b
	owner.Blocks = b.Blocks()
	grouped := map[netip.Addr][]uint16{media: {config.MediaPort}}
	hosts := slices.Clone(shares.Hosts)
	if shares.Dynamic() {
		h := shares.Catalog.Addr()
		grouped[h] = append(grouped[h], shares.Catalog.Port())
		if !slices.Contains(hosts, h) {
			hosts = append(hosts, h)
		}
	}
	for _, v := range enabled {
		grouped[v.Addr()] = append(grouped[v.Addr()], v.Port())
	}
	for _, h := range hosts {
		ports := grouped[h]
		active := len(ports) > 0
		if !active {
			// A separate standby host gets a disabled, narrowly scoped rule.
			for _, v := range standby {
				if v.Addr() == h {
					ports = append(ports, v.Port())
				}
			}
		}
		if len(ports) == 0 {
			return nil, errors.New("no explicit service ports")
		}
		owner.Allows = append(owner.Allows, b.Allow(h, ports, active))
	}
	return p, nil
}

func (p *Plan) Summary() string {
	var text strings.Builder
	o := p.Owner
	action := "Create"
	if o.Server.NetworkID == "" {
		action = "Use existing"
	}
	fmt.Fprintf(&text, "%s %s at %s via %s\n", action, o.Boundary.Label, o.Boundary.Peer, p.tunnel.Endpoint)
	fmt.Fprintf(&text, "Site %s, source zone %s, service zone %s.\n", o.Boundary.Site, o.Boundary.VPN, o.Boundary.Internal)
	fmt.Fprintf(&text, "Restrict this peer across %d zones. Block all other outbound traffic and new inbound connections.\n", len(o.Boundary.Zones))
	for _, r := range o.Allows {
		ports, _ := r.Ports()
		fmt.Fprintf(&text, "%s  TCP %v  enabled=%t\n", r.Policy.Name, ports, r.Policy.Enabled)
	}
	if p.setup.Services != "" {
		fmt.Fprintln(&text, p.setup.Services)
	}
	if p.options.Boot != "" {
		fmt.Fprintf(&text, "Write Pi boot files to %s after verifying the gateway.\n", p.options.Boot)
	}
	return text.String()
}

func save(dir string, owner *Owner) error {
	b, err := json.MarshalIndent(owner, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".owner-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, "owner.json"))
}

func Load(file, console string) (Owner, error) {
	var owner Owner
	b, err := os.ReadFile(file)
	if err != nil {
		return owner, err
	}
	if json.Unmarshal(b, &owner) != nil || owner.Version != 1 || owner.Status != "ready" || len(owner.Allows) == 0 || !owner.Media.IsPrivate() || !owner.Boundary.Peer.IsPrivate() || owner.Console != strings.TrimRight(console, "/") {
		return Owner{}, errors.New("need a ready owner file for this exact console")
	}
	if err := owner.Shares.Validate(owner.Boundary.Peer); err != nil {
		return Owner{}, err
	}
	if owner.Shares.Dynamic() && (len(owner.SigningKey) != ed25519.PrivateKeySize || !bytes.Equal(ed25519.PrivateKey(owner.SigningKey).Public().(ed25519.PublicKey), owner.Shares.VerificationKey)) {
		return Owner{}, errors.New("invalid catalog signing key")
	}
	return owner, nil
}

func (p *Plan) Apply(ctx context.Context, c *unifi.Client) (err error) {
	o := &p.Owner
	opt := p.options
	if o.Status != "planned" {
		return errors.New("plan already applied")
	}
	if opt.Boot != "" {
		if err := kit.CheckBoot(opt.Boot); err != nil {
			return err
		}
	}
	if err := kit.Write(opt.Out, opt.Binary, p.setup, p.tunnel); err != nil {
		return err
	}
	record := func() error { return save(opt.Out, o) }
	o.Status = "installing"
	if err := record(); err != nil {
		return err
	}
	peerAttempted := false
	defer func() {
		if err == nil || o.Status == "ready" {
			return
		}
		// If a POST timed out, do not guess whether the peer exists. Leave
		// restraints in place until its exact public identity is confirmed.
		rollback, stop := context.WithTimeout(context.Background(), 75*time.Second)
		defer stop()
		o.Status = "review required"
		var failure error
		if peerAttempted {
			failure = c.DeletePeer(rollback, o.Server, o.Peer)
		}
		if failure == nil {
			if o.Server.NetworkID == "" {
				// An imported peer may already be active. Retain its blocks.
				failure = errors.Join(c.DeleteInstalled(rollback, o.Boundary, o.Allows, nil),
					errors.New("check the imported peer and any remaining block rules manually"))
			} else {
				failure = c.DeleteInstalled(rollback, o.Boundary, o.Allows, o.Blocks)
			}
		}
		if failure == nil {
			o.Status = "rollback requested"
		}
		err = errors.Join(err, failure, record(), fmt.Errorf("do not use this kit, check %q policies in UniFi and %s/owner.json", o.Boundary.Label, opt.Out))
	}()
	if err = c.Install(ctx, o.Boundary, o.Allows, o.Blocks, record); err != nil {
		return err
	}
	before, err := c.Verify(ctx, o.Boundary, o.Allows, o.Blocks)
	if err != nil {
		return err
	}
	if !sameRules(before, o.Allows) {
		return errors.New("port rules changed before peer creation")
	}
	if o.Server.NetworkID != "" {
		peerAttempted = true
		created, e := c.CreatePeer(ctx, o.Server, o.Peer)
		if e != nil {
			return e
		}
		o.Peer = created
		if err = record(); err != nil {
			return err
		}
	}
	actual, e := c.Verify(ctx, o.Boundary, o.Allows, o.Blocks)
	if e != nil {
		return e
	}
	if !sameRules(actual, o.Allows) {
		return errors.New("port rules changed while provisioning")
	}
	o.Status = "ready"
	if err = record(); err != nil {
		o.Status = "review required"
		return err
	}
	// A card error leaves one verified peer and a complete private kit for
	// retry. Never recreate the peer or silently change its key.
	if opt.Boot != "" {
		if err = kit.Install(opt.Out, opt.Boot); err != nil {
			return fmt.Errorf("gateway ready, card incomplete. Retry with foothold write using %s: %w", opt.Out, err)
		}
	}
	return nil
}

func sameRules(a, b []unifi.Rule) bool {
	if len(a) != len(b) {
		return false
	}
	for i, x := range a {
		p, _ := x.Ports()
		q, _ := b[i].Ports()
		if x.Host != b[i].Host || x.Policy.Enabled != b[i].Policy.Enabled || !slices.Equal(p, q) {
			return false
		}
	}
	return true
}
