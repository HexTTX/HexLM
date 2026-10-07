package api

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// The guide's Go example is what owners copy first; it must keep compiling against the SDK it
// names, so a change to the SDK's API that breaks the example fails here. It builds offline from
// the module cache the server's own build already filled.
func TestGuideGoExampleBuildsAgainstTheSDK(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a program")
	}
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go is not on PATH")
	}
	example := ""
	for _, e := range guideExamples {
		if e.id == "go" {
			example = e.code
		}
	}
	require.NotEmpty(t, example)

	sdk, err := filepath.Abs(filepath.Join(releaseFactsRepoRoot(t), "sdk", "go"))
	require.NoError(t, err)
	goSum, err := os.ReadFile(filepath.Join(sdk, "go.sum"))
	require.NoError(t, err)
	dir := t.TempDir()
	module := strings.Join([]string{
		"module guideexample",
		"",
		"go 1.26",
		"",
		"require github.com/HexTTX/HexLM/sdk/go v0.0.0",
		"",
		"replace github.com/HexTTX/HexLM/sdk/go => " + filepath.ToSlash(sdk),
		"",
	}, "\n")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte(module), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.sum"), goSum, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.go"), []byte(example), 0o600))

	build := exec.Command(goTool, "build", "-mod=mod", "-o", os.DevNull, ".")
	build.Dir = dir
	build.Env = append(os.Environ(), "GOPROXY=off", "GOFLAGS=", "GOWORK=off")
	out, err := build.CombinedOutput()
	require.NoError(t, err, "the guide's Go example does not build:\n%s", out)
}
