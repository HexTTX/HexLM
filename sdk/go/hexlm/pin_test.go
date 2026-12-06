package hexlm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"strings"
	"testing"
)

func TestCertPinsMustBeBase64OfASHA256Hash(t *testing.T) {
	s := newFakeServer(t)
	good := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, sha256.Size))
	for _, pin := range []string{
		"",
		"not base64",
		base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 20)),
		base64.RawStdEncoding.EncodeToString(bytes.Repeat([]byte{7}, sha256.Size)),
		strings.NewReplacer("+", "-", "/", "_").Replace(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0xfb}, sha256.Size))),
		"sha1/" + good,
	} {
		cfg := newTestConfig(t, s)
		cfg.CertPins = []string{good, pin}
		if c, err := New(cfg); err == nil {
			_ = c.Close()
			t.Errorf("pin %q was taken", pin)
		}
	}
	cfg := newTestConfig(t, s)
	cfg.CertPins = []string{good, pinPrefix + good}
	mustClient(t, cfg)
}

func TestCertPinMismatchIsReportedAndSignInGoesOn(t *testing.T) {
	s := newFakeTLSServer(t)
	leaf := sha256.Sum256(s.http.Certificate().RawSubjectPublicKeyInfo)
	pin := base64.StdEncoding.EncodeToString(leaf[:])
	other := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, sha256.Size))
	for _, tc := range []struct {
		name string
		pins []string
		want string
	}{
		{"unpinned", nil, ""},
		{"matching", []string{other, pin}, ""},
		{"prefixed", []string{pinPrefix + pin}, ""},
		{"mismatch", []string{other}, pinPrefix + pin},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := newTestConfig(t, s)
			cfg.HTTPClient = s.http.Client()
			cfg.CertPins = tc.pins
			cfg.PinMode = "report"
			c := mustClient(t, cfg)
			if err := c.SignIn(context.Background(), account("alice")); err != nil {
				t.Fatal(err)
			}
			s.mu.Lock()
			got := s.identities[len(s.identities)-1].GetObservedPin()
			s.mu.Unlock()
			if got != tc.want {
				t.Fatalf("first auth reported %q, want %q", got, tc.want)
			}
			if _, err := fetchVar(t, c); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestPinGuardMatchesAnyCertificateOfTheChain(t *testing.T) {
	leaf := &x509.Certificate{RawSubjectPublicKeyInfo: []byte("leaf")}
	intermediate := &x509.Certificate{RawSubjectPublicKeyInfo: []byte("intermediate")}
	root := &x509.Certificate{RawSubjectPublicKeyInfo: []byte("root")}
	guard := func(pinned ...*x509.Certificate) *pinGuard {
		pins := map[pinHash]struct{}{}
		for _, cert := range pinned {
			pins[spkiHash(cert)] = struct{}{}
		}
		return &pinGuard{pins: pins}
	}
	presented := &tls.ConnectionState{PeerCertificates: []*x509.Certificate{leaf, intermediate}}
	verified := &tls.ConnectionState{
		PeerCertificates: []*x509.Certificate{leaf, intermediate},
		VerifiedChains:   [][]*x509.Certificate{{leaf, intermediate, root}},
	}
	leafPin := formatPin(spkiHash(leaf))

	g := guard(intermediate)
	g.check(presented)
	if got := g.observedPin(); got != "" {
		t.Fatalf("a pinned intermediate reported %q", got)
	}
	g = guard(root)
	g.check(presented)
	if got := g.observedPin(); got != leafPin {
		t.Fatalf("an unmatched chain reported %q, want the leaf %q", got, leafPin)
	}
	g.check(verified)
	if got := g.observedPin(); got != "" {
		t.Fatalf("a pinned root in the verified chain reported %q; a matching connection clears the last mismatch", got)
	}
}
