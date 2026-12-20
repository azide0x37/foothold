// Package config converts a UniFi peer export to the minimal settings Foothold uses.
package config

import (
	"bufio"
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
)

const (
	SetupIP       = "10.77.0.1"
	MediaPort     = 8096
	DiscoveryPort = 7359
)

type Setup struct {
	ID, Password, Country string
	Services, WebApp      string `json:",omitempty"`
}

func (s Setup) SSID() string      { return "Foothold-" + s.ID }
func (s Setup) Host() string      { return strings.ToLower(s.SSID()) }
func (s Setup) LocalName() string { return s.Host() + ".local" }
func (s Setup) HomeURL() string   { return "http://" + s.LocalName() + "/" }

func NewSetup(country string) (Setup, error) {
	password, err := setupPassword()
	if err != nil {
		return Setup{}, err
	}
	s := Setup{
		ID:       friendlyID(),
		Password: password,
		Country:  strings.ToUpper(country),
	}
	return s, s.Validate()
}

// The public device name is never part of the password. Three pairs of
// four-letter words give six independent draws and unambiguous boundaries.
//
//go:embed words.txt
var setupWords string

func setupPassword() (string, error) {
	words := strings.Fields(setupWords)
	limit := big.NewInt(int64(len(words)))
	var parts [3]string
	for i := range parts {
		for range 2 {
			index, err := rand.Int(rand.Reader, limit)
			if err != nil {
				return "", err
			}
			parts[i] += words[index.Int64()]
		}
	}
	return strings.Join(parts[:], "."), nil
}

// Public domain ISO 3166 alpha-2 list from tzdata iso3166.tab. raspi-config checks the same list.
const countries = " " +
	"AD AE AF AG AI AL AM AO AQ AR AS AT AU AW AX AZ BA BB BD BE BF BG BH BI " +
	"BJ BL BM BN BO BQ BR BS BT BV BW BY BZ CA CC CD CF CG CH CI CK CL CM CN " +
	"CO CR CU CV CW CX CY CZ DE DJ DK DM DO DZ EC EE EG EH ER ES ET FI FJ FK " +
	"FM FO FR GA GB GD GE GF GG GH GI GL GM GN GP GQ GR GS GT GU GW GY HK HM " +
	"HN HR HT HU ID IE IL IM IN IO IQ IR IS IT JE JM JO JP KE KG KH KI KM KN " +
	"KP KR KW KY KZ LA LB LC LI LK LR LS LT LU LV LY MA MC MD ME MF MG MH MK " +
	"ML MM MN MO MP MQ MR MS MT MU MV MW MX MY MZ NA NC NE NF NG NI NL NO NP " +
	"NR NU NZ OM PA PE PF PG PH PK PL PM PN PR PS PT PW PY QA RE RO RS RU RW " +
	"SA SB SC SD SE SG SH SI SJ SK SL SM SN SO SR SS ST SV SX SY SZ TC TD TF " +
	"TG TH TJ TK TL TM TN TO TR TT TV TW TZ UA UG UM US UY UZ VA VC VE VG VI " +
	"VN VU WF WS YE YT ZA ZM ZW "

// Earlier kits used six uppercase hex digits. Keep their SSID and hostname
// unchanged even after a Wi-Fi reset or a daemon upgrade.
var setupID = regexp.MustCompile("^(?:[0-9A-F]{6}|[a-z]{2,4}-[a-z]{2,4})$")

// Continue to accept old setup cards. Keep the alphabet safe for literal Wi-Fi QR fields.
var passwordFormat = regexp.MustCompile(`^(?:[A-Z2-7]{16}|[a-z]{8}(?:\.[a-z]{8}){2})$`)

func (s Setup) Validate() error {
	if len(s.Country) != 2 || !strings.Contains(countries, " "+s.Country+" ") {
		return errors.New("specify the two-letter Wi-Fi country of the viewing home")
	}
	if !setupID.MatchString(s.ID) || !passwordFormat.MatchString(s.Password) {
		return errors.New("invalid setup credentials")
	}
	return nil
}

// WebApp selects an exclusive HTTP origin in place of Jellyfin. Host is the
// HTTP virtual host only. The network target always uses the pinned IPv4.
type WebApp struct {
	Port       uint16
	Host, Name string
}

func (app WebApp) Validate() error {
	if !validHost(app.Host) || strings.ContainsAny(app.Host, ":/") {
		return errors.New("expected the web app's HTTP hostname without scheme or port")
	}
	return (Listing{Scheme: "http", Name: app.Name}).validate(app.Port)
}

func (t Tunnel) Port() uint16 {
	if t.Web != nil {
		return t.Web.Port
	}
	return MediaPort
}

// Tunnel never contains a default route, scripts, DNS settings or console credentials.
type Tunnel struct {
	Address, Media                      netip.Addr
	Endpoint                            string
	PrivateKey, PublicKey, PresharedKey string
	Shares                              Shares  `json:",omitzero"`
	Web                                 *WebApp `json:",omitempty"`
}

