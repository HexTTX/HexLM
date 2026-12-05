/******************************************************************************
 *  File: internal/bootstrap/lifecycle_http_test.go
 *  Description: Unit tests for lifecycle_http module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-22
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
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestHTTPServerLifecyclePropagatesStopContextAndClosesActiveHandlers(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	handlerEntered := make(chan struct{})
	handlerDone := make(chan struct{})
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(handlerEntered)
		<-r.Context().Done()
		close(handlerDone)
	})}
	serveDone := make(chan error, 1)
	serveExited := make(chan struct{})
	go func() {
		defer close(serveExited)
		serveDone <- server.Serve(listener)
	}()
	t.Cleanup(func() {
		_ = server.Close()
		select {
		case <-serveExited:
		case <-time.After(time.Second):
			t.Error("HTTP server did not stop")
		}
	})

	requestDone := make(chan error, 1)
	go func() {
		resp, requestErr := http.Get("http://" + listener.Addr().String())
		if resp != nil {
			_ = resp.Body.Close()
		}
		requestDone <- requestErr
	}()
	select {
	case <-handlerEntered:
	case <-time.After(time.Second):
		t.Fatal("HTTP handler did not start")
	}

	registry := NewAppLifecycleRegistry()
	registry.Register(NewHTTPServerLifecycle("http", server))
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	err = registry.StopAndWait(ctx)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	select {
	case <-handlerDone:
	case <-time.After(time.Second):
		t.Fatal("HTTP handler was not released after shutdown cancellation")
	}
	select {
	case <-serveExited:
	case <-time.After(time.Second):
		t.Fatal("HTTP server shutdown goroutine did not finish")
	}
	select {
	case err := <-requestDone:
		_ = err
	case <-time.After(time.Second):
		t.Fatal("HTTP request did not finish after forced close")
	}
}
