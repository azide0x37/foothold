package setupnet

import (
	"net"
	"testing"

	dhcp "github.com/insomniacslk/dhcp/dhcpv4"
	"golang.org/x/net/dns/dnsmessage"
)

func TestLeaseAndRetry(t *testing.T) {
	leases := leases{}
	mac := net.HardwareAddr{0x02, 0, 0, 0, 0, 0x03}
	discover, err := dhcp.NewDiscovery(mac)
	if err != nil {
		t.Fatal(err)
	}
	offer := leases.reply(discover)
	if offer == nil || offer.MessageType() != dhcp.MessageTypeOffer || !offer.ServerIdentifier().Equal(gateway) || !offer.DNS()[0].Equal(gateway) || !offer.Router()[0].Equal(gateway) {
		t.Fatal("invalid AP offer")
	}
	req, err := dhcp.NewRequestFromOffer(offer)
	if err != nil {
		t.Fatal(err)
	}
	ack := leases.reply(req)
	if ack == nil || ack.MessageType() != dhcp.MessageTypeAck || !ack.YourIPAddr.Equal(offer.YourIPAddr) {
		t.Fatal("lease changed")
	}
	req.UpdateOption(dhcp.OptRequestedIPAddress(net.ParseIP("192.168.1.3")))
	if leases.reply(req).MessageType() != dhcp.MessageTypeNak {
		t.Fatal("accepted old lease")
	}
	req.UpdateOption(dhcp.OptServerIdentifier(net.ParseIP("10.77.0.3")))
	if leases.reply(req) != nil {
		t.Fatal("answered for another server")
	}
	discover.GatewayIPAddr = net.ParseIP("10.0.0.1")
	if leases.reply(discover) != nil {
		t.Fatal("served relayed DHCP")
	}
}

func TestCaptiveDNS(t *testing.T) {
	for _, kind := range []dnsmessage.Type{dnsmessage.TypeA, dnsmessage.TypeAAAA} {
		q := dnsmessage.Message{Header: dnsmessage.Header{ID: 42, RecursionDesired: true}, Questions: []dnsmessage.Question{{Name: dnsmessage.MustNewName("captive.apple.com."), Type: kind, Class: dnsmessage.ClassINET}}}
		buf, _ := q.Pack()
		var resp dnsmessage.Message
		if resp.Unpack(dnsAnswer(buf)) != nil || !resp.Response || resp.ID != 42 {
			t.Fatal("invalid DNS response")
		}
		if kind == dnsmessage.TypeA {
			if len(resp.Answers) != 1 || resp.Answers[0].Header.TTL != 0 || resp.Answers[0].Body.(*dnsmessage.AResource).A != [4]byte(gateway) {
				t.Fatal("expected non-cached captive IP")
			}
		} else if len(resp.Answers) != 0 {
			t.Fatal("answered AAAA with an IPv4 address")
		}
	}
	if dnsAnswer([]byte("malformed")) != nil {
		t.Fatal("answered malformed DNS")
	}
}
