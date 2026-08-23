/******************************************************************************
 *  File: config/release_config_boundary_test.go
 *  Description: Unit tests for release_config_boundary module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package config

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func TestLocalRuntimeConfigIsNotTracked(t *testing.T) {
	repoRoot := repositoryRoot(t)

	cmd := exec.Command("git", "-C", repoRoot, "ls-files", "--error-unmatch", "config.yaml")
	output, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("config.yaml must not be tracked by git, got ls-files output: %s", strings.TrimSpace(string(output)))
	}

	gitignore, err := os.ReadFile(filepath.Join(repoRoot, ".gitignore"))
	if err != nil {
		t.Fatalf("read .gitignore: %v", err)
	}
	if !strings.Contains(string(gitignore), "config.yaml") {
		t.Fatal(".gitignore must continue to ignore config.yaml")
	}
}

func TestExampleConfigUsesPlaceholdersForSensitiveFields(t *testing.T) {
	repoRoot := repositoryRoot(t)

	source, err := os.ReadFile(filepath.Join(repoRoot, "deploy", "config", "config.example.yaml"))
	if err != nil {
		t.Fatalf("read deploy/config/config.example.yaml: %v", err)
	}
	content := string(source)

	secretPatterns := map[string]*regexp.Regexp{
		"jwt secret":     regexp.MustCompile(`(?m)^\s*secret:\s*['"]?[^'"\s#]+['"]?\s*$`),
		"admin password": regexp.MustCompile(`(?m)^\s*password:\s*['"]?[^'"\s#]+['"]?\s*$`),
		"admin email":    regexp.MustCompile(`(?m)^\s*email:\s*['"]?[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}['"]?\s*$`),
	}
	for name, pattern := range secretPatterns {
		if pattern.MatchString(content) {
			t.Fatalf("deploy/config/config.example.yaml must leave %s as an empty placeholder", name)
		}
	}

	if regexp.MustCompile(`(?i)(secret|password|token|key):\s*(change-me|changeme|example|password[0-9]*|admin[0-9]+)\b`).MatchString(content) {
		t.Fatal("deploy/config/config.example.yaml must not use weak placeholder secret values")
	}
}

func repositoryRoot(t *testing.T) string {
	t.Helper()

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve caller path")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), ".."))
}
