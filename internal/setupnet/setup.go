// Package setupnet provides DHCP and captive DNS only while wlan0 is a setup AP.
package setupnet

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"

	"github.com/azide0x37/foothold/internal/config"
	"github.com/azide0x37/foothold/internal/portal"
	dhcp "github.com/insomniacslk/dhcp/dhcpv4"
	"github.com/insomniacslk/dhcp/dhcpv4/server4"
	"golang.org/x/net/dns/dnsmessage"
)

var gateway = net.ParseIP(config.SetupIP).To4()

type leases map[string]net.IP

// Allocate a bounded pool for the lifetime of the AP. Never serve relayed DHCP.
func (l leases) reply(r *dhcp.DHCPv4) *dhcp.DHCPv4 {
	kind := r.MessageType()
	if r.OpCode != dhcp.OpcodeBootRequest || len(r.ClientHWAddr) != 6 || !r.GatewayIPAddr.Equal(net.IPv4zero) ||
		(kind != dhcp.MessageTypeDiscover && kind != dhcp.MessageTypeRequest) {
		return nil
	}
	if server := r.ServerIdentifier(); server != nil && !gateway.Equal(server) {
		return nil
	}
	key := r.ClientHWAddr.String()
	ip := l[key]
	if ip == nil {
		if len(l) >= 64 {
			return nil
		}
		ip = net.IPv4(gateway[0], gateway[1], gateway[2], byte(20+len(l)))
		l[key] = ip
	}
	reply := dhcp.MessageTypeOffer
	if kind == dhcp.MessageTypeRequest {
		reply = dhcp.MessageTypeAck
		want := r.RequestedIPAddress()
		if want == nil {
			want = r.ClientIPAddr
		}
		if !want.Equal(ip) {
			resp, _ := dhcp.NewReplyFromRequest(r, dhcp.WithMessageType(dhcp.MessageTypeNak), dhcp.WithOption(dhcp.OptServerIdentifier(gateway)))
			return resp
		}
	}
	resp, _ := dhcp.NewReplyFromRequest(r, dhcp.WithMessageType(reply), dhcp.WithServerIP(gateway), dhcp.WithYourIP(ip),
		dhcp.WithOption(dhcp.OptServerIdentifier(gateway)), dhcp.WithOption(dhcp.OptSubnetMask(net.CIDRMask(24, 32))),
		dhcp.WithOption(dhcp.OptRouter(gateway)), dhcp.WithOption(dhcp.OptDNS(gateway)), dhcp.WithOption(dhcp.OptIPAddressLeaseTime(5*time.Minute)))
	return resp
}

func serveDHCP(c *net.UDPConn) error {
	var b [2048]byte
	l := leases{}
	for {
		n, src, err := c.ReadFromUDP(b[:])
		if err != nil {
			return err
		}
		if src.Port != 68 {
			continue
		}
		req, err := dhcp.FromBytes(b[:n])
		if err != nil {
			continue
		}
		if resp := l.reply(req); resp != nil {
			_, _ = c.WriteToUDP(resp.ToBytes(), &net.UDPAddr{IP: net.IPv4bcast, Port: 68})
		}
	}
}

func dnsAnswer(query []byte) []byte {
	var msg dnsmessage.Message
	if msg.Unpack(query) != nil || msg.Response || msg.OpCode != 0 || len(msg.Questions) != 1 {
		return nil
	}
	q := msg.Questions[0]
	resp := dnsmessage.Message{Header: dnsmessage.Header{ID: msg.ID, Response: true, Authoritative: true, RecursionDesired: msg.RecursionDesired}, Questions: msg.Questions}
	if q.Class == dnsmessage.ClassINET && q.Type == dnsmessage.TypeA {
		resp.Answers = []dnsmessage.Resource{{
			Header: dnsmessage.ResourceHeader{Name: q.Name, Type: q.Type, Class: q.Class, TTL: 0},
			Body:   &dnsmessage.AResource{A: [4]byte(gateway)},
		}}
	}
	data, _ := resp.Pack()
	return data
}

func serveDNS(c *net.UDPConn) error {
	var b [1536]byte
	for {
		n, src, err := c.ReadFromUDP(b[:])
		if err != nil {
			return err
		}
		if !src.IP.Mask(net.CIDRMask(24, 32)).Equal(gateway.Mask(net.CIDRMask(24, 32))) {
			continue
		}
		if resp := dnsAnswer(b[:n]); resp != nil {
			_, _ = c.WriteToUDP(resp, src)
		}
	}
}

func Collect(ctx context.Context, iface string, setup config.Setup, retry bool, networks []string) (portal.WiFi, error) {
	empty := portal.WiFi{}
	ap, err := net.InterfaceByName(iface)
	if err != nil {
		return empty, err
	}
	addrs, err := ap.Addrs()
	if err != nil {
		return empty, err
	}
	if len(addrs) != 1 || addrs[0].String() != config.SetupIP+"/24" {
		return empty, errors.New("setup requires a dedicated AP address with IPv6 disabled")
	}
	dh, err := server4.NewIPv4UDPConn(iface, &net.UDPAddr{Port: 67})
	if err != nil {
		return empty, err
	}
	defer dh.Close()
	dns, err := net.ListenUDP("udp4", &net.UDPAddr{IP: gateway, Port: 53})
	if err != nil {
		return empty, err
	}
	defer dns.Close()
	tcp, err := net.Listen("tcp4", config.SetupIP+":80")
	if err != nil {
		return empty, err
	}
	defer tcp.Close()
	joined := make(chan portal.WiFi, 1)
	handler := portal.New(portal.Options{Host: config.SetupIP, ID: setup.ID, Services: setup.Services, WebApp: setup.WebApp, Retry: retry, Networks: networks, Joined: joined})
	srv := http.Server{Handler: handler, ReadTimeout: 12 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 40 * time.Second, MaxHeaderBytes: 8192}
	defer srv.Close()
	failed := make(chan error, 3)
	go func() { failed <- serveDHCP(dh) }()
	go func() { failed <- serveDNS(dns) }()
	go func() { failed <- srv.Serve(tcp) }()
	select {
	case <-ctx.Done():
		return empty, ctx.Err()
	case err := <-failed:
		return empty, err
	case wifi := <-joined:
		// CSS and the response body must reach the phone before dropping Wi-Fi.
		select {
		case <-ctx.Done():
			return empty, ctx.Err()
		case <-time.After(5 * time.Second):
		}
		return wifi, nil
	}
}
