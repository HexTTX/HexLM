package main

import (
	"context"
	"errors"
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

func TestShutdownServerAndHeartbeatPersistenceUsesFreshDrainContext(t *testing.T) {
	var serverContext context.Context
	var calls []string

	shutdownErr, drainErr, pprofCloseErr := shutdownServerAndHeartbeatPersistence(
		func(ctx context.Context) error {
			serverContext = ctx
			calls = append(calls, "shutdown")
			return nil
		},
		func(ctx context.Context) error {
			calls = append(calls, "drain")
			require.NotSame(t, serverContext, ctx)
			require.ErrorIs(t, serverContext.Err(), context.Canceled)
			require.NoError(t, ctx.Err())
			return context.DeadlineExceeded
		},
		func() error {
			calls = append(calls, "pprof")
			return nil
		},
		func() {
			calls = append(calls, "close")
		},
	)

	require.NoError(t, shutdownErr)
	require.ErrorIs(t, drainErr, context.DeadlineExceeded)
	require.NoError(t, pprofCloseErr)
	require.Equal(t, []string{"shutdown", "drain", "pprof", "close"}, calls)
}

func TestShutdownServerAndHeartbeatPersistenceSkipsDrainAndCloseOnShutdownError(t *testing.T) {
	shutdownFailure := errors.New("server shutdown failed")
	drainCalls := 0
	closeCalls := 0

	shutdownErr, drainErr, pprofCloseErr := shutdownServerAndHeartbeatPersistence(
		func(context.Context) error {
			return shutdownFailure
		},
		func(context.Context) error {
			drainCalls++
			return nil
		},
		func() error {
			return nil
		},
		func() {
			closeCalls++
		},
	)

	require.ErrorIs(t, shutdownErr, shutdownFailure)
	require.NoError(t, drainErr)
	require.NoError(t, pprofCloseErr)
	require.Zero(t, drainCalls)
	require.Zero(t, closeCalls)
}
