// Package codesign defines the signed manifest that describes the package of one build: what the
// owner signs with the line's code signing key, what the server checks before it offers the build
// as an upgrade, and what a terminal verifies before it installs the package. The private key
// stays with the owner; the server only ever holds the public key.
package codesign

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// Format names the v1 manifest layout, kept for backward compatibility.
	Format = "hexlm-manifest-1"
	// FormatV2 names the v2 manifest layout with issued/expires timestamps, revocation epoch,
	// and strict HTTPS-only download links.
	FormatV2 = "hexlm-manifest-2"
	// MaxManifestBytes bounds a manifest as stored and sent.
	MaxManifestBytes = 4 << 10
	// MaxURLChars bounds the download link of a manifest.
	MaxURLChars = 500
	// MaxVersionCode is the largest version code a line uses.
	MaxVersionCode = math.MaxInt32
	// MaxIssuedAtSkewMs is the maximum forward clock tolerance (24 hours) for v2 IssuedAt.
	MaxIssuedAtSkewMs = 24 * 60 * 60 * 1000
)

// Errors of keys and manifests.
var (
	// ErrBadKey is a code signing public key that is not standard base64 of 32 bytes.
	ErrBadKey = errors.New("codesign: the public key is not base64 of an Ed25519 key")
	// ErrMalformed is a manifest that is not one JSON object of a supported format: too large, not
	// UTF-8, with unknown fields or trailing content, or an unsupported format name.
	ErrMalformed = errors.New("codesign: the manifest is malformed")
	// ErrManifestExpired is a v2 manifest whose expires_at has passed or whose issued_at is too
	// far in the future.
	ErrManifestExpired = errors.New("codesign: the manifest is expired or not yet valid")
	// ErrManifestEpoch is a manifest whose min_epoch is below the caller's required epoch.
	ErrManifestEpoch = errors.New("codesign: the manifest epoch is below the minimum required")
)

// FieldError is a manifest whose field holds a value no build can have.
type FieldError struct {
	Field string
}

func (e *FieldError) Error() string {
	return "codesign: the manifest field " + e.Field + " is invalid"
}

// Manifest describes the package of one build. The IDs may be written with or without the hyphens
// of their stored form.
type Manifest struct {
	Format        string `json:"format"`
	SoftwareID    string `json:"software_id"`
	VersionID     string `json:"version_id"`
	VersionNumber string `json:"version_number"`
	VersionCode   int64  `json:"version_code"`
	Platform      string `json:"platform"`
	DownloadURL   string `json:"download_url"`
	SizeBytes     int64  `json:"size_bytes"`
	// SHA256 is the lowercase hex SHA-256 of the package.
	SHA256 string `json:"sha256"`
	// MinVersionCode is the lowest version code the package installs over; 0 means any.
	MinVersionCode int64 `json:"min_version_code"`
	// IssuedAt is the manifest creation time in Unix milliseconds (required in hexlm-manifest-2;
	// must be 0 in hexlm-manifest-1).
	IssuedAt int64 `json:"issued_at,omitempty"`
	// ExpiresAt is the manifest expiration time in Unix milliseconds (required in hexlm-manifest-2;
	// must be 0 in hexlm-manifest-1).
	ExpiresAt int64 `json:"expires_at,omitempty"`
	// MinEpoch is a monotonic revocation counter >= 0 (optional in hexlm-manifest-2; must be 0 in
	// hexlm-manifest-1).
	MinEpoch int64 `json:"min_epoch,omitempty"`
}

