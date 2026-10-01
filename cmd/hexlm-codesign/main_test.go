package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
