package provision

import (
	"bytes"
	"debug/elf"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/azide0x37/foothold/internal/config"
	"github.com/azide0x37/foothold/internal/kit"
	"github.com/azide0x37/foothold/internal/unifi"
)

const fakeKey = "secret-on-alice-only"
const base = "/proxy/network/integration/v1/sites"
const fw = base + "/home/firewall/"
const wgusers = "/proxy/network/v2/api/site/default/wireguard/wg/users"

type order struct {
	Before []string `json:"beforeSystemDefined"`
	After  []string `json:"afterSystemDefined"`
}
type ordering struct {
	IDs order `json:"orderedFirewallPolicyIds"`
}
type console struct {
	sync.Mutex
	t        *testing.T
	writes   int
	policies map[string]unifi.Policy
	orders   map[string]order
	peers    []unifi.Peer
	fail     string
}

func (c *console) state() (writes, policies, peers int) {
	c.Lock()
	defer c.Unlock()
	return c.writes, len(c.policies), len(c.peers)
}
func (c *console) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.Lock()
	defer c.Unlock()
	if r.Header.Get("X-API-Key") != fakeKey {
		c.t.Error("bad auth")
		w.WriteHeader(401)
		return
	}
	if r.Method != "GET" {
		c.writes++
	}
	send := func(v any) {
		if err := json.NewEncoder(w).Encode(v); err != nil {
			c.t.Error(err)
		}
	}
	page := func(data any, n int) { send(map[string]any{"data": data, "totalCount": n, "offset": 0}) }
	read := func(v any) {
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(v); err != nil {
			c.t.Error(err)
		}
	}
	path := r.URL.Path
	switch {
	case path == base:
		io.WriteString(w, `{"data":[{"id":"home","name":"Alice","internalReference":"default"}],"totalCount":1,"offset":0}`)
	case path == fw+"zones":
		io.WriteString(w, `{"data":[{"id":"vpn","name":"VPN"},{"id":"ext","name":"External"},{"id":"gw","name":"Gateway"},{"id":"lan","name":"Internal"}],"totalCount":4,"offset":0}`)
	case path == "/proxy/network/api/s/default/rest/networkconf":
		fmt.Fprintf(w, `{"data":[{"_id":"wg","name":"Home","enabled":true,"vpn_type":"wireguard-server","ip_subnet":"10.77.9.1/24","wireguard_public_key":"%s","local_port":51820,"wireguard_local_wan_ip":"198.51.100.3"}]}`, base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{2}, 32)))
	case path == wgusers && r.Method == "GET":
		if r.URL.Query().Get("networkId") != "wg" {
			c.t.Error("wrong server")
		}
		send(c.peers)
	case path == wgusers+"/batch" && r.Method == "POST":
		var rows []unifi.Peer
		read(&rows)
		if len(rows) != 1 || rows[0].Public == "" || rows[0].ID != "" {
			c.t.Error("expected one public peer")
			w.WriteHeader(400)
			return
		}
		o := c.orders["vpn/lan"]
		if len(o.Before) < 4 || c.policies[o.Before[0]].Action["type"] != "ALLOW" || c.policies[o.Before[len(o.Before)-3]].Action["type"] != "BLOCK" || !slices.Equal(o.Before[len(o.Before)-2:], []string{"first", "second"}) || !slices.Equal(o.After, []string{"last"}) || len(c.orders) != 7 {
			c.t.Error("missing isolation or wrong ordering before creating peer")
		}
		rows[0].ID = "bob-peer"
		c.peers = append(c.peers, rows[0])
		// A lost POST response is resolved by checking identity once.
		w.WriteHeader(504)
	case path == wgusers+"/batch_delete" && r.Method == "POST":
		var ids []string
		read(&ids)
		if !slices.Equal(ids, []string{"bob-peer"}) {
			c.t.Error("deleted another peer")
		}
		c.peers = c.peers[:1]
		w.WriteHeader(204)
	case path == fw+"policies/ordering":
		k := r.URL.Query().Get("sourceFirewallZoneId") + "/" + r.URL.Query().Get("destinationFirewallZoneId")
		if r.Method == "PUT" {
			if c.fail == "order" {
				w.WriteHeader(409)
				return
			}
			var updated ordering
			read(&updated)
			c.orders[k] = updated.IDs
		}
		send(ordering{c.orders[k]})
	case path == fw+"policies" && r.Method == "GET":
		policies := []unifi.Policy{}
		for _, p := range c.policies {
			policies = append(policies, p)
		}
		page(policies, len(policies))
	case path == fw+"policies" && r.Method == "POST":
		var p unifi.Policy
		read(&p)
		if p.ID != "" {
			c.t.Error("posting existing policy")
		}
		p.ID = fmt.Sprintf("p%d", len(c.policies)+1)
		c.policies[p.ID] = p
		k := p.Source.Zone + "/" + p.Destination.Zone
		o, ok := c.orders[k]
		if !ok {
			o = order{[]string{"first", "second"}, []string{"last"}}
		}
		o.After = append(o.After, p.ID)
		c.orders[k] = o
		w.WriteHeader(201)
		send(p)
	case strings.HasPrefix(path, fw+"policies/"):
		id := strings.TrimPrefix(path, fw+"policies/")
		p, ok := c.policies[id]
		if !ok {
			w.WriteHeader(404)
			return
		}
		switch r.Method {
		case "GET":
			if c.fail == "postcheck" && len(c.peers) > 1 {
				w.WriteHeader(502)
				return
			}
			send(p)
		case "DELETE":
			delete(c.policies, id)
			w.WriteHeader(204)
		case "PUT":
			var updated unifi.Policy
			read(&updated)
			if updated.ID != "" || p.Action["type"] != "ALLOW" {
				c.t.Error("updated unrelated policy")
			}
			updated.ID = id
			c.policies[id] = updated
			send(updated)
		default:
			c.t.Error("unexpected method")
			w.WriteHeader(400)
		}
	default:
		c.t.Error("unexpected API call", r.Method, path)
		w.WriteHeader(404)
	}
}

