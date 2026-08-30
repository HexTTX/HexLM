/******************************************************************************
 *  File: sdk/go/xlm/coverage_test.go
 *  Description: Unit tests for coverage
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

package xlm

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/curve25519"
)

func TestJSONHelpersNestedAndBuilders(t *testing.T) {
	data := `{"items":[{"name":"first","n":2.5}],"enabled":1}`
	if got := jsonGetString(data, "items[0].name"); got != "first" {
		t.Fatalf("unexpected nested string: %q", got)
	}
	if got := jsonGetInt(data, "items[0].n"); got != 2 {
		t.Fatalf("unexpected nested int: %d", got)
	}
	if got := jsonGetInt(data, "items[2].n", 7); got != 7 {
		t.Fatalf("expected fallback for missing item, got %d", got)
	}
	if got := jsonGetInt64(`{"n":"bad"}`, "n", 9); got != 9 {
		t.Fatalf("expected int64 fallback, got %d", got)
	}
	if jsonGetBool(data, "enabled") {
		t.Fatal("numeric value must not be treated as bool")
	}
	if got := jsonEscape(`a"b\c`); got != `a\"b\\c` {
		t.Fatalf("unexpected escaped string: %q", got)
	}
	if got := jsonBuild(map[string]string{"key": "value"}); got != `{"key":"value"}` {
		t.Fatalf("unexpected json build: %s", got)
	}
}

func TestCryptoModesAndInvalidInputs(t *testing.T) {
	if !isLightweight("lightweight") || isLightweight("plain") || !isStatic("static") || !isDynamic("dynamic") {
		t.Fatal("encryption mode helpers returned unexpected values")
	}
	if ok, _, _, _ := x25519Encrypt("data", "bad", "app", "ts", staticContext); ok {
		t.Fatal("invalid consult key must be rejected")
	}
	if ok, _, _ := x25519Decrypt("bad", make([]byte, 32), "", "app", "ts", staticContext); ok {
		t.Fatal("invalid ciphertext must be rejected")
	}
	validKey := base64.StdEncoding.EncodeToString(make([]byte, 32))
	if ok, _, _ := lightweightDecrypt("not-base64", validKey); ok {
		t.Fatal("invalid lightweight ciphertext must be rejected")
	}
	if _, _, err := x25519KeyPair(); err != "" {
		t.Fatalf("key pair generation failed: %s", err)
	}
}

func TestResponseHeaderCaseInsensitive(t *testing.T) {
	if got := responseHeader(map[string]string{"x-timestamp": "123"}, "X-Timestamp"); got != "123" {
		t.Fatalf("unexpected case-insensitive header: %q", got)
	}
	if got := responseHeader(map[string]string{"Other": "v"}, "Missing"); got != "" {
		t.Fatalf("unexpected missing header: %q", got)
	}
}

func TestClientOperationsAndHeartbeatLifecycle(t *testing.T) {
	heartbeatCalls := &atomic.Int32{}
	server := newClientOperationsServer(heartbeatCalls)
	defer server.Close()

	c := NewClient(XlmConfig{BaseUrl: server.URL, AppId: "app", DeviceId: "device"})
	assertClientAuthenticationAndStorage(t, c)
	assertHeartbeatLifecycle(t, c, heartbeatCalls)
	assertClientLogout(t, c)
}

func newClientOperationsServer(heartbeatCalls *atomic.Int32) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/client/login":
			_, _ = w.Write([]byte(`{"code":100,"data":{"token":"token-1","balance_time":11,"balance_points":22,"heartbeat_interval":1}}`))
		case "/client/reset/verify":
			_, _ = w.Write([]byte(`{"code":100,"data":{"reset_token":"reset-1"}}`))
		case "/client/heartbeat":
			heartbeatCalls.Add(1)
			_, _ = w.Write([]byte(`{"code":100,"data":{"server_time":10,"session_status":"online","next_heartbeat":1}}`))
		case "/client/storage":
			if r.Method == http.MethodGet {
				_, _ = w.Write([]byte(`{"code":100,"data":{"total":1,"items":[{"key":"k","size":3,"updated_at":4}]}}`))
			} else {
				_, _ = w.Write([]byte(`{"code":100}`))
			}
		case "/client/storage/k":
			_, _ = w.Write([]byte(`{"code":100,"data":{"value":"v"}}`))
		case "/client/logout", "/client/recharge", "/client/unbind", "/client/reset/password":
			_, _ = w.Write([]byte(`{"code":100}`))
		default:
			_, _ = w.Write([]byte(`{"code":100}`))
		}
	}))
}

func assertClientAuthenticationAndStorage(t *testing.T, c *XlmClient) {
	t.Helper()
	if got, balance := c.LoginAccount(LoginRequest{Username: "u", Password: "p"}); got != ResultOk || balance.BalanceTime != 11 || !c.IsLoggedIn() {
		t.Fatalf("login failed: result=%d balance=%+v", got, balance)
	}
	if got := c.VerifyReset(VerifyResetInput{Username: "u", Method: "email"}); got != ResultOk || c.resetTok.Get() != "reset-1" {
		t.Fatalf("verify reset failed: %d", got)
	}
	if got := c.SetPassword(SetPasswordInput{Username: "u", ResetToken: "reset-1", NewPassword: "new"}); got != ResultOk {
		t.Fatalf("set password failed: %d", got)
	}
	if got, value := c.CloudRead("k"); got != ResultOk || value != "v" {
		t.Fatalf("cloud read failed: %d %q", got, value)
	}
	if got, entries := c.CloudList(); got != ResultOk || len(entries) != 1 || entries[0].UpdatedAt != 4 {
		t.Fatalf("cloud list failed: %d %+v", got, entries)
	}
	if got := c.CloudDel("k"); got != ResultOk || c.CloudSave("k", "v") != ResultOk {
		t.Fatal("cloud mutation failed")
	}
	if got, balance := c.RechargeCard("card"); got != ResultOk || balance != (Balance{}) {
		t.Fatalf("recharge failed: %d %+v", got, balance)
	}
	if got := c.UnbindDevice(); got != ResultOk {
		t.Fatalf("unbind failed: %d", got)
	}
}

func assertHeartbeatLifecycle(t *testing.T, c *XlmClient, heartbeatCalls *atomic.Int32) {
	t.Helper()
	callback := make(chan int, 1)
	_ = c.SetHeartbeatCallback(func(result int, _ *HeartbeatStatus, _ *ErrorInfo) { callback <- result })
	if got := c.StartHeartbeat(); got != ResultOk || !c.IsHeartbeatRunning() {
		t.Fatalf("heartbeat did not start: %d", got)
	}
	select {
	case got := <-callback:
		if got != ResultOk {
			t.Fatalf("unexpected heartbeat callback: %d", got)
		}
	case <-time.After(time.Second):
		t.Fatal("heartbeat callback timed out")
	}
	c.StopHeartbeat()
	if c.IsHeartbeatRunning() || heartbeatCalls.Load() == 0 {
		t.Fatal("heartbeat did not stop cleanly")
	}
}

func assertClientLogout(t *testing.T, c *XlmClient) {
	t.Helper()
	if got := c.Logout(); got != ResultOk || c.IsLoggedIn() {
		t.Fatalf("logout failed: %d", got)
	}
}

func TestClientSendAndPingErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ping" {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("bad request"))
	}))
	defer server.Close()
	c := NewClient(XlmConfig{BaseUrl: server.URL, AppId: "app", DeviceId: "device"})
	if got := c.Ping(); got != ResultErrorHttp || !strings.Contains(c.LastError(), "ping") {
		t.Fatalf("unexpected ping failure: %d %q", got, c.LastError())
	}
	if got, _ := c.send("POST", "/client/login", "{}", false); got != ResultErrorHttp {
		t.Fatalf("expected HTTP error, got %d", got)
	}
	if got := c.checkCode(`{"code":400,"message":"denied"}`); got != ResultErrorApi || c.LastError() != "denied" {
		t.Fatalf("unexpected API error: %d %q", got, c.LastError())
	}
	if got, _ := c.send("POST", "/client/login", "{}", false); got != ResultErrorHttp {
		t.Fatalf("expected repeated HTTP error, got %d", got)
	}
	bad := NewClient(XlmConfig{BaseUrl: "http://127.0.0.1:1", AppId: "app", TimeoutMs: 20})
	if got := bad.Ping(); got != ResultErrorHttp {
		t.Fatalf("expected network error, got %d", got)
	}
}

func TestClientConcurrentRequestsKeepIndependentState(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":100}`))
	}))
	defer server.Close()

	client := NewClient(XlmConfig{BaseUrl: server.URL, AppId: "app"})
	client.sessionTok.Set("session")
	results := make(chan int, 32)
	for i := 0; i < 32; i++ {
		go func() {
			result, _ := client.send("POST", "/client/heartbeat", "{}", true)
			results <- result
		}()
	}
	for i := 0; i < 32; i++ {
		if result := <-results; result != ResultOk {
			t.Fatalf("concurrent request failed: %d %s", result, client.LastError())
		}
	}
	if got := requests.Load(); got != 32 {
		t.Fatalf("expected 32 requests, got %d", got)
	}
}

func TestTransportDeleteAndInvalidURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Fatalf("expected DELETE, got %s", r.Method)
		}
		w.Header().Set("X-Test", "yes")
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()
	resp := deleteJson(server.URL, "/resource", map[string]string{"X-Request": "1"}, 1000)
	if resp.StatusCode != http.StatusOK || resp.Body != "ok" || resp.Headers["X-Test"] != "yes" {
		t.Fatalf("unexpected DELETE response: %+v", resp)
	}
	if resp := getJson("://bad", "/path", nil, 100); resp.StatusCode != 0 {
		t.Fatalf("invalid URL should return status 0: %+v", resp)
	}
}

func TestTransportBoundsResponseBodiesAndTimeouts(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/large":
			_, _ = w.Write([]byte(strings.Repeat("x", maxHTTPResponseBodySize+1)))
		case "/slow":
			time.Sleep(50 * time.Millisecond)
			_, _ = w.Write([]byte("late"))
		default:
			_, _ = w.Write([]byte("ok"))
		}
	}))
	defer server.Close()

	if resp := getJson(server.URL, "/large", nil, 1000); resp.StatusCode != 0 || !strings.Contains(resp.Body, "maximum size") {
		t.Fatalf("oversized response was accepted: %+v", resp)
	}
	if resp := getJson(server.URL, "/", nil, 0); resp.StatusCode != http.StatusOK || resp.Body != "ok" {
		t.Fatalf("zero timeout should use finite default: %+v", resp)
	}
	if resp := getJson(server.URL, "/slow", nil, 1); resp.StatusCode != 0 {
		t.Fatalf("explicit timeout should fail slow response: %+v", resp)
	}
}

type errorAfterReader struct {
	data []byte
	done bool
}

func (r *errorAfterReader) Read(p []byte) (int, error) {
	if !r.done {
		r.done = true
		return copy(p, r.data), nil
	}
	return 0, io.ErrUnexpectedEOF
}

func TestReadBoundedResponseBodyPropagatesReadErrors(t *testing.T) {
	_, err := readBoundedResponseBody(&errorAfterReader{data: []byte("partial")})
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("expected underlying read error, got %v", err)
	}
}

func TestX25519TamperedCiphertext(t *testing.T) {
	priv := make([]byte, 32)
	if _, err := rand.Read(priv); err != nil {
		t.Fatal(err)
	}
	priv[0] &= 248
	priv[31] &= 127
	priv[31] |= 64
	pub, err := curve25519.X25519(priv, curve25519.Basepoint)
	if err != nil {
		t.Fatal(err)
	}
	ok, encrypted, _, encErr := x25519Encrypt("payload", base64.StdEncoding.EncodeToString(pub), "app", "ts", staticContext)
	if !ok {
		t.Fatal(encErr)
	}
	raw, _ := base64.StdEncoding.DecodeString(encrypted)
	raw[len(raw)-1] ^= 1
	ok, _, _ = x25519Decrypt(base64.StdEncoding.EncodeToString(raw), priv, "", "app", "ts", staticContext)
	if ok {
		t.Fatal("tampered ciphertext must fail authentication")
	}
}
