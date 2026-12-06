// Package hexlm is the HexLM terminal SDK for Go. A host builds one Client for its software line
// with New, signs in or resumes the stored device chain, and sends daily requests through it; the
// client keeps the session alive with heartbeats, rebuilds it when the server drops it, shares it
// with other instances of the same software on Windows, and hands messages and session ends to
// the host through callbacks. The SDK draws no user interface.
package hexlm

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
)

// Version is the SDK's version; all four SDKs share one number.
const Version = "1.0.1"

// Config is what a host fills in when it builds its client. The identifiers and keys come from the
// version row in the console and are fixed for a build.
type Config struct {
	// ServerURL is where the server listens, such as https://lm.example.com; /term is appended.
	ServerURL string
	// SoftwareID and VersionID are as the console shows them; hyphens are dropped before sending.
	SoftwareID string
	VersionID  string
	// VersionKey is the version's public key string, hlmv1: followed by base64.
	VersionKey string

	// AppVersion is this build's version as people read it, such as 2.3.1; the default device name
	// is the system's name and this.
	AppVersion string
	// Platform and VersionCode are this build's platform as the server names it (all, windows,
	// macos, linux, android or ios) and its version code; an upgrade must name this platform or
	// "all" and a larger code.
	Platform    string
	VersionCode int64
	// CodeSignKey is the line's code signing public key, standard base64 of 32 bytes, which every
	// upgrade manifest must be signed with. Empty turns upgrade checks off.
	CodeSignKey string
	// MinManifestEpoch is the lowest revocation epoch an upgrade manifest may carry. When positive,
	// only hexlm-manifest-2 manifests with MinEpoch >= MinManifestEpoch are accepted, and legacy
	// hexlm-manifest-1 manifests (which carry no epoch) are rejected.
	MinManifestEpoch int64
	// SSO maps the ProviderID of each enterprise single sign-on the line offers to the
	// authorization endpoint of its identity provider, as the organization configured it.
	SSO map[string]string
	// CertPins are the expected server certificates, each the SHA-256 hash of a certificate's
	// SubjectPublicKeyInfo in standard base64, with or without a sha256/ prefix, as
	//
	//	openssl x509 -in cert.pem -pubkey -noout | openssl pkey -pubin -outform der |
	//	    openssl dgst -sha256 -binary | base64
	//
	// prints it. A connection passes when any certificate of the server's chain matches any pin,
	// so pin the key of the edge certificate or of an intermediate CA rather than a leaf that is
	// renewed often. By default (PinMode == "" or "strict"), a mismatch aborts the TLS handshake
	// with ErrCertPinMismatch before any HTTP bytes are sent; set PinMode to "report" to allow the
	// connection and report the observed leaf pin on the next sign-in instead. Ordinary certificate
	// validation applies either way. Empty checks nothing; only https connections are checked.
	CertPins []string
	// PinMode selects how CertPins mismatches are handled: "strict" (default when CertPins is
	// non-empty) aborts with ErrCertPinMismatch before sending request bytes; "report" lets the
	// server's line pin policy decide via ObservedPin.
	PinMode string
	// AllowInsecureHTTP permits a non-loopback http:// ServerURL. By default plain HTTP is
	// accepted only for loopback hosts (127.0.0.1, localhost, ::1).
	AllowInsecureHTTP bool
	// AllowUnauthenticatedRejects permits destructive actions (deleting the stored chain on 23,
	// ending the session on 20/21/29/62/67, or opening an OAuth flow on 27) from unsigned
	// rejections, for compatibility with older servers that do not sign rejections.
	AllowUnauthenticatedRejects bool
	// IsolateSession keeps session state strictly in this process without creating Windows named
	// shared memory/mutex objects or Unix instance lock files.
	IsolateSession bool

	// DeviceID overrides the device identifier the SDK derives from the machine.
	DeviceID string
	// Store keeps the device chain between runs; nil uses the default store for the platform.
	Store Store
	// StoreDir is where the default store and the lock live; empty uses the platform's per-user
	// application data directory.
	StoreDir string
	// Dog signs for a hardware key identity, so the SDK can sign in again on its own when the device
	// chain can no longer be rebuilt; nil leaves that to the host.
	Dog Dog
	// HTTPClient sends the frames; nil uses a client with the SDK's timeouts.
	HTTPClient *http.Client

	// OnMessage receives each message the server holds for this identity, once per process. The
	// message counts as shown when the callback returns. Nil drops messages, still acknowledging
	// them.
	OnMessage func(Message)
	// OnSessionEnd hears that the server ended the session or refused to rebuild it.
	OnSessionEnd func(SessionEnd)

	// StartJitter bounds the random wait before the first bootstrap after start, which spreads a
	// crowd of terminals reconnecting at once; zero means 3 seconds and a negative value none.
	StartJitter time.Duration
}

