/******************************************************************************
 *  File: internal/bootstrap/runtime_dependency_boundary_test.go
 *  Description: Unit tests for runtime_dependency_boundary
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-30
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package bootstrap

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProductionRuntimeDependenciesUseAccessBoundaries(t *testing.T) {
	coreDBReference := regexp.MustCompile(`core\.DB(?:[^A-Za-z0-9_]|$)`)
	globalCacheReference := regexp.MustCompile(`kit\.GlobalCache(?:[^A-Za-z0-9_]|$)`)
	root := filepath.Join("..", "..")
	for _, directory := range []string{"api", "internal", "main.go", "payment"} {
		assertRuntimeDependencyBoundary(t, filepath.Join(root, directory), coreDBReference, globalCacheReference)
	}
}

func assertRuntimeDependencyBoundary(t *testing.T, path string, coreDBReference, globalCacheReference *regexp.Regexp) {
	entries := runtimeDependencyGoFiles(t, path)
	for _, entryPath := range entries {
		if filepath.Base(entryPath) == "service_db.go" || filepath.Base(entryPath) == "cache.go" && strings.Contains(entryPath, "internal\\kit") {
			continue
		}
		source, err := os.ReadFile(entryPath)
		require.NoError(t, err)
		require.False(t, coreDBReference.Match(source), "%s must use core.ActiveDB", entryPath)
		require.False(t, globalCacheReference.Match(source), "%s must use kit.GlobalCacheManager", entryPath)
	}
}

func runtimeDependencyGoFiles(t *testing.T, path string) []string {
	entries := []string{path}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return entries
	}
	entries = nil
	err = filepath.Walk(path, func(entryPath string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if info.IsDir() || !strings.HasSuffix(info.Name(), ".go") || strings.HasSuffix(info.Name(), "_test.go") {
			return nil
		}
		entries = append(entries, entryPath)
		return nil
	})
	require.NoError(t, err)
	return entries
}
