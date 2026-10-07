/******************************************************************************
 *  File: api/release_facts_test.go
 *  Description: Unit tests for release_facts module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-30
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

type releaseChangelogEntry struct {
	Version string `json:"version"`
	Date    string `json:"date"`
	Tag     string `json:"tag"`
}

func TestReleaseFactsStayInSync(t *testing.T) {
	root := releaseFactsRepoRoot(t)
	frontendVersion, changelogs := readReleaseFacts(t, root)
	assertLatestReleaseFacts(t, frontendVersion, changelogs)
	assertReleaseChangelog(t, root)
	assertOpenSpecReleaseAnchor(t, root)
	assertAssetsReleaseReadme(t, root)
	assertConfigExampleVersion(t, root)
}

func readReleaseFacts(t *testing.T, root string) (string, []releaseChangelogEntry) {
	t.Helper()
	frontendPackage := struct {
		Version string `json:"version"`
	}{}
	readReleaseJSON(t, filepath.Join(root, "frontend", "package.json"), &frontendPackage)
	var changelogs []releaseChangelogEntry
	readReleaseJSON(t, filepath.Join(root, "assets", "changelogs.json"), &changelogs)
	if len(changelogs) == 0 {
		t.Fatal("assets/changelogs.json must contain at least one release")
	}
	return frontendPackage.Version, changelogs
}

func assertLatestReleaseFacts(t *testing.T, frontendVersion string, changelogs []releaseChangelogEntry) {
	t.Helper()
	latest := changelogs[0]
	if latest.Version != Version {
		t.Fatalf("latest changelog version = %q, want api Version %q", latest.Version, Version)
	}
	if latest.Date != BuildDate {
		t.Fatalf("latest changelog date = %q, want api BuildDate %q", latest.Date, BuildDate)
	}
	if frontendVersion != Version {
		t.Fatalf("frontend package version = %q, want api Version %q", frontendVersion, Version)
	}
	if latest.Tag != "latest" {
		t.Fatalf("first changelog tag = %q, want latest", latest.Tag)
	}

	latestCount := 0
	for _, entry := range changelogs {
		if entry.Tag == "latest" {
			latestCount++
		}
	}
	if latestCount != 1 {
		t.Fatalf("changelogs must contain exactly one latest tag, got %d", latestCount)
	}

}

func assertConfigExampleVersion(t *testing.T, root string) {
	t.Helper()
	configExample := readReleaseText(t, filepath.Join(root, "deploy", "config", "config.example.yaml"))
	versionField := regexp.MustCompile(`(?m)^    version: ([0-9]+\.[0-9]+\.[0-9]+)$`).FindStringSubmatch(configExample)
	if len(versionField) < 2 {
		t.Fatal("deploy/config/config.example.yaml must contain app.version field (4-space indent): `    version: X.Y.Z`")
	}
	if versionField[1] != Version {
		t.Fatalf("deploy/config/config.example.yaml app.version = %q, want api Version %q", versionField[1], Version)
	}
}

func assertReleaseChangelog(t *testing.T, root string) {
	t.Helper()
	changelogMarkdown := readReleaseText(t, filepath.Join(root, "docs", "CHANGELOG.md"))
	expectedHeading := "## v" + Version + " - " + BuildDate + " - latest"
	if !strings.Contains(changelogMarkdown, expectedHeading) {
		t.Fatalf("docs/CHANGELOG.md must contain top latest heading %q", expectedHeading)
	}
	if matches := regexp.MustCompile(`(?m)^## v[^\n]+ - latest$`).FindAllString(changelogMarkdown, -1); len(matches) != 1 {
		t.Fatalf("docs/CHANGELOG.md must contain exactly one latest heading, got %d: %v", len(matches), matches)
	}

}

func assertOpenSpecReleaseAnchor(t *testing.T, root string) {
	t.Helper()
	if agentsMD, ok := readOptionalReleaseText(t, filepath.Join(root, "OpenSpec", "AGENTS.md")); ok {
		anchorVersion := regexp.MustCompile(`(?m)^- version: ` + "`" + `([^` + "`" + `]+)` + "`" + `$`).FindStringSubmatch(agentsMD)
		if len(anchorVersion) < 2 {
			t.Fatal("OpenSpec/AGENTS.md must contain anchor version field: `- version: `X.Y.Z``")
		}
		if anchorVersion[1] != Version {
			t.Fatalf("OpenSpec/AGENTS.md anchor version = %q, want api Version %q", anchorVersion[1], Version)
		}

		anchorDate := regexp.MustCompile(`(?m)^- date: ` + "`" + `([^` + "`" + `]+)` + "`" + `$`).FindStringSubmatch(agentsMD)
		if len(anchorDate) < 2 {
			t.Fatal("OpenSpec/AGENTS.md must contain anchor date field: `- date: `YYYY-MM-DD``")
		}
		if anchorDate[1] != BuildDate {
			t.Fatalf("OpenSpec/AGENTS.md anchor date = %q, want api BuildDate %q", anchorDate[1], BuildDate)
		}
	} else {
		t.Log("OpenSpec/AGENTS.md not present; skipping local release anchor check")
	}
}

func assertAssetsReleaseReadme(t *testing.T, root string) {
	t.Helper()
	assetsReadme := readReleaseText(t, filepath.Join(root, "assets", "README.md"))
	if !strings.Contains(assetsReadme, "deploy/deploy.sh") {
		t.Fatal("assets/README.md must reference deploy/deploy.sh")
	}
	if strings.Contains(assetsReadme, "`deploy.sh`") {
		t.Fatal("assets/README.md must not reference root deploy.sh")
	}
}

func TestReleasePreflightRunsFrontendTestsSerially(t *testing.T) {
	root := releaseFactsRepoRoot(t)
	makefile := readReleaseText(t, filepath.Join(root, "Makefile"))
	const frontendTestTarget = "test-frontend:\n\tcd frontend && npm run test -- --run --maxWorkers=1 --no-file-parallelism"

	if !strings.Contains(makefile, frontendTestTarget) {
		t.Fatalf("Makefile test-frontend target must use the stable serial Vitest mode: %q", frontendTestTarget)
	}
}

func TestReadOptionalReleaseTextAllowsMissingFile(t *testing.T) {
	content, ok := readOptionalReleaseText(t, filepath.Join(t.TempDir(), "missing.md"))
	if ok {
		t.Fatal("missing optional release text should return ok=false")
	}
	if content != "" {
		t.Fatalf("missing optional release text content = %q, want empty", content)
	}
}

// The four SDKs ship under one version (hexlm-sdk-<language>-<version>.zip); a bump that
// misses one declaration would publish archives whose contents disagree with their names.
func TestSDKVersionsAgree(t *testing.T) {
	root := releaseFactsRepoRoot(t)
	sources := []struct{ path, pattern string }{
		{"sdk/go/hexlm/config.go", `(?m)^const Version = "([^"]+)"$`},
		{"sdk/cpp/src/session/client.h", `kSdkVersion = "([^"]+)";`},
		{"sdk/cpp/CMakeLists.txt", `(?m)^project\(hexlm_sdk VERSION (\S+) `},
		{"sdk/csharp/src/HexLM.Sdk/HexLM.Sdk.csproj", `<Version>([^<]+)</Version>`},
		{"sdk/python/src/hexlm/__init__.py", `(?m)^__version__ = "([^"]+)"$`},
	}
	want := ""
	for _, source := range sources {
		text := readReleaseText(t, filepath.Join(root, filepath.FromSlash(source.path)))
		match := regexp.MustCompile(source.pattern).FindStringSubmatch(text)
		if match == nil {
			t.Fatalf("%s declares no SDK version", source.path)
		}
		if want == "" {
			want = match[1]
		} else if match[1] != want {
			t.Errorf("%s declares SDK version %s, want %s like sdk/go", source.path, match[1], want)
		}
	}
}

func releaseFactsRepoRoot(t *testing.T) string {
	t.Helper()

	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("get working directory: %v", err)
	}

	if filepath.Base(wd) == "api" {
		return filepath.Dir(wd)
	}
	return wd
}

func readReleaseJSON(t *testing.T, path string, target any) {
	t.Helper()

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if err := json.Unmarshal(content, target); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
}

func readReleaseText(t *testing.T, path string) string {
	t.Helper()

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return strings.ReplaceAll(string(content), "\r\n", "\n")
}

func readOptionalReleaseText(t *testing.T, path string) (string, bool) {
	t.Helper()

	content, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", false
		}
		t.Fatalf("read %s: %v", path, err)
	}
	return strings.ReplaceAll(string(content), "\r\n", "\n"), true
}
