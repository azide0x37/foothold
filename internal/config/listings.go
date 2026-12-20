package config

import (
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Listings supply display metadata only. They cannot grant access, set a
// destination, or provide a URL. The page always builds links to the Pi.
type Listing struct {
	Scheme string
	Name   string
}

type Listings map[uint16]Listing

func (l *Listings) Add(input string) error {
	raw, rest, ok := strings.Cut(input, "=")
	scheme, name, sep := strings.Cut(rest, ":")
	n, err := strconv.ParseUint(raw, 10, 16)
	if !ok || !sep || err != nil {
		return errors.New("use --service 'port=http|https|tcp:Display name'")
	}
	port := uint16(n)
	item := Listing{Scheme: scheme, Name: strings.TrimSpace(name)}
	if err := item.validate(port); err != nil {
		return err
	}
	if *l == nil {
		*l = make(Listings)
	}
	if _, found := (*l)[port]; found {
		return fmt.Errorf("duplicate service name for port %d", port)
	}
	(*l)[port] = item
	return nil
}

func (s Listing) validate(port uint16) error {
	if port < 1024 || port == MediaPort || (s.Scheme != "http" && s.Scheme != "https" && s.Scheme != "tcp") {
		return errors.New("use a shareable port and one of http, https or tcp")
	}
	if strings.HasPrefix(s.Name, "//") || strings.Contains(s.Name, "://") {
		return errors.New("provide a service name instead of a URL")
	}
	if s.Name == "" || strings.TrimSpace(s.Name) != s.Name || len(s.Name) > 48 || !utf8.ValidString(s.Name) || strings.IndexFunc(s.Name, func(r rune) bool { return !unicode.IsPrint(r) }) != -1 {
		return errors.New("provide a printable service name up to 48 bytes")
	}
	return nil
}

func (l Listings) Validate(hidden uint16) error {
	if len(l) > MaxPorts {
		return errors.New("too many service labels")
	}
	for port, item := range l {
		if port == hidden {
			return errors.New("the catalog is not a shared service")
		}
		if err := item.validate(port); err != nil {
			return err
		}
	}
	return nil
}

// For returns only labels corresponding to the given grants.
func (l Listings) For(grants []netip.AddrPort) Listings {
	matched := make(Listings)
	for _, target := range grants {
		if item, ok := l[target.Port()]; ok {
			matched[target.Port()] = item
		}
	}
	return matched
}