// Encode writes a manifest the way the signing tool stores it. Any encoding that parses would do:
// the signature covers the bytes, so they are kept and sent exactly as written.
func Encode(m *Manifest) ([]byte, error) {
	if err := m.check(); err != nil {
		return nil, err
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

// Parse reads a manifest and checks every field on its own. Whether it matches a given build is
// for the caller to compare.
func Parse(raw []byte) (*Manifest, error) {
	if len(raw) == 0 || len(raw) > MaxManifestBytes || !utf8.Valid(raw) {
		return nil, ErrMalformed
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var m Manifest
	if err := decoder.Decode(&m); err != nil {
		return nil, ErrMalformed
	}
	if decoder.More() {
		return nil, ErrMalformed
	}
	if m.Format != Format && m.Format != FormatV2 {
		return nil, ErrMalformed
	}
	if err := m.check(); err != nil {
		return nil, err
	}
	return &m, nil
}

func (m *Manifest) check() error {
	switch {
	case m.Format != Format && m.Format != FormatV2:
		return &FieldError{Field: "format"}
	case strings.TrimSpace(m.SoftwareID) == "":
		return &FieldError{Field: "software_id"}
	case strings.TrimSpace(m.VersionID) == "":
		return &FieldError{Field: "version_id"}
	case strings.TrimSpace(m.VersionNumber) == "":
		return &FieldError{Field: "version_number"}
	case m.VersionCode < 1 || m.VersionCode > MaxVersionCode:
		return &FieldError{Field: "version_code"}
	case strings.TrimSpace(m.Platform) == "":
		return &FieldError{Field: "platform"}
	case m.Format == Format && !ValidURL(m.DownloadURL, MaxURLChars):
		return &FieldError{Field: "download_url"}
	case m.Format == FormatV2 && !ValidHTTPSURL(m.DownloadURL, MaxURLChars):
		return &FieldError{Field: "download_url"}
	case m.SizeBytes < 1:
		return &FieldError{Field: "size_bytes"}
	case !validDigest(m.SHA256):
		return &FieldError{Field: "sha256"}
	case m.MinVersionCode < 0 || m.MinVersionCode >= m.VersionCode:
		return &FieldError{Field: "min_version_code"}
	}
	if m.Format == Format {
		// Enforce strict v1 schema so v2 metadata cannot smuggle into legacy manifests.
		switch {
		case m.IssuedAt != 0:
			return &FieldError{Field: "issued_at"}
		case m.ExpiresAt != 0:
			return &FieldError{Field: "expires_at"}
		case m.MinEpoch != 0:
			return &FieldError{Field: "min_epoch"}
		}
		return nil
	}
	switch {
	case m.IssuedAt <= 0:
		return &FieldError{Field: "issued_at"}
	case m.ExpiresAt <= m.IssuedAt:
		return &FieldError{Field: "expires_at"}
	case m.MinEpoch < 0:
		return &FieldError{Field: "min_epoch"}
	}
	return nil
}

// CheckFreshness validates manifest freshness and revocation epoch bounds against the caller's
// clock (Unix ms) and required minimum epoch. Pass nowMs <= 0 to skip wall-clock checks and
// minEpoch <= 0 to skip epoch enforcement.
func (m *Manifest) CheckFreshness(nowMs, minEpoch int64) error {
	if m == nil {
		return ErrMalformed
	}
	switch m.Format {
	case Format:
		if minEpoch > 0 {
			return fmt.Errorf("%w: legacy %s carries no revocation epoch", ErrManifestEpoch, Format)
		}
		return nil
	case FormatV2:
		if m.IssuedAt <= 0 || m.ExpiresAt <= m.IssuedAt {
			return fmt.Errorf("%w: invalid issued_at/expires_at bounds", ErrManifestExpired)
		}
		if nowMs > 0 && nowMs >= m.ExpiresAt {
			return fmt.Errorf("%w: expired at %d (now %d)", ErrManifestExpired, m.ExpiresAt, nowMs)
		}
		if nowMs > 0 && m.IssuedAt > nowMs && m.IssuedAt-nowMs > MaxIssuedAtSkewMs {
			return fmt.Errorf("%w: issued_at %d exceeds forward clock tolerance (now %d)", ErrManifestExpired, m.IssuedAt, nowMs)
		}
		if minEpoch > 0 && m.MinEpoch < minEpoch {
			return fmt.Errorf("%w: manifest epoch %d is below required %d", ErrManifestEpoch, m.MinEpoch, minEpoch)
		}
		return nil
	default:
		return ErrMalformed
	}
}

func validDigest(digest string) bool {
	if len(digest) != sha256.Size*2 || strings.ToLower(digest) != digest {
		return false
	}
	_, err := hex.DecodeString(digest)
	return err == nil
}

func validURL(raw string, maxChars int, httpsOnly bool) bool {
	if raw == "" || utf8.RuneCountInString(raw) > maxChars {
		return false
	}
	for _, r := range raw {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || parsed.Hostname() == "" || parsed.User != nil || strings.ContainsRune(parsed.Host, '\\') {
		return false
	}
	if httpsOnly {
		return parsed.Scheme == "https"
	}
	return parsed.Scheme == "http" || parsed.Scheme == "https"
}

// ValidURL takes complete http and https addresses only, the rule hosted links follow too.
// Anything a client would run rather than fetch, such as javascript: or data:, is refused.
func ValidURL(raw string, maxChars int) bool {
	return validURL(raw, maxChars, false)
}

// ValidHTTPSURL enforces strict https:// addresses without userinfo, control characters,
// whitespace, or backslash authority tricks. Required for hexlm-manifest-2 download URLs.
func ValidHTTPSURL(raw string, maxChars int) bool {
	return validURL(raw, maxChars, true)
}

// SameID reports whether two IDs are the same, either written with or without the hyphens of the
// stored form.
func SameID(a, b string) bool {
	return strings.ReplaceAll(a, "-", "") == strings.ReplaceAll(b, "-", "")
}

// detectFormat extracts the exact top-level "format" string from raw to select the signing domain
// prefix. Non-JSON payloads and v1 manifests fall back to Format so existing callers and raw-byte
// tests stay compatible.
func detectFormat(raw []byte) string {
	if len(raw) == 0 || len(raw) > MaxManifestBytes {
		return Format
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return Format
	}
	if rawFmt, ok := obj["format"]; ok {
		var format string
		if err := json.Unmarshal(rawFmt, &format); err == nil && format == FormatV2 {
			return FormatV2
		}
	}
	return Format
}

// signedBytesFor builds the domain-separated signing input: format + "\x00" + raw.
// Separating v1 and v2 prefixes prevents cross-version signature confusion.
func signedBytesFor(format string, raw []byte) []byte {
	if format == "" {
		format = Format
	}
	return append(append(append(make([]byte, 0, len(format)+1+len(raw)), format...), 0), raw...)
}

// SignFor signs raw under an explicit manifest format domain prefix.
func SignFor(key ed25519.PrivateKey, format string, raw []byte) []byte {
	return ed25519.Sign(key, signedBytesFor(format, raw))
}

// Sign signs a manifest as stored, detecting v1 vs v2 from its format field.
func Sign(key ed25519.PrivateKey, raw []byte) []byte {
	return SignFor(key, detectFormat(raw), raw)
}

// Verify reports whether sig is the signature of key over the manifest as stored, using the
// domain prefix matching the manifest's format field.
func Verify(key ed25519.PublicKey, raw, sig []byte) bool {
	if len(key) != ed25519.PublicKeySize || len(sig) != ed25519.SignatureSize {
		return false
	}
	return ed25519.Verify(key, signedBytesFor(detectFormat(raw), raw), sig)
}

// ParsePublicKey reads a code signing public key written as standard base64.
func ParsePublicKey(encoded string) (ed25519.PublicKey, error) {
	raw, err := base64.StdEncoding.Strict().DecodeString(strings.TrimSpace(encoded))
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return nil, ErrBadKey
	}
	return ed25519.PublicKey(raw), nil
}

// EncodePublicKey writes a code signing public key the way the console takes it.
func EncodePublicKey(key ed25519.PublicKey) string {
	return base64.StdEncoding.EncodeToString(key)
}

// Fingerprint names a code signing public key in a few characters: the lowercase hex of the first
// 16 bytes of its SHA-256. Versions record it to know which key their builds embed.
func Fingerprint(key ed25519.PublicKey) string {
	sum := sha256.Sum256(key)
	return hex.EncodeToString(sum[:16])
}

// Describe is a short line about a manifest for logs and tools.
func (m *Manifest) Describe() string {
	return fmt.Sprintf("%s %s (code %d, %s, %d bytes)", m.VersionID, m.VersionNumber, m.VersionCode, m.Platform, m.SizeBytes)
}
