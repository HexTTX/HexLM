package codesign

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func sampleManifest() *Manifest {
	return &Manifest{
		Format: Format, SoftwareID: "Hex-4kQm-2xTz", VersionID: "vr-8kQm-2xTz", VersionNumber: "1.2.0",
		VersionCode: 120, Platform: "windows", DownloadURL: "https://cdn.example.com/setup-1.2.0.exe",
		SizeBytes: 1024, SHA256: strings.Repeat("ab", 32), MinVersionCode: 100,
	}
}

func TestManifestsRoundTripAndVerifyOnlyAsSigned(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	raw, err := Encode(sampleManifest())
	require.NoError(t, err)
	sig := Sign(private, raw)
	require.True(t, Verify(public, raw, sig))

	parsed, err := Parse(raw)
	require.NoError(t, err)
	require.Equal(t, sampleManifest(), parsed)

	changed := append([]byte(nil), raw...)
	changed[len(changed)-2] = ' '
	require.False(t, Verify(public, changed, sig), "the signature covers the bytes as stored")
	require.False(t, Verify(public, raw, ed25519.Sign(private, raw)), "a signature without the format prefix is not a manifest signature")
	other, _, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	require.False(t, Verify(other, raw, sig))
	require.False(t, Verify(public, raw, sig[:10]))
}

func TestParseRefusesAnythingButOneManifestOfThisFormat(t *testing.T) {
	raw, err := Encode(sampleManifest())
	require.NoError(t, err)
	for name, body := range map[string]string{
		"empty":    "",
		"not json": "manifest",
		"unknown":  strings.Replace(string(raw), `"format"`, `"extra": 1, "format"`, 1),
		"trailing": string(raw) + "{}",
		"format":   strings.Replace(string(raw), Format, "hexlm-manifest-0", 1),
		"too long": strings.Replace(string(raw), `"windows"`, `"`+strings.Repeat("w", MaxManifestBytes)+`"`, 1),
	} {
		_, err := Parse([]byte(body))
		require.ErrorIs(t, err, ErrMalformed, name)
	}
}

func TestEveryFieldIsChecked(t *testing.T) {
	cases := map[string]func(*Manifest){
		"software_id":      func(m *Manifest) { m.SoftwareID = " " },
		"version_id":       func(m *Manifest) { m.VersionID = "" },
		"version_number":   func(m *Manifest) { m.VersionNumber = "" },
		"version_code":     func(m *Manifest) { m.VersionCode = MaxVersionCode + 1 },
		"platform":         func(m *Manifest) { m.Platform = "" },
		"download_url":     func(m *Manifest) { m.DownloadURL = "javascript:alert(1)" },
		"size_bytes":       func(m *Manifest) { m.SizeBytes = 0 },
		"sha256":           func(m *Manifest) { m.SHA256 = strings.Repeat("AB", 32) },
		"min_version_code": func(m *Manifest) { m.MinVersionCode = 120 },
	}
	for field, change := range cases {
		manifest := sampleManifest()
		change(manifest)
		_, err := Encode(manifest)
		var fieldErr *FieldError
		require.True(t, errors.As(err, &fieldErr), field)
		require.Equal(t, field, fieldErr.Field)
	}
}

func TestDownloadLinksAreCompleteWebAddresses(t *testing.T) {
	for _, link := range []string{"https://cdn.example.com/a.exe", "http://example.com:8080/a?b=c"} {
		require.True(t, ValidURL(link, MaxURLChars), link)
	}
	for _, link := range []string{"", "cdn.example.com/a.exe", "ftp://example.com/a", "https://user:pass@example.com/a", "https://example.com/a b", "data:text/html,x"} {
		require.False(t, ValidURL(link, MaxURLChars), link)
	}
	require.False(t, ValidURL("https://example.com/"+strings.Repeat("a", MaxURLChars), MaxURLChars))
}

func TestKeysAndIDs(t *testing.T) {
	public, _, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	parsed, err := ParsePublicKey(" " + EncodePublicKey(public) + "\n")
	require.NoError(t, err)
	require.Equal(t, public, parsed)
	require.Len(t, Fingerprint(public), 32)
	_, err = ParsePublicKey("c2hvcnQ=")
	require.ErrorIs(t, err, ErrBadKey)

	require.True(t, SameID("vr-8kQm-2xTz", "vr8kQm2xTz"))
	require.False(t, SameID("vr-8kQm-2xTz", "vr-8kQm-2xTy"))
}

func sampleManifestV2() *Manifest {
	return &Manifest{
		Format: FormatV2, SoftwareID: "Hex-4kQm-2xTz", VersionID: "vr-8kQm-2xTz", VersionNumber: "2.0.0",
		VersionCode: 200, Platform: "windows", DownloadURL: "https://cdn.example.com/setup-2.0.0.exe",
		SizeBytes: 2048, SHA256: strings.Repeat("cd", 32), MinVersionCode: 100,
		IssuedAt: 1_700_000_000_000, ExpiresAt: 1_700_086_400_000, MinEpoch: 3,
	}
}

