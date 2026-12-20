package unifi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"reflect"
	"slices"
	"strings"
)

// Use the published Network Integration API. Each service rule has exactly
// one peer, one destination and explicit TCP ports. Blocks are independent of
// the allow rule, so disabling a share cannot expose the next system allow.
type Policy struct {
	ID          string          `json:"id,omitempty"`
	Name        string          `json:"name"`
	Enabled     bool            `json:"enabled"`
	Logging     bool            `json:"loggingEnabled"`
	Description string          `json:"description,omitempty"`
	ReportFlow  *bool           `json:"reportFlowEnabled,omitempty"`
	Action      map[string]any  `json:"action"`
	Scope       map[string]any  `json:"ipProtocolScope"`
	Source      End             `json:"source"`
	Destination End             `json:"destination"`
	States      []string        `json:"connectionStateFilter,omitempty"`
	Schedule    json.RawMessage `json:"schedule,omitempty"`
	IPSec       string          `json:"ipsecFilter,omitempty"`
}
type End struct {
	Zone    string  `json:"zoneId"`
	Traffic *filter `json:"trafficFilter,omitempty"`
}
type filter struct {
	Type    string       `json:"type"`
	Address *addressList `json:"ipAddressFilter,omitempty"`
	Ports   *portList    `json:"portFilter,omitempty"`
	MAC     string       `json:"macAddressFilter,omitempty"`
}
type addressList struct {
	Type     string    `json:"type"`
	Opposite bool      `json:"matchOpposite"`
	Items    []address `json:"items"`
}
type address struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}
type portList struct {
	Type     string `json:"type"`
	Opposite bool   `json:"matchOpposite"`
	Items    []port `json:"items"`
}
type port struct {
	Type  string `json:"type"`
	Value uint16 `json:"value"`
}

func endpoint(zone string, ip netip.Addr, ports []uint16) End {
	e := End{Zone: zone}
	if !ip.IsValid() {
		return e
	}
	e.Traffic = &filter{Type: "IP_ADDRESS", Address: &addressList{Type: "IP_ADDRESSES", Items: []address{{"IP_ADDRESS", ip.String()}}}}
	if len(ports) > 0 {
		e.Traffic.Ports = &portList{Type: "PORTS"}
		for _, n := range ports {
			e.Traffic.Ports.Items = append(e.Traffic.Ports.Items, port{"PORT_NUMBER", n})
		}
	}
	return e
}

type Boundary struct {
	Site, VPN, Internal, Label string
	Peer                       netip.Addr
	Zones                      []string
}
type Rule struct {
	Policy Policy
	Host   netip.Addr `json:",omitzero"`
}
type ordering struct {
	IDs struct {
		Before []string `json:"beforeSystemDefined"`
		After  []string `json:"afterSystemDefined"`
	} `json:"orderedFirewallPolicyIds"`
}

func (b Boundary) path() string { return "/sites/" + b.Site + "/firewall/policies" }
func (b Boundary) Allow(host netip.Addr, ports []uint16, enabled bool) Rule {
	ports = slices.Clone(ports)
	slices.Sort(ports)
	return Rule{Host: host, Policy: Policy{
		Name: b.Label + " to " + host.String(), Enabled: enabled,
		Action: map[string]any{"type": "ALLOW", "allowReturnTraffic": true},
		Scope:  map[string]any{"ipVersion": "IPV4", "protocolFilter": map[string]any{"type": "NAMED_PROTOCOL", "matchOpposite": false, "protocol": map[string]any{"name": "tcp"}}},
		Source: endpoint(b.VPN, b.Peer, nil), Destination: endpoint(b.Internal, host, ports),
	}}
}

func (b Boundary) Blocks() []Rule {
	var rules []Rule
	for i, z := range b.Zones {
		scope := map[string]any{"ipVersion": "IPV4"}
		deny := map[string]any{"type": "BLOCK"}
		rules = append(rules,
			Rule{Policy: Policy{Name: fmt.Sprintf("%s outbound %d", b.Label, i+1), Enabled: true, Action: deny, Scope: scope, Source: endpoint(b.VPN, b.Peer, nil), Destination: End{Zone: z}}},
			Rule{Policy: Policy{Name: fmt.Sprintf("%s inbound %d", b.Label, i+1), Enabled: true, Action: deny, Scope: scope, Source: End{Zone: z}, Destination: endpoint(b.VPN, b.Peer, nil), States: []string{"NEW", "INVALID"}}},
		)
	}
	return rules
}

