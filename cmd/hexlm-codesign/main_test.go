package main

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/codesign"
	"github.com/stretchr/testify/require"
)

func runTool(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := run(args, &out)
	return out.String(), err
}

func field(t *testing.T, output, name string) string {
	t.Helper()
	for _, line := range strings.Split(output, "\n") {
		if value, ok := strings.CutPrefix(line, name+":"); ok {
			return strings.TrimSpace(value)
		}
	}
	t.Fatalf("no %s in %q", name, output)
	return ""
}

func TestKeygenSignAndVerify(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "codesign.key")
	out, err := runTool(t, "keygen", "-out", key)
	require.NoError(t, err)
	public := field(t, out, "public key")
	info, err := os.Stat(key)
	require.NoError(t, err)
	if os.PathSeparator == '/' {
		require.Equal(t, os.FileMode(0o600), info.Mode().Perm(), "the private key is readable by its owner only")
	}
	_, err = runTool(t, "keygen", "-out", key)
	require.Error(t, err, "an existing key is never overwritten")

	again, err := runTool(t, "pubkey", "-key", key)
	require.NoError(t, err)
	require.Equal(t, public, field(t, again, "public key"))

	pkg := filepath.Join(dir, "setup.exe")
	require.NoError(t, os.WriteFile(pkg, []byte("installer bytes"), 0o600))
	base := filepath.Join(dir, "manifest")
	_, err = runTool(t, "sign", "-key", key, "-software", "Hex-4kQm-2xTz", "-version", "vr-8kQm-2xTz", "-number", "1.2.0",
		"-code", "120", "-platform", "windows", "-url", "https://cdn.example.com/setup.exe", "-package", pkg, "-out", base)
	require.NoError(t, err)

	out, err = runTool(t, "verify", "-pub", public, "-manifest", base+".json", "-sig", base+".sig", "-package", pkg)
	require.NoError(t, err)
	require.Contains(t, out, "vr-8kQm-2xTz 1.2.0 (code 120, windows, 15 bytes)")

	require.NoError(t, os.WriteFile(pkg, []byte("another build"), 0o600))
	_, err = runTool(t, "verify", "-pub", public, "-manifest", base+".json", "-sig", base+".sig", "-package", pkg)
	require.ErrorContains(t, err, "not the one the manifest describes")

	other := filepath.Join(dir, "other.key")
	out, err = runTool(t, "keygen", "-out", other)
	require.NoError(t, err)
	_, err = runTool(t, "verify", "-pub", field(t, out, "public key"), "-manifest", base+".json", "-sig", base+".sig")
	require.ErrorContains(t, err, "does not verify")
}

func TestSignNamesTheFlagThatIsWrong(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "codesign.key")
	_, err := runTool(t, "keygen", "-out", key)
	require.NoError(t, err)
	pkg := filepath.Join(dir, "setup.exe")
	require.NoError(t, os.WriteFile(pkg, []byte("installer bytes"), 0o600))
	_, err = runTool(t, "sign", "-key", key, "-software", "Hex-4kQm-2xTz", "-version", "vr-8kQm-2xTz", "-number", "1.2.0",
		"-code", "120", "-platform", "windows", "-url", "cdn.example.com/setup.exe", "-package", pkg, "-out", filepath.Join(dir, "m"))
	require.ErrorContains(t, err, "-url")
	_, err = runTool(t, "sign", "-key", key, "-software", "Hex-4kQm-2xTz", "-number", "1.2.0", "-code", "120",
		"-platform", "windows", "-url", "https://cdn.example.com/setup.exe", "-package", pkg, "-out", filepath.Join(dir, "m"))
	require.ErrorContains(t, err, "-version")
	_, err = runTool(t, "unknown")
	require.ErrorContains(t, err, "usage")
}

