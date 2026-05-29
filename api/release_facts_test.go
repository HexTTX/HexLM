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

	frontendPackage := struct {
		Version string `json:"version"`
	}{}
	readReleaseJSON(t, filepath.Join(root, "frontend", "package.json"), &frontendPackage)

	var changelogs []releaseChangelogEntry
	readReleaseJSON(t, filepath.Join(root, "assets", "changelogs.json"), &changelogs)
	if len(changelogs) == 0 {
		t.Fatal("assets/changelogs.json must contain at least one release")
	}

	latest := changelogs[0]
	if latest.Version != Version {
		t.Fatalf("latest changelog version = %q, want api Version %q", latest.Version, Version)
	}
	if latest.Date != BuildDate {
		t.Fatalf("latest changelog date = %q, want api BuildDate %q", latest.Date, BuildDate)
	}
	if frontendPackage.Version != Version {
		t.Fatalf("frontend package version = %q, want api Version %q", frontendPackage.Version, Version)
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

	changelogMarkdown := readReleaseText(t, filepath.Join(root, "docs", "CHANGELOG.md"))
	expectedHeading := "## v" + Version + " - " + BuildDate + " - latest"
	if !strings.Contains(changelogMarkdown, expectedHeading) {
		t.Fatalf("docs/CHANGELOG.md must contain top latest heading %q", expectedHeading)
	}
	if matches := regexp.MustCompile(`(?m)^## v[^\n]+ - latest$`).FindAllString(changelogMarkdown, -1); len(matches) != 1 {
		t.Fatalf("docs/CHANGELOG.md must contain exactly one latest heading, got %d: %v", len(matches), matches)
	}

	assetsReadme := readReleaseText(t, filepath.Join(root, "assets", "README.md"))
	if !strings.Contains(assetsReadme, "deploy/deploy.sh") {
		t.Fatal("assets/README.md must reference deploy/deploy.sh")
	}
	if strings.Contains(assetsReadme, "`deploy.sh`") {
		t.Fatal("assets/README.md must not reference root deploy.sh")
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
