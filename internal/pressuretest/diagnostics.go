/******************************************************************************
 *  File: internal/pressuretest/diagnostics.go
 *  Description: Load test harness for diagnostics, providing RuntimeDiagnosticsSnapshot and related types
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
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"hexlm/database/core"
	"hexlm/internal/kit"
)

const (
	diagnosticsLoopbackAddress   = "127.0.0.1:6061"
	diagnosticsTokenHeader       = "X-Pressure-Diagnostic-Token" // #nosec G101 -- header name, not a credential.
	diagnosticsReadHeaderTimeout = 5 * time.Second
	diagnosticsReadTimeout       = 30 * time.Second
	diagnosticsWriteTimeout      = 30 * time.Second
	diagnosticsIdleTimeout       = 60 * time.Second
	diagnosticsShutdownGrace     = 5 * time.Second
)

// RuntimeDiagnosticsSnapshot contains only bounded in-process counters.
type RuntimeDiagnosticsSnapshot struct {
	Database             core.DatabaseRuntimeStats     `json:"database"`
	SQLiteWriteAdmission kit.SQLiteWriteAdmissionStats `json:"sqlite_write_admission"`
}

type diagnosticsServerDependencies struct {
	listen        func(network, address string) (net.Listener, error)
	snapshot      func() (RuntimeDiagnosticsSnapshot, error)
	shutdownGrace time.Duration
}

type diagnosticsServer struct {
	server       *http.Server
	token        string
	dependencies diagnosticsServerDependencies
	serveErrors  chan error
}

// StartDiagnosticsServer starts the private runtime diagnostics listener.
func StartDiagnosticsServer(token string) (*diagnosticsServer, error) {
	return startDiagnosticsServer(token, diagnosticsServerDependencies{})
}

func startDiagnosticsServer(token string, dependencies diagnosticsServerDependencies) (*diagnosticsServer, error) {
	validatedToken, valid := parseDiagnosticsToken(token)
	if !valid {
		return nil, fmt.Errorf("invalid pressure diagnostics token")
	}
	dependencies = normalizeDiagnosticsServerDependencies(dependencies)
	listener, err := dependencies.listen("tcp", diagnosticsLoopbackAddress)
	if err != nil {
		return nil, err
	}

	server := &diagnosticsServer{
		token:        validatedToken,
		dependencies: dependencies,
		serveErrors:  make(chan error, 1),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/snapshot", server.snapshot)
	server.server = &http.Server{
		Handler:           mux,
		ReadTimeout:       diagnosticsReadTimeout,
		ReadHeaderTimeout: diagnosticsReadHeaderTimeout,
		WriteTimeout:      diagnosticsWriteTimeout,
		IdleTimeout:       diagnosticsIdleTimeout,
	}
	go func() {
		err := server.server.Serve(listener)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			server.serveErrors <- err
		}
		close(server.serveErrors)
	}()
	return server, nil
}

// ServeErrors reports an unexpected private-listener termination.
func (server *diagnosticsServer) ServeErrors() <-chan error {
	return server.serveErrors
}

func normalizeDiagnosticsServerDependencies(dependencies diagnosticsServerDependencies) diagnosticsServerDependencies {
	if dependencies.listen == nil {
		dependencies.listen = net.Listen
	}
	if dependencies.snapshot == nil {
		dependencies.snapshot = runtimeDiagnosticsSnapshot
	}
	if dependencies.shutdownGrace <= 0 {
		dependencies.shutdownGrace = diagnosticsShutdownGrace
	}
	return dependencies
}

func runtimeDiagnosticsSnapshot() (RuntimeDiagnosticsSnapshot, error) {
	return RuntimeDiagnosticsSnapshot{
		Database:             core.GetDatabaseRuntimeStats(),
		SQLiteWriteAdmission: kit.GetSQLiteWriteAdmissionStats(),
	}, nil
}

func (server *diagnosticsServer) snapshot(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		response.Header().Set("Allow", http.MethodGet)
		http.Error(response, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !matchesDiagnosticsToken(server.token, request.Header.Get(diagnosticsTokenHeader)) {
		http.Error(response, "unauthorized", http.StatusUnauthorized)
		return
	}

	snapshot, err := server.dependencies.snapshot()
	if err != nil {
		http.Error(response, "snapshot unavailable", http.StatusInternalServerError)
		return
	}
	response.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(response).Encode(snapshot); err != nil {
		http.Error(response, "snapshot unavailable", http.StatusInternalServerError)
	}
}

func matchesDiagnosticsToken(expected, actual string) bool {
	if expected == "" || len(expected) != len(actual) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(expected), []byte(actual)) == 1
}

// Close lets requests in flight finish for the shutdown grace period, then drops the connections
// still open.
func (server *diagnosticsServer) Close() error {
	shutdownContext, cancel := context.WithTimeout(context.Background(), server.dependencies.shutdownGrace)
	defer cancel()
	err := server.server.Shutdown(shutdownContext)
	if errors.Is(err, context.DeadlineExceeded) {
		// Shutdown counts a connection that has not sent its first request as active for up to
		// five seconds, so one silent client outlasts the grace period; the snapshot holds nothing
		// that needs draining.
		return server.server.Close()
	}
	return err
}
