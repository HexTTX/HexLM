package hexlm

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"net"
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

// canonicalOrigin normalizes scheme, host, and default port so requests to the configured server
// match regardless of host casing or explicit :443/:80.
func canonicalOrigin(u *url.URL) string {
	if u == nil {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if port == "" {
		switch scheme {
		case "https":
			port = "443"
		case "http":
			port = "80"
		}
	}
	if port == "" {
		return scheme + "://" + host
	}
	return scheme + "://" + net.JoinHostPort(host, port)
}

// pinGuard checks TLS connections to the server's origin against configured SPKI pins. In strict
// mode it clones *http.Transport with a TLS VerifyConnection callback that aborts mismatched
// handshakes with ErrCertPinMismatch before any HTTP request bytes leave the client, and also
// enforces the check in RoundTrip as a fallback for custom RoundTrippers. In report mode it lets
// requests through and records the observed leaf pin for FirstAuth.
//
// Concurrency: safe for concurrent use.
type pinGuard struct {
	base       http.RoundTripper
	pinnedBase http.RoundTripper // cloned *http.Transport enforcing VerifyConnection for ServerURL's origin
	origin     string            // canonical origin of ServerURL; transfers to other origins are not checked
	pins       map[pinHash]struct{}
	strict     bool

	mu       sync.Mutex
	observed string // pin of the leaf of the last server connection that matched no pin, else ""
}

func newPinGuard(base http.RoundTripper, serverURL string, pins map[pinHash]struct{}, strict bool) (*pinGuard, error) {
	u, err := url.Parse(serverURL)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("hexlm: ServerURL %q is not a URL", serverURL)
	}
	if base == nil {
		base = http.DefaultTransport
	}
	g := &pinGuard{
		base:   base,
		origin: canonicalOrigin(u),
		pins:   pins,
		strict: strict,
	}
	if strict {
		if tr, ok := base.(*http.Transport); ok {
			// Isolate pinned connections onto a dedicated cloned transport so VerifyConnection
			// applies strictly to ServerURL's origin (including IP-literal hosts where TLS SNI
			// leaves ServerName empty) without affecting third-party release download hosts.
			pinned := tr.Clone()
			if pinned.TLSClientConfig == nil {
				pinned.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
			}
			prevVerify := pinned.TLSClientConfig.VerifyConnection
			pinned.TLSClientConfig.VerifyConnection = func(cs tls.ConnectionState) error {
				if prevVerify != nil {
					if err := prevVerify(cs); err != nil {
						return err
					}
				}
				if !g.matchesState(&cs) {
					return ErrCertPinMismatch
				}
				return nil
			}
			g.pinnedBase = pinned
		}
	}
	return g, nil
}

func (g *pinGuard) RoundTrip(r *http.Request) (*http.Response, error) {
	sameOrigin := canonicalOrigin(r.URL) == g.origin
	rt := g.base
	if sameOrigin && g.pinnedBase != nil {
		rt = g.pinnedBase
	}
	resp, err := rt.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	if resp.TLS != nil && sameOrigin {
		if g.strict {
			if !g.matchesState(resp.TLS) {
				_ = resp.Body.Close()
				return nil, ErrCertPinMismatch
			}
		} else {
			g.check(resp.TLS)
		}
	}
	return resp, nil
}

func (g *pinGuard) matchesState(state *tls.ConnectionState) bool {
	if state == nil || len(state.PeerCertificates) == 0 {
		return false
	}
	if g.matches(state.PeerCertificates) {
		return true
	}
	for _, chain := range state.VerifiedChains {
		if g.matches(chain) {
			return true
		}
	}
	return false
}

// check records the verdict on one connection. The chain the server presented and the chains
// the client verified both count, so a pinned root the server does not send still matches.
func (g *pinGuard) check(state *tls.ConnectionState) {
	if state == nil || len(state.PeerCertificates) == 0 {
		return
	}
	observed := ""
	if !g.matchesState(state) {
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
// authentication seals its identity in report mode. The identity is sealed before its own request
// connects, so without this the very first sign-in through an intercepting proxy would carry no
// report. Strict mode verifies pins during the TLS handshake itself and does not need probing.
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
