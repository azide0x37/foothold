package config

import (
	"net/netip"
	"strings"
	"testing"
)

func TestDirectoryLabelsCannotAuthorizeAccess(t *testing.T) {
	var labels Listings
	for _, bad := range []string{
		"80=http:Home", "8096=tcp:Library", "0=http:Name", "99999=http:Name",
		"2283=javascript:go", "2283=http://example.org:Photo", "2283=file:Photos", "2283=http: ",
		"2283=tcp:Test\nlabel", "2283=http:" + strings.Repeat("a", 49),
	} {
		if labels.Add(bad) == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if err := labels.Add("3000=https:Family recipes"); err != nil {
		t.Fatal(err)
	}
	if labels.Add("3000=http:Twice") == nil || labels.Validate(3000) == nil {
		t.Fatal("duplicate or control port allowed")
	}
	h := netip.MustParseAddr("192.168.55.2")
	s := Shares{Hosts: []netip.Addr{h}, Listings: labels}
	peer := netip.MustParseAddr("10.0.0.2")
	port := netip.AddrPortFrom(h, 3000)
	if s.Validate(peer) == nil || s.Check([]netip.AddrPort{port}) == nil {
		t.Fatal("a label created an extra share")
	}
	s.Fixed = []netip.AddrPort{port}
	if err := s.Validate(peer); err != nil {
		t.Fatal(err)
	}
}
