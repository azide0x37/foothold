// Package catalog describes active UniFi service grants. Alice signs a
// response to a fresh challenge, so a cached response cannot re-open a port
// after revocation. The Pi stores only the verification key.
package catalog

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"time"

	"github.com/azide0x37/foothold/internal/config"
)

const Path = "/v1/services"

type Snapshot struct {
	Nonce    string
	Services []netip.AddrPort
}
type reply struct {
	Snapshot  Snapshot
	Signature []byte
}

func data(s Snapshot) []byte {
	b, _ := json.Marshal(s)
	return append([]byte("Foothold service catalog v1\n"), b...)
}

// Handler is bound to one peer's WireGuard source, never a forwarded header.
func Handler(peer netip.Addr, private ed25519.PrivateKey, load func(context.Context) ([]netip.AddrPort, error)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		addr, err := netip.ParseAddrPort(r.RemoteAddr)
		if err != nil || addr.Addr() != peer || r.Method != "GET" || r.URL.Path != Path || r.URL.RawQuery != "" {
			http.NotFound(w, r)
			return
		}
		nonce := r.Header.Get("Foothold-Challenge")
		if decoded, e := hex.DecodeString(nonce); e != nil || len(decoded) != 32 {
			http.Error(w, "invalid challenge", 400)
			return
		}
		targets, err := load(r.Context())
		if err != nil || len(private) != ed25519.PrivateKeySize {
			http.Error(w, "no verified policy", 503)
			return
		}
		s := Snapshot{nonce, targets}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(reply{s, ed25519.Sign(private, data(s))})
	})
}

// Fetch uses only the caller-supplied WireGuard transport and follows no redirects.
func Fetch(ctx context.Context, s config.Shares, via http.RoundTripper) ([]netip.AddrPort, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var challenge [32]byte
	rand.Read(challenge[:])
	nonce := hex.EncodeToString(challenge[:])
	req, err := http.NewRequestWithContext(ctx, "GET", "http://"+s.Catalog.String()+Path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Foothold-Challenge", nonce)
	resp, err := via.RoundTrip(req)
	if err != nil {
		return nil, errors.New("catalog unavailable through WireGuard")
	}
	defer resp.Body.Close()
	var result reply
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 8192)).Decode(&result) != nil ||
		result.Snapshot.Nonce != nonce || len(s.VerificationKey) != ed25519.PublicKeySize ||
		!ed25519.Verify(s.VerificationKey, data(result.Snapshot), result.Signature) {
		return nil, errors.New("no fresh signed service list")
	}
	if err := s.Check(result.Snapshot.Services); err != nil {
		return nil, err
	}
	return result.Snapshot.Services, nil
}
