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
	// Format names this manifest layout; a later layout gets a new name rather than new fields.
	Format = "hexlm-manifest-1"
	// MaxManifestBytes bounds a manifest as stored and sent.
	MaxManifestBytes = 4 << 10
	// MaxURLChars bounds the download link of a manifest.
	MaxURLChars = 500
	// MaxVersionCode is the largest version code a line uses.
	MaxVersionCode = math.MaxInt32
)

// Errors of keys and manifests.
var (
	// ErrBadKey is a code signing public key that is not standard base64 of 32 bytes.
	ErrBadKey = errors.New("codesign: the public key is not base64 of an Ed25519 key")
	// ErrMalformed is a manifest that is not one JSON object of this format: too large, not
	// UTF-8, with unknown fields or trailing content, or another format name.
	ErrMalformed = errors.New("codesign: the manifest is malformed")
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
	if m.Format != Format {
		return nil, ErrMalformed
	}
	if err := m.check(); err != nil {
		return nil, err
	}
	return &m, nil
}

func (m *Manifest) check() error {
	switch {
	case m.Format != Format:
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
	case !ValidURL(m.DownloadURL, MaxURLChars):
		return &FieldError{Field: "download_url"}
	case m.SizeBytes < 1:
		return &FieldError{Field: "size_bytes"}
	case !validDigest(m.SHA256):
		return &FieldError{Field: "sha256"}
	case m.MinVersionCode < 0 || m.MinVersionCode >= m.VersionCode:
		return &FieldError{Field: "min_version_code"}
	}
	return nil
}

func validDigest(digest string) bool {
	if len(digest) != sha256.Size*2 || strings.ToLower(digest) != digest {
		return false
	}
	_, err := hex.DecodeString(digest)
	return err == nil
}

// ValidURL takes complete http and https addresses only, the rule hosted links follow too.
// Anything a client would run rather than fetch, such as javascript: or data:, is refused.
func ValidURL(raw string, maxChars int) bool {
	if raw == "" || utf8.RuneCountInString(raw) > maxChars {
		return false
	}
	for _, r := range raw {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || parsed.User != nil {
		return false
	}
	return parsed.Scheme == "http" || parsed.Scheme == "https"
}

// SameID reports whether two IDs are the same, either written with or without the hyphens of the
// stored form.
func SameID(a, b string) bool {
	return strings.ReplaceAll(a, "-", "") == strings.ReplaceAll(b, "-", "")
}

// signedBytes is what a manifest signature covers: the format name and a zero byte, then the
// manifest as stored. The prefix keeps a signature the same key made for anything else from
// passing as a manifest's.
func signedBytes(raw []byte) []byte {
	return append(append(append(make([]byte, 0, len(Format)+1+len(raw)), Format...), 0), raw...)
}

// Sign signs a manifest as stored.
func Sign(key ed25519.PrivateKey, raw []byte) []byte {
	return ed25519.Sign(key, signedBytes(raw))
}

// Verify reports whether sig is the signature of key over the manifest as stored.
func Verify(key ed25519.PublicKey, raw, sig []byte) bool {
	return len(key) == ed25519.PublicKeySize && len(sig) == ed25519.SignatureSize && ed25519.Verify(key, signedBytes(raw), sig)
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