func (t Tunnel) Validate() error {
	if !t.Address.Is4() || !t.Address.IsGlobalUnicast() || !t.Media.Is4() || !t.Media.IsPrivate() || t.Address == t.Media {
		return errors.New("need a unicast IPv4 tunnel address and a different private service IPv4 address")
	}
	if t.Web != nil {
		if err := t.Web.Validate(); err != nil {
			return err
		}
		if len(t.Shares.Fixed)+len(t.Shares.Hosts)+len(t.Shares.Listings) > 0 || t.Shares.Dynamic() {
			return errors.New("web-only kits cannot have additional destinations")
		}
	}
	if err := t.Shares.Validate(t.Address); err != nil {
		return err
	}
	host, port, err := net.SplitHostPort(t.Endpoint)
	n, e := strconv.ParseUint(port, 10, 16)
	if err != nil || e != nil || n == 0 || !validHost(host) {
		return errors.New("invalid WireGuard endpoint, expected IPv4 or DNS name and UDP port")
	}
	keys := []string{t.PrivateKey, t.PublicKey}
	if t.PresharedKey != "" {
		keys = append(keys, t.PresharedKey)
	}
	for _, key := range keys {
		data, err := base64.StdEncoding.DecodeString(key)
		if err != nil || len(data) != 32 || base64.StdEncoding.EncodeToString(data) != key || [32]byte(data) == [32]byte{} {
			return errors.New("missing or invalid WireGuard key")
		}
	}
	return nil
}

func validHost(host string) bool {
	if a, err := netip.ParseAddr(host); err == nil {
		return a.Is4() && a.IsGlobalUnicast()
	}
	if len(host) > 253 || !strings.Contains(host, ".") {
		return false
	}
	label := regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)
	for _, v := range strings.Split(host, ".") {
		if !label.MatchString(v) {
			return false
		}
	}
	return true
}

func Parse(r io.Reader, media string) (Tunnel, error) {
	zero := Tunnel{}
	target, err := netip.ParseAddr(media)
	if err != nil {
		return zero, errors.New("expected the private IPv4 address of the service")
	}
	buf, err := io.ReadAll(io.LimitReader(r, 65537))
	if err != nil || len(buf) > 65536 {
		return zero, errors.New("cannot read WireGuard profile or profile exceeds 64 KiB")
	}
	var section string
	fields := map[string]string{}
	seen := map[string]bool{}
	scanner := bufio.NewScanner(strings.NewReader(strings.TrimPrefix(string(buf), "\ufeff")))
	for line := 1; scanner.Scan(); line++ {
		text, _, _ := strings.Cut(scanner.Text(), "#")
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		if text == "[Interface]" || text == "[Peer]" {
			if seen[text] {
				return zero, errors.New("export exactly one interface and one peer")
			}
			seen[text] = true
			section = text
			continue
		}
		key, val, ok := strings.Cut(text, "=")
		k := section + strings.TrimSpace(key)
		_, duplicate := fields[k]
		if !ok || duplicate {
			return zero, fmt.Errorf("malformed or repeated setting on line %d", line)
		}
		switch k {
		case "[Interface]PrivateKey", "[Interface]Address", "[Interface]DNS", "[Interface]MTU",
			"[Interface]ListenPort", "[Peer]PublicKey", "[Peer]PresharedKey", "[Peer]AllowedIPs",
			"[Peer]Endpoint", "[Peer]PersistentKeepalive":
			fields[k] = strings.TrimSpace(val)
		default:
			return zero, fmt.Errorf("unsupported setting on line %d (hooks and extra sections are forbidden)", line)
		}
	}
	if scanner.Err() != nil {
		return zero, errors.New("cannot read peer profile")
	}
	t := Tunnel{Media: target, Endpoint: fields["[Peer]Endpoint"], PrivateKey: fields["[Interface]PrivateKey"], PublicKey: fields["[Peer]PublicKey"], PresharedKey: fields["[Peer]PresharedKey"]}
	for _, ip := range strings.Split(fields["[Interface]Address"], ",") {
		addr := strings.TrimSpace(ip)
		if !strings.Contains(addr, "/") {
			addr += "/32"
		}
		p, err := netip.ParsePrefix(addr)
		if err != nil || (p.Addr().Is4() && t.Address.IsValid()) {
			return zero, errors.New("expected one WireGuard IPv4 address")
		}
		if p.Addr().Is4() {
			t.Address = p.Addr()
		}
	}
	allowed := false
	for _, cidr := range strings.Split(fields["[Peer]AllowedIPs"], ",") {
		p, err := netip.ParsePrefix(strings.TrimSpace(cidr))
		if err != nil {
			return zero, errors.New("invalid or missing AllowedIPs")
		}
		allowed = allowed || p.Contains(target)
	}
	if !allowed {
		return zero, errors.New("service address is outside the exported AllowedIPs")
	}
	if err := t.Validate(); err != nil {
		return zero, err
	}
	return t, nil
}
