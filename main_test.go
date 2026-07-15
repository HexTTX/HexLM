package main

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path"
	"strings"
	"testing"

	"hexlm/config"

	"github.com/stretchr/testify/require"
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

func TestHTTPSRedirectTargetUsesConfiguredPublicBaseURL(t *testing.T) {
	oldConfig := config.ConfigData
	t.Cleanup(func() { config.ConfigData = oldConfig })
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.App.PublicBaseURL = "https://app.example.com"

	req := httptest.NewRequest(http.MethodGet, "http://evil.example/login?next=home", nil)
	req.Host = "evil.example"
	target, err := httpsRedirectTarget(req)

	require.NoError(t, err)
	require.Equal(t, "https://app.example.com/login?next=home", target)
}

func TestHTTPSRedirectTargetRejectsMissingOrInsecurePublicBaseURL(t *testing.T) {
	oldConfig := config.ConfigData
	t.Cleanup(func() { config.ConfigData = oldConfig })
	req := httptest.NewRequest(http.MethodGet, "http://example.com/login", nil)

	for _, baseURL := range []string{"", "http://app.example.com", "https://"} {
		config.ConfigData = config.DefaultConfig()
		config.ConfigData.App.PublicBaseURL = baseURL
		_, err := httpsRedirectTarget(req)
		require.Error(t, err, baseURL)
	}
}
