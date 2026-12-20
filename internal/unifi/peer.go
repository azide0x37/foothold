package unifi

// The Network Integration API only lists VPN servers. These three local
// Network compatibility calls are deliberately isolated from firewall CRUD.

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"

	"github.com/azide0x37/foothold/internal/config"
)

type network struct {
	ID       string `json:"_id"`
	Name     string
	Enabled  bool
	Kind     string      `json:"vpn_type"`
	Subnet   string      `json:"ip_subnet"`
	Public   string      `json:"wireguard_public_key"`
	Port     json.Number `json:"local_port"`
	Host     string      `json:"vpn_client_configuration_remote_ip_override"`
	WAN      string      `json:"wireguard_local_wan_ip"`
	IPv6     string      `json:"ipv6_subnet"`
	IPv6Mode string      `json:"ipv6_interface_type"`
}

type Peer struct {
	ID     string `json:"_id,omitempty"`
	Name   string `json:"name"`
	IP     string `json:"interface_ip"`
	Public string `json:"public_key"`
}
type Server struct{ SiteRef, NetworkID string }

func (s Server) usersPath() (string, error) {
	if !idPattern.MatchString(s.SiteRef) || !idPattern.MatchString(s.NetworkID) {
		return "", errors.New("invalid WireGuard server ID")
	}
	return "/v2/api/site/" + s.SiteRef + "/wireguard/" + s.NetworkID + "/users", nil
}

func (c *Client) peers(ctx context.Context, s Server) ([]Peer, error) {
	path, err := s.usersPath()
	if err != nil {
		return nil, err
	}
	var raw json.RawMessage
	if err := c.request(ctx, "GET", path+"?networkId="+s.NetworkID, nil, &raw); err != nil {
		return nil, err
	}
	var rows []Peer
	if json.Unmarshal(raw, &rows) != nil {
		var wrapped struct{ Data []Peer }
		if json.Unmarshal(raw, &wrapped) != nil {
			return nil, errors.New("unexpected WireGuard peer response")
		}
		rows = wrapped.Data
	}
	if rows == nil {
		return nil, errors.New("missing WireGuard peer inventory")
	}
	for _, p := range rows {
		if _, err := netip.ParseAddr(p.IP); err != nil || !idPattern.MatchString(p.ID) || p.Public == "" {
			return nil, errors.New("incomplete WireGuard peer inventory")
		}
	}
	return rows, nil
}

func allocate(subnet string, peers []Peer, name string) (netip.Addr, error) {
	p, err := netip.ParsePrefix(subnet)
	if err != nil || !p.Addr().Is4() || !p.Addr().IsPrivate() || p.Bits() < 8 || p.Bits() > 30 {
		return netip.Addr{}, errors.New("expected a private IPv4 WireGuard server subnet")
	}
	inUse := map[string]bool{p.Addr().String(): true}
	for _, u := range peers {
		if strings.EqualFold(name, u.Name) {
			return netip.Addr{}, errors.New("peer name already exists, refusing to rotate its key")
		}
		inUse[u.IP] = true
	}
	for a := p.Masked().Addr().Next(); p.Contains(a.Next()); a = a.Next() {
		if !inUse[a.String()] {
			return a, nil
		}
	}
	return netip.Addr{}, errors.New("no available peer address")
}

