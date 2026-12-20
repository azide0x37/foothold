package unifi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
)

var idPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,80}$`)

func (c *Client) request(ctx context.Context, method, path string, body, out any) error {
	// Paths are constructed by the client. Never accept a URL from a response.
	if !strings.HasPrefix(path, "/") || strings.Contains(path, "..") {
		return errors.New("invalid UniFi path")
	}
	base := c.base
	if strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/v2/") {
		base = strings.TrimSuffix(base, "/integration/v1")
	}
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(b)
	}
	r, err := http.NewRequestWithContext(ctx, method, base+path, reader)
	if err != nil {
		return errors.New("invalid local API request")
	}
	r.Header.Set("X-API-Key", c.key)
	r.Header.Set("Accept", "application/json")
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(r)
	if err != nil {
		return fmt.Errorf("UniFi %s %s: %w", method, path, err)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return fmt.Errorf("UniFi %s %s returned HTTP %d", method, path, res.StatusCode)
	}
	if out == nil {
		return nil
	}
	if json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(out) != nil {
		return fmt.Errorf("invalid UniFi response to %s %s", method, path)
	}
	return nil
}

func pages[T any](ctx context.Context, c *Client, path string) ([]T, error) {
	var all []T
	for offset := 0; offset < 10000; {
		var p struct {
			Data       []T
			Offset     int
			TotalCount *int
		}
		if err := c.request(ctx, "GET", fmt.Sprintf("%s?limit=100&offset=%d", path, offset), nil, &p); err != nil {
			return nil, err
		}
		if p.Data == nil || p.TotalCount == nil || offset != p.Offset || *p.TotalCount < offset+len(p.Data) {
			return nil, errors.New("unexpected UniFi pagination")
		}
		all = append(all, p.Data...)
		offset += len(p.Data)
		if offset == *p.TotalCount {
			return all, nil
		}
		if len(p.Data) == 0 {
			break
		}
	}
	return nil, errors.New("incomplete UniFi inventory")
}

func choose(items []Item, name, kind string) (Item, error) {
	var match []Item
	for _, i := range items {
		if name == "" || i.ID == name || strings.EqualFold(i.Name, name) || i.InternalReference != "" && i.InternalReference == name {
			match = append(match, i)
		}
	}
	if len(match) != 1 || !idPattern.MatchString(match[0].ID) {
		return Item{}, fmt.Errorf("select exactly one %s by name or ID (matched %d)", kind, len(match))
	}
	return match[0], nil
}

func (c *Client) Site(ctx context.Context, name string) (Item, error) {
	s, err := pages[Item](ctx, c, "/sites")
	if err != nil {
		return Item{}, err
	}
	return choose(s, name, "site")
}
