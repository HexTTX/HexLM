package main

import (
	"io/fs"
	"path"
	"strings"
	"testing"
)

func TestEmbeddedFrontendIncludesUnderscoreAssets(t *testing.T) {
	found := false
	err := fs.WalkDir(embeddedFrontend, "frontend/dist/assets", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasPrefix(path.Base(name), "_") {
			return nil
		}
		found = true
		t.Logf("found embedded underscore asset: %s", name)
		return fs.SkipAll
	})
	if err != nil {
		t.Fatalf("walk embedded frontend assets: %v", err)
	}
	if !found {
		t.Fatal("expected embedded frontend to include Vite underscore-prefixed assets")
	}
}
