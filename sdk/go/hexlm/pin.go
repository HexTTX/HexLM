package hexlm

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
)

// pinPrefix names the hash of a pin. Config.CertPins may carry it; reported pins always do.
const pinPrefix = "sha256/"

type pinHash = [sha256.Size]byte

// parsePins reads Config.CertPins, rejecting any entry that is not standard base64 of a SHA-256
// hash.
func parsePins(pins []string) (map[pinHash]struct{}, error) {
	out := make(map[pinHash]struct{}, len(pins))
	for _, pin := range pins {
		raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(strings.TrimSpace(pin), pinPrefix))
		if err != nil || len(raw) != sha256.Size {
			return nil, fmt.Errorf("hexlm: CertPins entry %q is not standard base64 of a SHA-256 hash", pin)
		}
		out[pinHash(raw)] = struct{}{}
	}
	return out, nil
}

// spkiHash is the pin of one certificate: the SHA-256 of its SubjectPublicKeyInfo.
func spkiHash(cert *x509.Certificate) pinHash {
	return sha256.Sum256(cert.RawSubjectPublicKeyInfo)
}

// formatPin writes a hash the way ObservedPin reports it.
func formatPin(h pinHash) string {
	return pinPrefix + base64.StdEncoding.EncodeToString(h[:])
}

// pinGuard checks every TLS connection to the server against the configured pins. It wraps the
// transport rather than the TLS configuration so a host's own HTTP client is checked too. It
// never fails a request: certificate validation stays with the transport, and the verdict only
// rides along with the next first authentication for the server to judge.
//
// Concurrency: safe for concurrent use.
type pinGuard struct {
	base http.RoundTripper
	host string // the server's host and port; transfers to other hosts are not checked
	pins map[pinHash]struct{}

	mu       sync.Mutex
	observed string // pin of the leaf of the last server connection that matched no pin, else ""
}

func newPinGuard(base http.RoundTripper, serverURL string, pins map[pinHash]struct{}) (*pinGuard, error) {
	u, err := url.Parse(serverURL)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("hexlm: ServerURL %q is not a URL", serverURL)
	}
	if base == nil {
		base = http.DefaultTransport
	}
	return &pinGuard{base: base, host: u.Host, pins: pins}, nil
}

func (g *pinGuard) RoundTrip(r *http.Request) (*http.Response, error) {
	resp, err := g.base.RoundTrip(r)
	if err == nil && resp.TLS != nil && strings.EqualFold(r.URL.Host, g.host) {
		g.check(resp.TLS)
	}
	return resp, err
}

// check records the verdict on one connection. The chain the server presented and the chains
// the client verified both count, so a pinned root the server does not send still matches.
func (g *pinGuard) check(state *tls.ConnectionState) {
	if len(state.PeerCertificates) == 0 {
		return
	}
	matched := g.matches(state.PeerCertificates)
	for _, chain := range state.VerifiedChains {
		matched = matched || g.matches(chain)
	}
	observed := ""
	if !matched {
		observed = formatPin(spkiHash(state.PeerCertificates[0]))
	}
	g.mu.Lock()
	g.observed = observed
	g.mu.Unlock()
}

func (g *pinGuard) matches(chain []*x509.Certificate) bool {
	for _, cert := range chain {
		if _, ok := g.pins[spkiHash(cert)]; ok {
			return true
		}
	}
	return false
}

// observedPin is what the next first authentication reports: the leaf's pin when the last
// connection to the server matched none, else empty.
func (g *pinGuard) observedPin() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.observed
}

// probePins makes sure the pins have been checked on a live connection before a first
// authentication seals its identity. The identity is sealed before its own request connects, so
// without this the very first sign-in through an intercepting proxy would carry no report. Any
// answer will do, and the connection is kept for the frame that follows; a failure is left to
// that request.
func (c *Client) probePins(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, c.cfg.ServerURL+"/term", nil)
	if err != nil {
		return
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return
	}
	_ = resp.Body.Close()
}