func (c *Client) Boundary(ctx context.Context, site Item, vpn, internal, label string, ip netip.Addr) (Boundary, error) {
	var b Boundary
	if !idPattern.MatchString(site.ID) || !ip.Is4() || !ip.IsPrivate() {
		return b, errors.New("invalid site or VPN peer address")
	}
	zones, err := pages[Item](ctx, c, "/sites/"+site.ID+"/firewall/zones")
	if err != nil {
		return b, err
	}
	v, err := choose(zones, vpn, "VPN zone")
	if err != nil {
		return b, err
	}
	lan, err := choose(zones, internal, "service zone")
	if err != nil {
		return b, err
	}
	for _, zone := range []Item{v, lan} {
		if strings.EqualFold(zone.Name, "Gateway") || strings.EqualFold(zone.Name, "External") {
			return b, errors.New("gateway and external zones cannot be used for sharing")
		}
	}
	if v.ID == lan.ID || len(zones) < 4 {
		return b, errors.New("expected distinct VPN and service zones and a complete zone inventory")
	}
	b = Boundary{Site: site.ID, VPN: v.ID, Internal: lan.ID, Label: label, Peer: ip}
	for _, z := range zones {
		if !idPattern.MatchString(z.ID) || slices.Contains(b.Zones, z.ID) {
			return b, errors.New("invalid firewall zone inventory")
		}
		b.Zones = append(b.Zones, z.ID)
	}
	slices.Sort(b.Zones)
	policies, err := pages[Item](ctx, c, b.path())
	if err != nil {
		return b, err
	}
	for _, p := range policies {
		if strings.HasPrefix(strings.ToLower(p.Name), strings.ToLower(label)+" ") {
			return b, errors.New("managed policy names already exist, refusing duplicate provisioning")
		}
	}
	return b, nil
}

func (p Policy) portNumbers() ([]uint16, error) {
	f := p.Destination.Traffic
	if f == nil || f.Ports == nil || f.Ports.Opposite || f.Ports.Type != "PORTS" || len(f.Ports.Items) == 0 {
		return nil, errors.New("expected explicit destination TCP ports")
	}
	var ports []uint16
	for _, v := range f.Ports.Items {
		if v.Type != "PORT_NUMBER" || v.Value == 0 || slices.Contains(ports, v.Value) {
			return nil, errors.New("one or more ports are invalid or repeated")
		}
		ports = append(ports, v.Value)
	}
	slices.Sort(ports)
	return ports, nil
}

func equivalent(p, q Policy) bool {
	// A missing flow reporting flag means enabled. Optional fields can
	// appear as JSON null, including on a block with no protocol filter.
	normalize := func(p *Policy) {
		if p.ReportFlow != nil && *p.ReportFlow {
			p.ReportFlow = nil
		}
		if p.Scope["protocolFilter"] == nil {
			delete(p.Scope, "protocolFilter")
		}
		if string(p.Schedule) == "null" {
			p.Schedule = nil
		}
		if len(p.States) > 0 {
			p.States = slices.Clone(p.States)
			slices.Sort(p.States)
		}
		if f := p.Destination.Traffic; f != nil && f.Ports != nil {
			slices.SortFunc(f.Ports.Items, func(a, b port) int { return int(a.Value) - int(b.Value) })
		}
		if filter, ok := p.Scope["protocolFilter"].(map[string]any); ok {
			if proto, ok := filter["protocol"].(map[string]any); ok && proto["name"] == "TCP" {
				proto["name"] = "tcp"
			}
		}
	}
	normalize(&p)
	normalize(&q)
	return reflect.DeepEqual(p, q)
}

func (c *Client) readPolicy(ctx context.Context, b Boundary, id string) (Policy, error) {
	var actual Policy
	if !idPattern.MatchString(id) {
		return actual, errors.New("missing policy ID")
	}
	err := c.request(ctx, "GET", b.path()+"/"+id, nil, &actual)
	if err == nil && actual.ID != id {
		err = errors.New("firewall readback returned a different policy")
	}
	return actual, err
}

func (c *Client) savePolicy(ctx context.Context, b Boundary, p *Policy) error {
	method, path := "POST", b.path()
	body := *p
	if p.ID != "" {
		if !idPattern.MatchString(p.ID) {
			return errors.New("invalid policy ID")
		}
		method = "PUT"
		path += "/" + p.ID
		body.ID = ""
	}
	var res struct{ ID string }
	if err := c.request(ctx, method, path, body, &res); err != nil {
		return err
	}
	if !idPattern.MatchString(res.ID) || (p.ID != "" && res.ID != p.ID) {
		return errors.New("missing or mismatched policy ID on write")
	}
	p.ID = res.ID
	actual, err := c.readPolicy(ctx, b, p.ID)
	if err != nil {
		return err
	}
	if !equivalent(actual, *p) {
		return fmt.Errorf("policy %q changed on readback, inspect UniFi", p.Name)
	}
	return nil
}

