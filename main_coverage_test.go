/******************************************************************************
 *  File: main_coverage_test.go
 *  Description: Supplementary coverage tests for the main entrypoint
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-26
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
	"net/http"
	"testing"
	"time"

	"hexlm/config"

	"github.com/stretchr/testify/require"
)

type coveragePressureListener struct {
	closed bool
	errors chan error
}

func (l *coveragePressureListener) Close() error {
	l.closed = true
	return nil
}

func (l *coveragePressureListener) ServeErrors() <-chan error { return l.errors }

func TestMainHTTPHelpersValidateRedirectAndServerSettings(t *testing.T) {
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.App.PublicBaseURL = "https://example.test/base"
	t.Cleanup(func() { config.ConfigData = oldConfig })

	req, err := http.NewRequest(http.MethodGet, "http://localhost:8080/path?q=1", nil)
	require.NoError(t, err)
	target, err := httpsRedirectTarget(req)
	require.NoError(t, err)
	require.Equal(t, "https://example.test/base/path?q=1", target)

	config.ConfigData.App.PublicBaseURL = "http://example.test"
	_, err = httpsRedirectTarget(req)
	require.Error(t, err)
	config.ConfigData.App.PublicBaseURL = "https://example.test/base?unsafe=1"
	_, err = httpsRedirectTarget(req)
	require.Error(t, err)

	server := newHTTPServer("127.0.0.1:1234", http.NotFoundHandler())
	require.Equal(t, "127.0.0.1:1234", server.Addr)
	require.Equal(t, 5*time.Second, server.ReadHeaderTimeout)
}

func TestMainShutdownApplicationCallsCallbacksAndReturnsErrors(t *testing.T) {
	var calls []string
	shutdownErr := errors.New("server shutdown")
	drainErr := errors.New("heartbeat drain")
	diagnosticsErr := errors.New("diagnostics close")
	shutdown, lifecycle, drain, diagnostics := shutdownApplication(
		func(context.Context) error { calls = append(calls, "lifecycle"); return nil },
		func(context.Context) error { calls = append(calls, "server"); return shutdownErr },
		func(context.Context) error { calls = append(calls, "drain"); return drainErr },
		func() error { calls = append(calls, "diagnostics"); return diagnosticsErr },
		func() { calls = append(calls, "ip-region") },
		func() { calls = append(calls, "database") },
	)
	require.ErrorIs(t, shutdown, shutdownErr)
	require.NoError(t, lifecycle)
	require.ErrorIs(t, drain, drainErr)
	require.ErrorIs(t, diagnostics, diagnosticsErr)
	require.Equal(t, []string{"lifecycle", "server", "drain", "diagnostics", "ip-region", "database"}, calls)

	shutdown, drain, diagnostics = shutdownServerAndHeartbeatPersistence(
		func(context.Context) error { return shutdownErr },
		func(context.Context) error { return drainErr },
		func() error { return diagnosticsErr },
		func() {},
	)
	require.ErrorIs(t, shutdown, shutdownErr)
	require.ErrorIs(t, drain, drainErr)
	require.ErrorIs(t, diagnostics, diagnosticsErr)
}

func TestMainPressureDiagnosticsHelpersHandleDisabledAndListenerErrors(t *testing.T) {
	listener := &coveragePressureListener{errors: make(chan error)}
	started, err := startPrivatePressureDiagnostics(false, func() (privatePressureListener, error) {
		t.Fatal("disabled diagnostics must not start")
		return nil, nil
	})
	require.NoError(t, err)
	require.Nil(t, started)

	started, err = startPrivatePressureDiagnostics(true, func() (privatePressureListener, error) { return listener, nil })
	require.NoError(t, err)
	require.Same(t, listener, started)
	require.NoError(t, closePrivatePressureListener(nil))
	require.NoError(t, closePrivatePressureListener(listener))
	require.True(t, listener.closed)

	watchListener := &coveragePressureListener{errors: make(chan error, 1)}
	watchListener.errors <- errors.New("listener failed")
	done := make(chan struct{})
	watchPrivatePressureListener("coverage", watchListener, func(err error) {
		require.EqualError(t, err, "listener failed")
		close(done)
	})
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("listener failure callback was not invoked")
	}
}
