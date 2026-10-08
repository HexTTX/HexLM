/******************************************************************************
 *  File: internal/pressuretest/diagnostics_test.go
 *  Description: Unit tests for diagnostics module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-18
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package pressuretest

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/internal/kit"

	"github.com/stretchr/testify/require"
)

func TestDiagnosticsServerUsesLoopbackAndRequiresItsDedicatedToken(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	snapshotCalls := 0
	server, err := startDiagnosticsServer("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", diagnosticsServerDependencies{
		listen: func(network, address string) (net.Listener, error) {
			require.Equal(t, "tcp", network)
			require.Equal(t, diagnosticsLoopbackAddress, address)
			return listener, nil
		},
		snapshot: func() (RuntimeDiagnosticsSnapshot, error) {
			snapshotCalls++
			return RuntimeDiagnosticsSnapshot{
				Database:             core.DatabaseRuntimeStats{Available: true, OpenConnections: 1},
				SQLiteWriteAdmission: kit.SQLiteWriteAdmissionStats{Operations: map[string]kit.SQLiteWriteAdmissionOperationStats{}},
			}, nil
		},
	})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, server.Close()) })
	require.Equal(t, diagnosticsReadTimeout, server.server.ReadTimeout)
	require.Equal(t, diagnosticsReadHeaderTimeout, server.server.ReadHeaderTimeout)
	require.Equal(t, diagnosticsWriteTimeout, server.server.WriteTimeout)
	require.Equal(t, diagnosticsIdleTimeout, server.server.IdleTimeout)

	baseURL := "http://" + listener.Addr().String() + "/snapshot"
	for _, test := range []struct {
		name   string
		method string
		token  string
		status int
	}{
		{name: "missing token", method: http.MethodGet, status: http.StatusUnauthorized},
		{name: "wrong token", method: http.MethodGet, token: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", status: http.StatusUnauthorized},
		{name: "wrong method", method: http.MethodPost, token: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", status: http.StatusMethodNotAllowed},
	} {
		t.Run(test.name, func(t *testing.T) {
			request, err := http.NewRequest(test.method, baseURL, nil)
			require.NoError(t, err)
			if test.token != "" {
				request.Header.Set(diagnosticsTokenHeader, test.token)
			}
			response, err := http.DefaultClient.Do(request)
			require.NoError(t, err)
			require.Equal(t, test.status, response.StatusCode)
			require.NoError(t, response.Body.Close())
		})
	}
	require.Zero(t, snapshotCalls)

	request, err := http.NewRequest(http.MethodGet, baseURL, nil)
	require.NoError(t, err)
	request.Header.Set(diagnosticsTokenHeader, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, response.StatusCode)
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	require.Contains(t, string(body), `"open_connections":1`)
	require.NotContains(t, string(body), request.Header.Get(diagnosticsTokenHeader))
	require.NoError(t, response.Body.Close())
	require.Equal(t, 1, snapshotCalls)
}

func TestDiagnosticsServerClosesDespiteAClientThatNeverSendsARequest(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server, err := startDiagnosticsServer("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", diagnosticsServerDependencies{
		listen:        func(string, string) (net.Listener, error) { return listener, nil },
		shutdownGrace: 100 * time.Millisecond,
	})
	require.NoError(t, err)

	silent, err := net.Dial("tcp", listener.Addr().String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = silent.Close() })
	// Let the server accept it, so Shutdown tracks it as a new connection.
	time.Sleep(50 * time.Millisecond)

	started := time.Now()
	require.NoError(t, server.Close())
	require.Less(t, time.Since(started), 2*time.Second)
	require.NoError(t, silent.SetReadDeadline(time.Now().Add(2*time.Second)))
	_, err = silent.Read(make([]byte, 1))
	require.ErrorIs(t, err, io.EOF, "the server dropped the connection")
}

func TestDiagnosticsServerFailsClosedForInvalidTokenAndListenerFailure(t *testing.T) {
	_, err := startDiagnosticsServer("not-a-256-bit-token", diagnosticsServerDependencies{})
	require.Error(t, err)

	conflict := errors.New("address already in use")
	_, err = startDiagnosticsServer("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", diagnosticsServerDependencies{
		listen: func(string, string) (net.Listener, error) { return nil, conflict },
	})
	require.ErrorIs(t, err, conflict)
}

func TestDiagnosticsServerReportsUnexpectedServeFailure(t *testing.T) {
	serveFailure := errors.New("listener accept failed")
	server, err := startDiagnosticsServer("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", diagnosticsServerDependencies{
		listen: func(string, string) (net.Listener, error) {
			return failingDiagnosticsListener{err: serveFailure}, nil
		},
	})
	require.NoError(t, err)

	select {
	case err, ok := <-server.ServeErrors():
		require.True(t, ok)
		require.ErrorIs(t, err, serveFailure)
	case <-time.After(time.Second):
		t.Fatal("diagnostics serve failure was not reported")
	}
}

func TestDiagnosticsServerRejectsSnapshotFailureWithoutReturningPartialData(t *testing.T) {
	server := &diagnosticsServer{
		token: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		dependencies: normalizeDiagnosticsServerDependencies(diagnosticsServerDependencies{
			snapshot: func() (RuntimeDiagnosticsSnapshot, error) {
				return RuntimeDiagnosticsSnapshot{Database: core.DatabaseRuntimeStats{Available: true}}, errors.New("snapshot failed")
			},
		}),
	}

	request := httptest.NewRequest(http.MethodGet, "/snapshot", nil)
	request.Header.Set(diagnosticsTokenHeader, server.token)
	response := httptest.NewRecorder()
	server.snapshot(response, request)

	require.Equal(t, http.StatusInternalServerError, response.Code)
	require.NotContains(t, response.Body.String(), `"available":true`)
}

func TestRuntimeDiagnosticsSnapshotHandlerDoesNotNeedAnHTTPRequestContext(t *testing.T) {
	server := &diagnosticsServer{
		token: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		dependencies: normalizeDiagnosticsServerDependencies(diagnosticsServerDependencies{
			snapshot: func() (RuntimeDiagnosticsSnapshot, error) {
				return RuntimeDiagnosticsSnapshot{}, nil
			},
		}),
	}

	request := httptest.NewRequest(http.MethodGet, "/snapshot", nil)
	request.Header.Set(diagnosticsTokenHeader, server.token)
	response := httptest.NewRecorder()
	server.snapshot(response, request)

	require.Equal(t, http.StatusOK, response.Code)
}

type failingDiagnosticsListener struct {
	err error
}

func (listener failingDiagnosticsListener) Accept() (net.Conn, error) {
	return nil, listener.err
}

func (failingDiagnosticsListener) Close() error {
	return nil
}

func (failingDiagnosticsListener) Addr() net.Addr {
	return &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 6061}
}