func excludes(e End, ip netip.Addr) bool {
	f := e.Traffic
	if f == nil || f.Type != "IP_ADDRESS" || f.Address == nil || f.Address.Type != "IP_ADDRESSES" || f.Address.Opposite || len(f.Address.Items) == 0 {
		return false
	}
	for _, item := range f.Address.Items {
		a, err := netip.ParseAddr(item.Value)
		if err != nil || item.Type != "IP_ADDRESS" || a == ip {
			return false
		}
	}
	return true
}

// Place only Foothold's own rules at the head of each zone pair. Preserve
// other IDs, their relative order and which side of system rules they occupy.
func (c *Client) order(ctx context.Context, b Boundary, rules []Rule, apply bool) error {
	pairs := map[string][]string{}
	for _, r := range rules {
		p := r.Policy
		if !idPattern.MatchString(p.ID) {
			return errors.New("policy not yet installed")
		}
		params := url.Values{"sourceFirewallZoneId": {p.Source.Zone}, "destinationFirewallZoneId": {p.Destination.Zone}}
		path := b.path() + "/ordering?" + params.Encode()
		pairs[path] = append(pairs[path], p.ID)
	}
	for path, ids := range pairs {
		var got ordering
		if err := c.request(ctx, "GET", path, nil, &got); err != nil {
			return err
		}
		if got.IDs.Before == nil || got.IDs.After == nil {
			return errors.New("incomplete policy ordering")
		}
		present := append(slices.Clone(got.IDs.Before), got.IDs.After...)
		for _, id := range ids {
			if !slices.Contains(present, id) {
				return errors.New("managed rule missing from policy ordering")
			}
		}
		want := ordering{}
		want.IDs.Before = slices.Clone(ids)
		want.IDs.After = []string{}
		for _, id := range got.IDs.Before {
			if !slices.Contains(ids, id) {
				want.IDs.Before = append(want.IDs.Before, id)
			}
		}
		for _, id := range got.IDs.After {
			if !slices.Contains(ids, id) {
				want.IDs.After = append(want.IDs.After, id)
			}
		}
		if reflect.DeepEqual(got, want) {
			continue
		}
		if !apply {
			// A later enrollment can put a different household ahead of this
			// one. Only skip preceding rules proven disjoint for this peer.
			index := 0
			for _, prior := range got.IDs.Before {
				if index == len(ids) {
					break
				}
				if prior == ids[index] {
					index++
					continue
				}
				other, err := c.readPolicy(ctx, b, prior)
				if err != nil {
					return err
				}
				if !other.Enabled {
					continue
				}
				if other.Source.Zone == b.VPN && other.Destination.Zone == b.VPN {
					if other.Action["type"] == "BLOCK" || (excludes(other.Source, b.Peer) && excludes(other.Destination, b.Peer)) {
						continue
					}
				} else if (other.Source.Zone == b.VPN && excludes(other.Source, b.Peer)) ||
					(other.Destination.Zone == b.VPN && excludes(other.Destination, b.Peer)) {
					continue
				}
				return errors.New("an overlapping policy precedes a Foothold rule")
			}
			if index != len(ids) {
				return errors.New("managed rules missing or out of order")
			}
			continue
		}
		// Recheck immediately before replacing the list. There is no conditional PUT.
		var current ordering
		if err := c.request(ctx, "GET", path, nil, &current); err != nil {
			return err
		}
		if !reflect.DeepEqual(got, current) {
			return errors.New("policy order changed concurrently")
		}
		if err := c.request(ctx, "PUT", path, want, nil); err != nil {
			return err
		}
		var confirmed ordering
		if err := c.request(ctx, "GET", path, nil, &confirmed); err != nil {
			return err
		}
		if !reflect.DeepEqual(want, confirmed) {
			return errors.New("failed to verify policy ordering")
		}
	}
	return nil
}