func (c *Client) PlanPeer(ctx context.Context, site Item, server, endpoint, name string, media netip.Addr) (Server, Peer, config.Tunnel, error) {
	var s Server
	var peer Peer
	var tunnel config.Tunnel
	if !idPattern.MatchString(site.InternalReference) {
		return s, peer, tunnel, errors.New("site has no usable local API reference")
	}
	var list struct{ Data []network }
	if err := c.request(ctx, "GET", "/api/s/"+site.InternalReference+"/rest/networkconf", nil, &list); err != nil {
		return s, peer, tunnel, fmt.Errorf("local peer API unavailable, use --peer with a dedicated export: %w", err)
	}
	var candidates []network
	for _, n := range list.Data {
		if n.Enabled && n.Kind == "wireguard-server" && (server == "" || n.ID == server || strings.EqualFold(n.Name, server)) {
			candidates = append(candidates, n)
		}
	}
	if len(candidates) != 1 {
		return s, peer, tunnel, errors.New("choose one enabled WireGuard server with --server")
	}
	n := candidates[0]
	if n.IPv6 != "" || (n.IPv6Mode != "" && n.IPv6Mode != "none" && n.IPv6Mode != "disabled") {
		return s, peer, tunnel, errors.New("use an IPv4-only WireGuard server for managed peers")
	}
	s = Server{site.InternalReference, n.ID}
	rows, err := c.peers(ctx, s)
	if err != nil {
		return s, peer, tunnel, fmt.Errorf("cannot list local WireGuard clients, use --peer if unsupported: %w", err)
	}
	ip, err := allocate(n.Subnet, rows, name)
	if err != nil {
		return s, peer, tunnel, err
	}
	if endpoint == "" {
		host := n.Host
		if host == "" {
			host = n.WAN
		}
		if host == "" {
			return s, peer, tunnel, errors.New("provide the reachable --endpoint host:port")
		}
		if a, e := netip.ParseAddr(host); e == nil && a.IsPrivate() {
			return s, peer, tunnel, errors.New("gateway reports a private WAN, specify a reachable --endpoint host:port")
		}
		port, err := strconv.ParseUint(n.Port.String(), 10, 16)
		if err != nil || port == 0 {
			return s, peer, tunnel, errors.New("provide the public --endpoint host:port")
		}
		endpoint = net.JoinHostPort(host, n.Port.String())
	}
	k, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return s, peer, tunnel, err
	}
	peer = Peer{Name: name, IP: ip.String(), Public: base64.StdEncoding.EncodeToString(k.PublicKey().Bytes())}
	tunnel = config.Tunnel{Address: ip, Media: media, Endpoint: endpoint, PrivateKey: base64.StdEncoding.EncodeToString(k.Bytes()), PublicKey: n.Public}
	return s, peer, tunnel, tunnel.Validate()
}

// Only send the public key. Resolve ambiguous responses by listing the created
// resource, never by blindly repeating a POST.
func (c *Client) CreatePeer(ctx context.Context, s Server, p Peer) (Peer, error) {
	path, err := s.usersPath()
	if err != nil {
		return Peer{}, err
	}
	rows, err := c.peers(ctx, s)
	if err != nil {
		return Peer{}, err
	}
	for _, r := range rows {
		if r.IP == p.IP || strings.EqualFold(r.Name, p.Name) {
			return Peer{}, errors.New("peer allocation changed during provisioning")
		}
	}
	p.ID = ""
	postErr := c.request(ctx, "POST", path+"/batch", []Peer{p}, nil)
	found, err := c.LookupPeer(ctx, s, p)
	if err != nil {
		return Peer{}, errors.Join(postErr, err)
	}
	return found, nil
}
func (c *Client) LookupPeer(ctx context.Context, s Server, p Peer) (Peer, error) {
	rows, err := c.peers(ctx, s)
	if err != nil {
		return Peer{}, err
	}
	for _, r := range rows {
		if r.Name == p.Name && r.IP == p.IP && r.Public == p.Public && (p.ID == "" || p.ID == r.ID) {
			return r, nil
		}
	}
	return Peer{}, errors.New("could not confirm exact WireGuard peer by public key, address and name")
}
func (c *Client) DeletePeer(ctx context.Context, s Server, p Peer) error {
	path, err := s.usersPath()
	if err != nil {
		return err
	}
	found, err := c.LookupPeer(ctx, s, p)
	if err != nil {
		return err
	}
	if err := c.request(ctx, "POST", path+"/batch_delete", []string{found.ID}, nil); err != nil {
		return err
	}
	rows, err := c.peers(ctx, s)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if r.ID == found.ID || r.IP == found.IP {
			return errors.New("peer still present or address reused, keeping firewall protections")
		}
	}
	return nil
}
