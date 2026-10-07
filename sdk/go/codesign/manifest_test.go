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
