/******************************************************************************
 *  File: main_test.go
 *  Description: Unit tests for main module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-23
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package main

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"strings"
	"testing"

	"hexlm/config"
	"hexlm/internal/bootstrap"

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

func TestShutdownServerAndHeartbeatPersistenceContinuesDrainAndCloseOnShutdownError(t *testing.T) {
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
	require.Equal(t, 1, drainCalls)
	require.Equal(t, 1, closeCalls)
}

func TestShutdownApplicationStopsAndWaitsLifecyclesBeforeDependentCleanup(t *testing.T) {
	serverShutdownFailure := errors.New("server shutdown failed")
	var calls []string
	registry := bootstrap.NewAppLifecycleRegistry()
	registry.Register(&recordingLifecycle{name: "scheduler", calls: &calls})
	redirectServer := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(redirectServer.Close)
	registry.Register(bootstrap.NewHTTPServerLifecycle("https_redirect_server", redirectServer.Config))

	shutdownErr, lifecycleErr, drainErr, diagnosticsErr := shutdownApplication(
		registry.StopAndWait,
		func(context.Context) error {
			calls = append(calls, "server.shutdown")
			return serverShutdownFailure
		},
		func(context.Context) error {
			calls = append(calls, "heartbeat.drain")
			return nil
		},
		func() error {
			calls = append(calls, "diagnostics.close")
			return nil
		},
		func() {
			calls = append(calls, "ip-region.close")
		},
		func() {
			calls = append(calls, "database.close")
		},
	)

	require.ErrorIs(t, shutdownErr, serverShutdownFailure)
	require.NoError(t, lifecycleErr)
	require.NoError(t, drainErr)
	require.NoError(t, diagnosticsErr)
	require.Equal(t, []string{
		"scheduler.stop",
		"scheduler.wait",
		"server.shutdown",
		"heartbeat.drain",
		"diagnostics.close",
		"ip-region.close",
		"database.close",
	}, calls)
	_, err := redirectServer.Client().Get(redirectServer.URL)
	require.Error(t, err, "redirect server must be stopped by the lifecycle registry")
}

func TestShutdownTriggerReturnsListenerFailure(t *testing.T) {
	listenerFailure := errors.New("listener failed")
	signals := make(chan os.Signal)
	listenerErrors := make(chan error, 1)
	listenerErrors <- listenerFailure

	shutdownSignal, err := shutdownTrigger(signals, listenerErrors)

	require.Nil(t, shutdownSignal)
	require.ErrorIs(t, err, listenerFailure)
}

func TestReportListenerFailureIgnoresExpectedShutdown(t *testing.T) {
	failures := make(chan error, 1)

	reportListenerFailure(failures, "HTTP", http.ErrServerClosed)

	select {
	case err := <-failures:
		t.Fatalf("unexpected listener failure: %v", err)
	default:
	}
}

func TestResolveServerPort(t *testing.T) {
	tests := []struct {
		name       string
		configPort int
		flagPort   string
		explicit   bool
		want       int
		wantErr    bool
	}{
		{name: "uses config when flag omitted", configPort: 19090, flagPort: "8080", want: 19090},
		{name: "explicit default overrides config", configPort: 19090, flagPort: "8080", explicit: true, want: 8080},
		{name: "accepts valid override", configPort: 8080, flagPort: "65535", explicit: true, want: 65535},
		{name: "rejects non numeric", configPort: 8080, flagPort: "abc", explicit: true, wantErr: true},
		{name: "rejects numeric prefix", configPort: 8080, flagPort: "8080x", explicit: true, wantErr: true},
		{name: "rejects zero", configPort: 8080, flagPort: "0", explicit: true, wantErr: true},
		{name: "rejects negative", configPort: 8080, flagPort: "-1", explicit: true, wantErr: true},
		{name: "rejects above maximum", configPort: 8080, flagPort: "65536", explicit: true, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := resolveServerPort(tt.configPort, tt.flagPort, tt.explicit)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

type recordingLifecycle struct {
	name  string
	calls *[]string
}

func (l *recordingLifecycle) Name() string { return l.name }
func (l *recordingLifecycle) Start()       {}
func (l *recordingLifecycle) Stop()        { *l.calls = append(*l.calls, l.name+".stop") }
func (l *recordingLifecycle) Wait(context.Context) error {
	*l.calls = append(*l.calls, l.name+".wait")
	return nil
}
