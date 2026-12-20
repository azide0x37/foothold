// Package unifi manages scoped network resources on the operator's local
// UniFi console. Only explicit provisioning and access commands send writes.
package unifi

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Item struct {
	ID, Name, Type, InternalReference string
	Enabled                           bool
}
type Site struct {
	Item
	Servers []Item
}

type Client struct {
	base, key string
	http      *http.Client
}

func Connect(console, key string, ca []byte) (*Client, error) {
	u, err := url.Parse(console)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
		return nil, errors.New("use a console origin such as https://gateway.example.org")
	}
	if strings.TrimSpace(key) == "" {
		return nil, errors.New("provide a local UniFi integration key in UNIFI_API_KEY")
	}
	cfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if len(ca) > 0 {
		cfg.RootCAs = x509.NewCertPool()
		if !cfg.RootCAs.AppendCertsFromPEM(ca) {
			return nil, errors.New("invalid console CA file")
		}
	}
	c := &Client{
		base: "https://" + u.Host + "/proxy/network/integration/v1", key: key,
		http: &http.Client{Timeout: 12 * time.Second, Transport: &http.Transport{TLSClientConfig: cfg}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}
	return c, nil
}
func (c *Client) Close() { c.http.CloseIdleConnections() }

func Inspect(ctx context.Context, console, key string, ca []byte) ([]Site, error) {
	c, err := Connect(console, key, ca)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	return c.Inventory(ctx)
}

func (c *Client) Inventory(ctx context.Context) ([]Site, error) {
	sites, err := pages[Item](ctx, c, "/sites")
	if err != nil {
		return nil, err
	}
	var out []Site
	for _, s := range sites {
		if !idPattern.MatchString(s.ID) {
			return nil, errors.New("invalid UniFi site ID")
		}
		servers, err := pages[Item](ctx, c, "/sites/"+s.ID+"/vpn/servers")
		if err != nil {
			return nil, err
		}
		out = append(out, Site{s, servers})
	}
	return out, nil
}