func (c *Client) Install(ctx context.Context, b Boundary, allows, blocks []Rule, record func() error) error {
	for index, batch := range [][]Rule{blocks, allows} {
		for i := range batch {
			err := c.savePolicy(ctx, b, &batch[i].Policy)
			if e := record(); e != nil {
				return errors.Join(err, e)
			}
			if err != nil {
				return err
			}
		}
		if index == 0 {
			if err := c.order(ctx, b, blocks, true); err != nil {
				return err
			}
		}
	}
	rules := append(slices.Clone(allows), blocks...)
	return c.order(ctx, b, rules, true)
}

// Verify accepts edits to port lists and enabled state only, and rejects
// stale zone coverage or a change in target, direction, schedule or priority.
func (c *Client) Verify(ctx context.Context, b Boundary, allows, blocks []Rule) ([]Rule, error) {
	if !idPattern.MatchString(b.Site) {
		return nil, errors.New("bad site ID")
	}
	zones, err := pages[Item](ctx, c, "/sites/"+b.Site+"/firewall/zones")
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, z := range zones {
		ids = append(ids, z.ID)
	}
	slices.Sort(ids)
	if !slices.Equal(ids, b.Zones) {
		return nil, errors.New("firewall zones have changed, review isolation")
	}
	want := b.Blocks()
	if len(want) != len(blocks) {
		return nil, errors.New("incomplete block rules")
	}
	for i, r := range blocks {
		actual, err := c.readPolicy(ctx, b, r.Policy.ID)
		if err != nil {
			return nil, err
		}
		want[i].Policy.ID = r.Policy.ID
		if !equivalent(actual, want[i].Policy) {
			return nil, errors.New("a peer block rule changed")
		}
	}
	active, err := c.Live(ctx, b, allows)
	if err != nil {
		return nil, err
	}
	if err := c.order(ctx, b, append(slices.Clone(active), want...), false); err != nil {
		return nil, err
	}
	return active, nil
}

// Live reads only the known per-host rules. It never enumerates other
// households or sends the controller inventory to the appliance.
func (c *Client) Live(ctx context.Context, b Boundary, allows []Rule) ([]Rule, error) {
	if !idPattern.MatchString(b.Site) {
		return nil, errors.New("bad site ID")
	}
	active := slices.Clone(allows)
	for i, r := range allows {
		actual, err := c.readPolicy(ctx, b, r.Policy.ID)
		if err != nil {
			return nil, err
		}
		ports, err := actual.portNumbers()
		if err != nil {
			return nil, err
		}
		expected := b.Allow(r.Host, ports, actual.Enabled)
		expected.Policy.ID = r.Policy.ID
		if !equivalent(actual, expected.Policy) {
			return nil, errors.New("unexpected change to service rule")
		}
		active[i] = expected
	}
	return active, nil
}
func (r Rule) Ports() ([]uint16, error) { return r.Policy.portNumbers() }

func (c *Client) SetPorts(ctx context.Context, b Boundary, current Rule, ports []uint16) error {
	actual, err := c.readPolicy(ctx, b, current.Policy.ID)
	if err != nil {
		return err
	}
	if !equivalent(actual, current.Policy) {
		return errors.New("firewall policy changed concurrently")
	}
	enabled := len(ports) > 0
	if !enabled {
		ports, err = current.Ports()
		if err != nil {
			return err
		}
	}
	desired := b.Allow(current.Host, ports, enabled)
	desired.Policy.ID = current.Policy.ID
	if equivalent(desired.Policy, current.Policy) {
		return nil
	}
	return c.savePolicy(ctx, b, &desired.Policy)
}

// DeleteInstalled is for rollback of a new provisioning run. It will only
// delete exact rules created by this run. Never remove a block if an allow remains.
func (c *Client) DeleteInstalled(ctx context.Context, b Boundary, allows, blocks []Rule) error {
	for _, batch := range [][]Rule{allows, blocks} {
		var removed []string
		for _, r := range batch {
			if r.Policy.ID == "" {
				continue
			}
			p, err := c.readPolicy(ctx, b, r.Policy.ID)
			if err != nil {
				return err
			}
			if !equivalent(p, r.Policy) {
				return errors.New("refusing to delete a modified rule")
			}
			if err := c.request(ctx, "DELETE", b.path()+"/"+p.ID, nil, nil); err != nil {
				return err
			}
			removed = append(removed, p.ID)
		}
		if len(removed) > 0 {
			list, err := pages[Item](ctx, c, b.path())
			if err != nil {
				return err
			}
			for _, policy := range list {
				if slices.Contains(removed, policy.ID) {
					return errors.New("could not verify firewall rule removal")
				}
			}
		}
	}
	return nil
}