// Dog signs as a hardware key: the key version (ed25519, p256 or sm2), the public key as the dog
// encodes it in hex, and a 64-byte signature over the message the SDK hands it.
type Dog interface {
	KeyVer() string
	PublicKey() string
	Sign(message []byte) ([]byte, error)
}

// Message is a message the server held for the identity, shown by the host.
type Message struct {
	ID string
	// StyleID picks how to show it; 0 is plain text and unknown values fall back to it.
	StyleID  uint32
	Content  string
	Priority termv1.MsgPriority
	// RecordID names the enforcement record an enforcement notice is about, for an appeal.
	RecordID string
}

// SessionEnd tells the host why its session is gone.
type SessionEnd struct {
	// Status is what the server answered: 20 revoked version, 21 gate closed, 29 kicked by a newer
	// sign-in, 62 frozen, 67 dropped by risk control, 23 when the chain cannot be rebuilt.
	Status termv1.Status
	// Reject is the payload that came with it; on 20 it names the build to move to.
	Reject *termv1.RejectPayload
	// SignInRequired is set when only a new sign-in brings the session back.
	SignInRequired bool
}

// Network pacing from the SDK's rules: timeouts per request and for file transfers, and the
// backoff of retries after network errors.
const (
	connectTimeout  = 10 * time.Second
	requestTimeout  = 30 * time.Second
	backoffBase     = time.Second
	backoffCap      = 60 * time.Second
	defaultJitter   = 3 * time.Second
	reissueReplay   = 60 * time.Second
	seqHeadroom     = 1024
	maxNetworkTries = 5
)

func (c *Config) pinModeStrict() bool {
	return c.PinMode == "" || c.PinMode == "strict"
}

func validateServerURL(raw string, allowInsecureHTTP bool) error {
	for i := 0; i < len(raw); i++ {
		if raw[i] < 0x20 || raw[i] == 0x7f {
			return errors.New("hexlm: ServerURL contains control characters")
		}
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("hexlm: ServerURL is not a valid URL: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && scheme != "http" {
		return fmt.Errorf("hexlm: ServerURL scheme %q must be https or http", u.Scheme)
	}
	if u.Host == "" || u.User != nil || strings.ContainsRune(u.Host, '\\') {
		return errors.New("hexlm: ServerURL has an invalid authority")
	}
	host := u.Hostname()
	if host == "" {
		return errors.New("hexlm: ServerURL host is empty")
	}
	if scheme == "http" && !isLoopbackHost(host) && !allowInsecureHTTP {
		return errors.New("hexlm: non-loopback http:// ServerURL requires AllowInsecureHTTP")
	}
	return nil
}

func (c *Config) check() error {
	switch {
	case c.ServerURL == "":
		return errors.New("hexlm: ServerURL is required")
	case c.SoftwareID == "" || c.VersionID == "":
		return errors.New("hexlm: SoftwareID and VersionID are required")
	}
	if err := validateServerURL(c.ServerURL, c.AllowInsecureHTTP); err != nil {
		return err
	}
	if c.PinMode != "" && c.PinMode != "strict" && c.PinMode != "report" {
		return fmt.Errorf("hexlm: PinMode %q must be \"strict\" or \"report\"", c.PinMode)
	}
	if c.MinManifestEpoch < 0 {
		return errors.New("hexlm: MinManifestEpoch must not be negative")
	}
	if _, _, err := termcrypto.ParsePublicKey(c.VersionKey); err != nil {
		return errors.New("hexlm: VersionKey is not a version public key string")
	}
	c.ServerURL = strings.TrimRight(c.ServerURL, "/")
	return nil
}