func TestSignAndVerifyManifestV2(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "codesign.key")
	out, err := runTool(t, "keygen", "-out", key)
	require.NoError(t, err)
	public := field(t, out, "public key")

	pkg := filepath.Join(dir, "setup.exe")
	require.NoError(t, os.WriteFile(pkg, []byte("v2 installer bytes"), 0o600))

	// Sign with -manifest-v2 (default 720h expiry).
	baseDefault := filepath.Join(dir, "m-v2-default")
	_, err = runTool(t, "sign", "-key", key, "-software", "Hex-4kQm-2xTz", "-version", "vr-8kQm-2xTz",
		"-number", "2.0.0", "-code", "200", "-platform", "windows",
		"-url", "https://cdn.example.com/setup-2.0.0.exe", "-package", pkg,
		"-manifest-v2", "-out", baseDefault)
	require.NoError(t, err)

	rawDefault, err := os.ReadFile(baseDefault + ".json")
	require.NoError(t, err)
	parsedDefault, err := codesign.Parse(rawDefault)
	require.NoError(t, err)
	require.Equal(t, codesign.FormatV2, parsedDefault.Format)
	require.Equal(t, int64(0), parsedDefault.MinEpoch)
	require.Equal(t, int64((720 * time.Hour).Milliseconds()), parsedDefault.ExpiresAt-parsedDefault.IssuedAt)

	_, err = runTool(t, "verify", "-pub", public, "-manifest", baseDefault+".json", "-sig", baseDefault+".sig", "-package", pkg)
	require.NoError(t, err)

	// Sign with -format v2, custom -expires-in and -min-epoch.
	baseCustom := filepath.Join(dir, "m-v2-custom")
	_, err = runTool(t, "sign", "-key", key, "-software", "Hex-4kQm-2xTz", "-version", "vr-8kQm-2xTz",
		"-number", "2.1.0", "-code", "210", "-platform", "windows",
		"-url", "https://cdn.example.com/setup-2.1.0.exe", "-package", pkg,
		"-format", "v2", "-expires-in", "48h", "-min-epoch", "7", "-out", baseCustom)
	require.NoError(t, err)

	rawCustom, err := os.ReadFile(baseCustom + ".json")
	require.NoError(t, err)
	parsedCustom, err := codesign.Parse(rawCustom)
	require.NoError(t, err)
	require.Equal(t, codesign.FormatV2, parsedCustom.Format)
	require.Equal(t, int64(7), parsedCustom.MinEpoch)
	require.Equal(t, int64((48 * time.Hour).Milliseconds()), parsedCustom.ExpiresAt-parsedCustom.IssuedAt)

	_, err = runTool(t, "verify", "-pub", public, "-manifest", baseCustom+".json", "-sig", baseCustom+".sig", "-min-epoch", "7")
	require.NoError(t, err)
	_, err = runTool(t, "verify", "-pub", public, "-manifest", baseCustom+".json", "-sig", baseCustom+".sig", "-min-epoch", "8")
	require.ErrorIs(t, err, codesign.ErrManifestEpoch)

	// v2 sign must reject http:// download URL.
	_, err = runTool(t, "sign", "-key", key, "-software", "Hex-4kQm-2xTz", "-version", "vr-8kQm-2xTz",
		"-number", "2.1.0", "-code", "210", "-platform", "windows",
		"-url", "http://cdn.example.com/setup-2.1.0.exe", "-package", pkg,
		"-manifest-v2", "-out", filepath.Join(dir, "m-http"))
	require.ErrorContains(t, err, "-url")

	// v2-only flags rejected on v1, and conflicting format flags rejected.
	_, err = runTool(t, "sign", "-key", key, "-software", "Hex-4kQm-2xTz", "-version", "vr-8kQm-2xTz",
		"-number", "1.2.0", "-code", "120", "-platform", "windows",
		"-url", "https://cdn.example.com/setup.exe", "-package", pkg,
		"-min-epoch", "2", "-out", filepath.Join(dir, "m-v1-epoch"))
	require.ErrorContains(t, err, "-manifest-v2")

	_, err = runTool(t, "sign", "-key", key, "-software", "Hex-4kQm-2xTz", "-version", "vr-8kQm-2xTz",
		"-number", "1.2.0", "-code", "120", "-platform", "windows",
		"-url", "https://cdn.example.com/setup.exe", "-package", pkg,
		"-manifest-v2", "-format", "v1", "-out", filepath.Join(dir, "m-conflict"))
	require.ErrorContains(t, err, "cannot be combined")

	// verify must reject an expired v2 manifest.
	private, err := readPrivateKey(key)
	require.NoError(t, err)
	now := time.Now().UTC()
	expiredRaw, err := codesign.Encode(&codesign.Manifest{
		Format: codesign.FormatV2, SoftwareID: "Hex-4kQm-2xTz", VersionID: "vr-8kQm-2xTz",
		VersionNumber: "2.2.0", VersionCode: 220, Platform: "windows",
		DownloadURL: "https://cdn.example.com/setup-2.2.0.exe", SizeBytes: 18,
		SHA256: parsedCustom.SHA256, IssuedAt: now.Add(-2 * time.Hour).UnixMilli(),
		ExpiresAt: now.Add(-time.Second).UnixMilli(), MinEpoch: 7,
	})
	require.NoError(t, err)
	expiredBase := filepath.Join(dir, "m-expired")
	require.NoError(t, os.WriteFile(expiredBase+".json", expiredRaw, 0o600))
	require.NoError(t, os.WriteFile(expiredBase+".sig",
		[]byte(base64.StdEncoding.EncodeToString(codesign.Sign(private, expiredRaw))+"\n"), 0o600))
	_, err = runTool(t, "verify", "-pub", public, "-manifest", expiredBase+".json", "-sig", expiredBase+".sig")
	require.ErrorIs(t, err, codesign.ErrManifestExpired)
}
