package relay

import (
	"net/http"
	"net/netip"
	"strings"
	"sync/atomic"

	"github.com/azide0x37/foothold/internal/portal"
)

func (t *Tunnel) directory(lan netip.Prefix, host string, ready *atomic.Pointer[Identity]) http.Handler {
	ip, localName := lan.Addr().String(), host+".local"
	h := portal.Directory(localName, ip, false, func() portal.DirectoryState {
		state := portal.DirectoryState{}
		if t.web != nil {
			state.WebName = t.web.Name
			state.WebPort = t.web.Port
		}
		s := t.listeners.Load()
		if s == nil {
			state.Checking = t.shares.Dynamic() || len(t.shares.Fixed) > 0
		} else {
			state.Paused, state.Conflict, state.Listings = s.Paused, s.Conflict, s.Listings
			if s.Dynamic {
				state.Ports = s.Ports
			} else if s.reachable != nil {
				state.Ports = s.reachable()
			}
		}
		state.Ready = ready.Load() != nil
		return state
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.ToLower(strings.TrimSuffix(r.Host, ":80"))
		if !clientAllowed(r.RemoteAddr, lan) || (name != ip && name != localName && name != host) {
			http.Error(w, "Local clients only", http.StatusForbidden)
			return
		}
		h.ServeHTTP(w, r)
	})
}