func TestManifestV2RoundTripAndDomainSeparation(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	v1Raw, err := Encode(sampleManifest())
	require.NoError(t, err)
	v2Raw, err := Encode(sampleManifestV2())
	require.NoError(t, err)

	v1Sig := Sign(private, v1Raw)
	v2Sig := Sign(private, v2Raw)
	require.True(t, Verify(public, v1Raw, v1Sig))
	require.True(t, Verify(public, v2Raw, v2Sig))

	parsed, err := Parse(v2Raw)
	require.NoError(t, err)
	require.Equal(t, sampleManifestV2(), parsed)

	// Confirm explicit domain prefix "hexlm-manifest-2\x00" || raw matches Sign/Verify.
	explicitV2 := ed25519.Sign(private, append([]byte(FormatV2+"\x00"), v2Raw...))
	require.True(t, Verify(public, v2Raw, explicitV2))

	// Cross-version signatures must be rejected in both directions.
	require.False(t, Verify(public, v2Raw, SignFor(private, Format, v2Raw)), "v1 prefix signature must not verify a v2 manifest")
	require.False(t, Verify(public, v1Raw, SignFor(private, FormatV2, v1Raw)), "v2 prefix signature must not verify a v1 manifest")
	require.False(t, Verify(public, v2Raw, ed25519.Sign(private, v2Raw)), "bare signature must not verify a v2 manifest")
}

func TestManifestV1AndV2SchemaEnforcement(t *testing.T) {
	// Legacy v1 still permits http:// URLs for backward compatibility.
	v1HTTP := sampleManifest()
	v1HTTP.DownloadURL = "http://cdn.example.com/setup-1.2.0.exe"
	rawV1HTTP, err := Encode(v1HTTP)
	require.NoError(t, err)
	_, err = Parse(rawV1HTTP)
	require.NoError(t, err)

	// Legacy v1 must reject any non-zero v2 metadata fields.
	for field, mutate := range map[string]func(*Manifest){
		"issued_at":  func(m *Manifest) { m.IssuedAt = 1_700_000_000_000 },
		"expires_at": func(m *Manifest) { m.ExpiresAt = 1_700_086_400_000 },
		"min_epoch":  func(m *Manifest) { m.MinEpoch = 1 },
	} {
		m := sampleManifest()
		mutate(m)
		_, err := Encode(m)
		var fieldErr *FieldError
		require.True(t, errors.As(err, &fieldErr), field)
		require.Equal(t, field, fieldErr.Field)
	}

	// v2 enforces HTTPS-only URLs, positive IssuedAt, ExpiresAt > IssuedAt, and MinEpoch >= 0.
	for field, mutate := range map[string]func(*Manifest){
		"download_url": func(m *Manifest) { m.DownloadURL = "http://cdn.example.com/setup-2.0.0.exe" },
		"issued_at":    func(m *Manifest) { m.IssuedAt = 0 },
		"expires_at":   func(m *Manifest) { m.ExpiresAt = m.IssuedAt },
		"min_epoch":    func(m *Manifest) { m.MinEpoch = -1 },
	} {
		m := sampleManifestV2()
		mutate(m)
		_, err := Encode(m)
		var fieldErr *FieldError
		require.True(t, errors.As(err, &fieldErr), field)
		require.Equal(t, field, fieldErr.Field)
	}

	// MinEpoch == 0 is valid on v2 and omitted in JSON.
	mZeroEpoch := sampleManifestV2()
	mZeroEpoch.MinEpoch = 0
	rawZero, err := Encode(mZeroEpoch)
	require.NoError(t, err)
	require.NotContains(t, string(rawZero), "min_epoch")
	parsedZero, err := Parse(rawZero)
	require.NoError(t, err)
	require.Zero(t, parsedZero.MinEpoch)

	// ValidHTTPSURL rejects http://, userinfo, control chars, whitespace, and backslash hosts.
	require.True(t, ValidHTTPSURL("https://cdn.example.com/pkg.exe?v=2", MaxURLChars))
	require.True(t, ValidHTTPSURL("https://[::1]:8443/pkg.exe", MaxURLChars))
	for _, bad := range []string{
		"",
		"http://cdn.example.com/pkg.exe",
		"http://127.0.0.1/pkg.exe",
		"https://user:pass@cdn.example.com/pkg.exe",
		"https://cdn.example.com/pkg.exe\r\nX: 1",
		"https://cdn.example.com/pkg 2.exe",
		"https://cdn.example.com\\evil/pkg.exe",
		"https://:443/pkg.exe",
	} {
		require.False(t, ValidHTTPSURL(bad, MaxURLChars), bad)
	}
}

func TestManifestCheckFreshnessAndEpoch(t *testing.T) {
	v2 := sampleManifestV2()
	now := v2.IssuedAt + 60_000

	require.NoError(t, v2.CheckFreshness(now, 0))
	require.NoError(t, v2.CheckFreshness(now, 3))
	require.ErrorIs(t, v2.CheckFreshness(v2.ExpiresAt, 0), ErrManifestExpired)
	require.ErrorIs(t, v2.CheckFreshness(v2.ExpiresAt+1, 0), ErrManifestExpired)
	require.ErrorIs(t, v2.CheckFreshness(now, 4), ErrManifestEpoch)

	// Forward clock tolerance: exactly 24h ahead passes; 24h + 1ms ahead fails.
	require.NoError(t, v2.CheckFreshness(v2.IssuedAt-MaxIssuedAtSkewMs, 0))
	require.ErrorIs(t, v2.CheckFreshness(v2.IssuedAt-MaxIssuedAtSkewMs-1, 0), ErrManifestExpired)

	// Legacy v1 passes with minEpoch 0, but fails when a positive minEpoch is required.
	v1 := sampleManifest()
	require.NoError(t, v1.CheckFreshness(now, 0))
	require.ErrorIs(t, v1.CheckFreshness(now, 1), ErrManifestEpoch)
}