func fixture(t *testing.T, fail string) (*console, *unifi.Client, Options) {
	t.Helper()
	backend := &console{t: t, fail: fail, policies: map[string]unifi.Policy{}, orders: map[string]order{}, peers: []unifi.Peer{{ID: "alice", Name: "Other peer", IP: "10.77.9.2", Public: "other"}}}
	server := httptest.NewTLSServer(backend)
	t.Cleanup(server.Close)
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	client, err := unifi.Connect(server.URL, fakeKey, ca)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	dir := t.TempDir()
	o := Options{Console: server.URL, Name: "bob", Media: "192.168.20.10", Country: "US", Out: filepath.Join(dir, "bob"), Binary: filepath.Join(dir, "binary"), Boot: t.TempDir(), Reserve: "1883,2283"}
	var image bytes.Buffer
	err = binary.Write(&image, binary.LittleEndian, elf.Header32{Ident: [16]byte{0x7f, 'E', 'L', 'F', 1, 1, 1}, Type: uint16(elf.ET_EXEC), Machine: uint16(elf.EM_ARM), Version: 1, Ehsize: 52})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(o.Binary, image.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"user-data", "meta-data", "config.txt", "cmdline.txt", "network-config"} {
		if err = os.WriteFile(filepath.Join(o.Boot, f), []byte("#cloud-config\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return backend, client, o
}

func TestManagedLifecycle(t *testing.T) {
	backend, client, o := fixture(t, "")
	ctx := t.Context()
	p, err := New(ctx, client, o)
	if err != nil {
		t.Fatal(err)
	}
	if n, _, _ := backend.state(); n != 0 || p.Owner.Boundary.Peer.String() != "10.77.9.3" {
		t.Fatal("incorrect dry run")
	}
	if _, err = os.Lstat(o.Out); !os.IsNotExist(err) {
		t.Fatal("dry run created files")
	}
	if err = p.Apply(ctx, client); err != nil {
		t.Fatal(err)
	}
	if _, nr, np := backend.state(); nr != 9 || np != 2 {
		t.Fatal("incorrect policy or peer counts", nr, np)
	}
	owner, err := Load(filepath.Join(o.Out, "owner.json"), o.Console)
	if err != nil {
		t.Fatal(err)
	}
	if owner.LocalName != p.setup.LocalName() || owner.Boundary.Label != "Foothold bob" {
		t.Fatal("household label and local device name must remain independent")
	}
	if owner.Peer.ID != "bob-peer" || owner.Peer.Public != p.Owner.Peer.Public {
		t.Fatal("no peer readback")
	}
	for _, name := range []string{"setup.json", "tunnel.json", "user-data", "footholdd"} {
		dst, e := os.ReadFile(filepath.Join(o.Boot, name))
		src, e2 := os.ReadFile(filepath.Join(o.Out, "bootfs", name))
		if e != nil || e2 != nil || !bytes.Equal(dst, src) || bytes.Contains(dst, []byte(fakeKey)) || bytes.Contains(dst, []byte(o.Console)) {
			t.Fatal("incorrect card payload", name)
		}
	}
	if _, err = os.Stat(filepath.Join(o.Boot, "owner.json")); !os.IsNotExist(err) {
		t.Fatal("leaked owner state")
	}
	if err = kit.Install(o.Out, o.Boot); err == nil {
		t.Fatal("wrote a card twice")
	}
	o.Boot = ""
	o.Out += "-duplicate"
	if _, err = New(ctx, client, o); err == nil {
		t.Fatal("re-created existing peer")
	}
	verify := func(want ...uint16) {
		t.Helper()
		rules, e := owner.verified(ctx, client)
		if e != nil {
			t.Fatal(e)
		}
		ports, e := rules[0].Ports()
		if e != nil || !slices.Equal(ports, want) {
			t.Fatal("unexpected access", ports, e)
		}
	}
	verify(8096)
	n, _, _ := backend.state()
	for _, op := range []struct {
		input            string
		grant, apply, ok bool
		writes           int
	}{
		{"1883,2283", true, false, true, 0}, {"3389", true, true, false, 0}, {"8096", false, true, false, 0},
		{"1883,2283", true, true, true, 1}, {"1883,2283", true, true, true, 1},
	} {
		_, err = owner.Change(ctx, client, "", op.input, op.grant, op.apply)
		if now, _, _ := backend.state(); (err == nil) != op.ok || now != n+op.writes {
			t.Fatalf("wrong update %+v, %d writes, err %v", op, now-n, err)
		}
	}
	verify(1883, 2283, 8096)
	if _, err = owner.Change(ctx, client, "", "1883", false, true); err != nil {
		t.Fatal(err)
	}
	verify(2283, 8096)
	backend.Lock()
	id := owner.Blocks[0].Policy.ID
	r := backend.policies[id]
	r.Enabled = false
	backend.policies[id] = r
	backend.Unlock()
	if _, err = owner.Change(ctx, client, "", "1883", true, true); err == nil {
		t.Fatal("granted with missing block")
	}
}

func TestRollbackBeforeAndAfterPeer(t *testing.T) {
	for _, fail := range []string{"order", "postcheck"} {
		t.Run(fail, func(t *testing.T) {
			backend, client, o := fixture(t, fail)
			p, err := New(t.Context(), client, o)
			if err != nil {
				t.Fatal(err)
			}
			if err = p.Apply(t.Context(), client); err == nil {
				t.Fatal("accepted interrupted provisioning")
			}
			if writes, policies, peers := backend.state(); writes == 0 || policies != 0 || peers != 1 {
				t.Fatal("wrong rollback", writes, policies, peers, err)
			}
			if kit.CheckReady(o.Out) == nil || kit.CheckBoot(o.Boot) != nil {
				t.Fatal("card installed before verified gateway")
			}
		})
	}
}

func TestLivePortEdit(t *testing.T) {
	backend, client, o := fixture(t, "")
	o.Catalog = o.Media + ":9477"
	o.Reserve = "192.168.20.11:2283"
	p, err := New(t.Context(), client, o)
	if err != nil {
		t.Fatal(err)
	}
	if err = p.Apply(t.Context(), client); err != nil {
		t.Fatal(err)
	}
	owner, err := Load(filepath.Join(o.Out, "owner.json"), o.Console)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(o.Boot, "tunnel.json"))
	if err != nil {
		t.Fatal(err)
	}
	var tunnel config.Tunnel
	if json.Unmarshal(data, &tunnel) != nil || !bytes.Equal(tunnel.Shares.VerificationKey, owner.Shares.VerificationKey) || bytes.Contains(data, []byte(base64.StdEncoding.EncodeToString(owner.SigningKey))) {
		t.Fatal("wrong key distribution")
	}
	// Simulate an edit from the console, with no visit to Bob.
	backend.Lock()
	rule := owner.Boundary.Allow(owner.Media, []uint16{8096, 9477, 1883}, true)
	rule.Policy.ID = owner.Allows[0].Policy.ID
	backend.policies[rule.Policy.ID] = rule.Policy
	backend.Unlock()
	if _, err = owner.Change(t.Context(), client, "192.168.20.11", "2283", true, true); err != nil {
		t.Fatal(err)
	}
	if _, err = owner.Change(t.Context(), client, "192.168.20.12", "3389", true, true); err == nil {
		t.Fatal("accepted unpinned host")
	}
	rules, err := client.Live(t.Context(), owner.Boundary, owner.Allows)
	if err != nil {
		t.Fatal(err)
	}
	got, err := owner.services(rules)
	want := []netip.AddrPort{netip.MustParseAddrPort(o.Media + ":1883"), netip.MustParseAddrPort("192.168.20.11:2283")}
	if err != nil || !slices.Equal(got, want) {
		t.Fatal("wrong active list", got, err)
	}
	if _, err = owner.Change(t.Context(), client, "192.168.20.11", "2283", false, true); err != nil {
		t.Fatal(err)
	}
	rules, err = owner.verified(t.Context(), client)
	if err != nil || rules[1].Policy.Enabled {
		t.Fatal("standby host stayed enabled", err)
	}
}

func TestImportedProfile(t *testing.T) {
	backend, client, o := fixture(t, "")
	key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{3}, 32))
	profile := fmt.Sprintf("[Interface]\nAddress=10.77.9.8/32\nPrivateKey=%s\n[Peer]\nPublicKey=%s\nEndpoint=vpn.example.org:51820\nAllowedIPs=%s/32\n", key, key, o.Media)
	o.Profile = filepath.Join(t.TempDir(), "peer.conf")
	if err := os.WriteFile(o.Profile, []byte(profile), 0600); err != nil {
		t.Fatal(err)
	}
	o.Catalog = "192.168.20.9:9477"
	if _, err := New(t.Context(), client, o); err == nil {
		t.Fatal("accepted catalog outside profile")
	}
	o.Catalog = ""
	o.Internal = "Gateway"
	if _, err := New(t.Context(), client, o); err == nil {
		t.Fatal("allowed gateway zone")
	}
	o.Internal = "Internal"
	p, err := New(t.Context(), client, o)
	if err != nil {
		t.Fatal(err)
	}
	if err = p.Apply(t.Context(), client); err != nil {
		t.Fatal(err)
	}
	if _, rules, peers := backend.state(); rules != 9 || peers != 1 {
		t.Fatal("unexpected peer mutation")
	}
	if _, err = p.Owner.Change(t.Context(), client, "", "1883", true, true); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(o.Out, "owner.json")); err != nil {
		t.Fatal(err)
	}
	if kit.CheckReady(o.Out) == nil {
		t.Fatal("treated missing state as an offline kit")
	}
}

func TestPlanRefusesCheckoutBeforeGateway(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	o := Options{Name: "bob", Country: "US", Media: "192.168.20.10", Out: filepath.Join(root, "bob")}
	if _, err := New(t.Context(), nil, o); err == nil || !strings.Contains(err.Error(), "Git checkout") {
		t.Fatalf("unsafe destination reached planning: %v", err)
	}
}
