// Package unifi reads the local UniFi Network Integration API. It never sends a
// write request, follows a redirect or passes a console credential to a Pi.
package unifi

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type Item struct {
	ID, Name, Type string
	Enabled        bool
}
type Site struct {
	Item
	Servers []Item
}

type client struct {
	base, key string
	http      *http.Client
}

func (c *client) list(ctx context.Context, path string) ([]Item, error) {
	var items []Item
	for offset := 0; offset < 10000; {
		uri := fmt.Sprintf("%s%s?offset=%d&limit=100", c.base, path, offset)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, uri, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("X-API-Key", c.key)
		req.Header.Set("Accept", "application/json")
		res, err := c.http.Do(req)
		if err != nil {
			return nil, fmt.Errorf("UniFi request failed: %w", err)
		}
		if res.StatusCode != 200 {
			res.Body.Close()
			return nil, fmt.Errorf("UniFi %s returned HTTP %d (check local API version and permissions)", path, res.StatusCode)
		}
		var page struct {
			Data               []Item
			TotalCount, Offset int
		}
		err = json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&page)
		res.Body.Close()
		if err != nil || page.Data == nil || page.Offset != offset {
			return nil, errors.New("invalid UniFi API response")
		}
		items = append(items, page.Data...)
		offset += len(page.Data)
		if offset >= page.TotalCount {
			return items, nil
		}
		if len(page.Data) == 0 {
			break
		}
	}
	return nil, errors.New("incomplete UniFi page sequence")
}

func Inspect(ctx context.Context, console, key string, ca []byte) ([]Site, error) {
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
	c := client{
		base: "https://" + u.Host + "/proxy/network/integration/v1", key: key,
		http: &http.Client{Timeout: 12 * time.Second, Transport: &http.Transport{TLSClientConfig: cfg}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}
	defer c.http.CloseIdleConnections()
	sites, err := c.list(ctx, "/sites")
	if err != nil {
		return nil, err
	}
	keyPattern := regexp.MustCompile("^[A-Za-z0-9_-]{1,80}$")
	var out []Site
	for _, s := range sites {
		if !keyPattern.MatchString(s.ID) {
			return nil, errors.New("invalid UniFi site ID")
		}
		servers, err := c.list(ctx, "/sites/"+s.ID+"/vpn/servers")
		if err != nil {
			return nil, err
		}
		out = append(out, Site{s, servers})
	}
	return out, nil
}
