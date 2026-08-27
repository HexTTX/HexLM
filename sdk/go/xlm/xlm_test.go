/******************************************************************************
 *  File: sdk/go/xlm/xlm_test.go
 *  Description: Unit tests for xlm module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-06-28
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
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/curve25519"
)

func TestJsonGetString(t *testing.T) {
	if s := jsonGetString(`{"a":"b"}`, "a"); s != "b" {
		t.Fatalf("expected b, got %s", s)
	}
}

func TestJsonGetInt(t *testing.T) {
	if v := jsonGetInt(`{"a":42}`, "a"); v != 42 {
		t.Fatalf("expected 42, got %d", v)
	}
}

func TestJsonGetBool(t *testing.T) {
	if !jsonGetBool(`{"a":true}`, "a") {
		t.Fatal("expected true")
	}
}

func TestHmacKnownVector(t *testing.T) {
	h := hmacSha256Hex("test-key-001", "lightweight|||time")
	if h != "a1cf10f473859c45db6faf714e99c3caffd5bd092dce112adf439e07f1ea4c5a" {
		t.Fatalf("unexpected hmac: %s", h)
	}
}

func TestKeyStore(t *testing.T) {
	var ks KeyStore
	if !ks.Empty() {
		t.Fatal("should be empty")
	}
	ks.Set("secret")
	if ks.Get() != "secret" {
		t.Fatal("get should match set")
	}
	ks.Clear()
	if !ks.Empty() {
		t.Fatal("should be empty after clear")
	}
}

func TestLightweightRoundTrip(t *testing.T) {
	vk := "MDEyMzQ1Njc4OTAxMjM0NTY3ODkwMTIzNDU2Nzg5MDE="
	ok, enc, err := lightweightEncrypt("test-data", vk)
	if !ok {
		t.Fatalf("encrypt failed: %s", err)
	}
	ok, dec, _ := lightweightDecrypt(enc, vk)
	if !ok || dec != "test-data" {
		t.Fatal("decrypt roundtrip failed")
	}
}

func TestAuthorizeInvalidAction(t *testing.T) {
	c := NewClient(XlmConfig{BaseUrl: "http://x", AppId: "a", DeviceId: "d"})
	_, d := c.Authorize(AuthorizeRequest{Action: "invalid"})
	if d.Allowed {
		t.Fatal("invalid action should not return allowed")
	}
}

func TestAuthorizeNoSession(t *testing.T) {
	c := NewClient(XlmConfig{BaseUrl: "http://x", AppId: "a", DeviceId: "d"})
	r, _ := c.Authorize(AuthorizeRequest{Action: "run"})
	if r != ResultErrorState {
		t.Fatalf("expected state error, got %d", r)
	}
}

func TestRegisterEmpty(t *testing.T) {
	c := NewClient(XlmConfig{BaseUrl: "http://x", AppId: "a", DeviceId: "d"})
	if r := c.Register(RegisterRequest{Username: "", Password: "x"}); r != ResultErrorInvalidArgument {
		t.Fatal("should reject empty username")
	}
}

func TestModeRequiresSign(t *testing.T) {
	if !modeRequiresSign("lightweight") {
		t.Fatal("lightweight should require sign")
	}
	if modeRequiresSign("") {
		t.Fatal("empty should not require sign")
	}
}

func TestX25519RoundTrip(t *testing.T) {
	clientPriv := make([]byte, 32)
	rand.Read(clientPriv)
	clientPriv[0] &= 248
	clientPriv[31] &= 127
	clientPriv[31] |= 64
	clientPub, _ := curve25519.X25519(clientPriv, curve25519.Basepoint)

	clientPubB64 := base64.StdEncoding.EncodeToString(clientPub)
	ok, enc, _, err := x25519Encrypt("test-data", clientPubB64, "app", "ts", staticContext)
	if !ok {
		t.Fatalf("encrypt failed: %s", err)
	}
	ok, dec, _ := x25519Decrypt(enc, clientPriv, "", "app", "ts", staticContext)
	if !ok || dec != "test-data" {
		t.Fatal("decrypt roundtrip failed")
	}
}

func TestJsonMissingField(t *testing.T) {
	if s := jsonGetString("{}", "x"); s != "" {
		t.Fatal("should return empty")
	}
}

func TestJsonInvalid(t *testing.T) {
	if s := jsonGetString("{bad", "x"); s != "" {
		t.Fatal("should handle invalid json")
	}
}

func TestHmacDiffKeys(t *testing.T) {
	h1 := hmacSha256Hex("a", "m")
	h2 := hmacSha256Hex("b", "m")
	if h1 == h2 {
		t.Fatal("different keys should give different hashes")
	}
}

func TestKeyStoreEmptyAfterSetEmpty(t *testing.T) {
	var ks KeyStore
	ks.Set("")
	if !ks.Empty() {
		t.Fatal("should be empty after setting empty string")
	}
}

func TestKeyStoreClear(t *testing.T) {
	var ks KeyStore
	ks.Set("secret")
	ks.Clear()
	if !ks.Empty() {
		t.Fatal("should be empty after clear")
	}
}

func TestLightweightEncryptRejectsBadKey(t *testing.T) {
	ok, _, _ := lightweightEncrypt("data", "bad-base64!!!")
	if ok {
		t.Fatal("should reject invalid base64 key")
	}
}

func TestLightweightDecryptRejectsShortCiphertext(t *testing.T) {
	ok, _, _ := lightweightDecrypt("AAAA", "MDEyMzQ1Njc4OTAxMjM0NTY3ODkwMTIzNDU2Nzg5MDE=")
	if ok {
		t.Fatal("should reject short ciphertext")
	}
}

func TestRechargeCardEmpty(t *testing.T) {
	c := NewClient(XlmConfig{BaseUrl: "http://x", AppId: "a", DeviceId: "d"})
	r, _ := c.RechargeCard("")
	if r != ResultErrorInvalidArgument {
		t.Fatal("should reject empty card code")
	}
}

func TestDeductPointsNonPositive(t *testing.T) {
	c := NewClient(XlmConfig{BaseUrl: "http://x", AppId: "a", DeviceId: "d"})
	r, _ := c.DeductPoints(0, "test")
	if r != ResultErrorInvalidArgument {
		t.Fatal("should reject zero points")
	}
	r, _ = c.DeductPoints(-1, "test")
	if r != ResultErrorInvalidArgument {
		t.Fatal("should reject negative points")
	}
}

func TestDeductPointsParsesBalanceResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/client/deduct" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":100,"message":"ok","data":{"deducted":4,"balance_time":30,"balance_points":6,"heartbeat_interval":60}}`))
	}))
	defer server.Close()

	c := NewClient(XlmConfig{BaseUrl: server.URL, AppId: "app-1", DeviceId: "device-1"})
	c.sessionTok.Set("session-token")

	result, balance := c.DeductPoints(4, "unit-test")
	if result != ResultOk {
		t.Fatalf("expected ok, got %d: %s", result, c.LastError())
	}
	if balance.BalanceTime != 30 || balance.BalancePoints != 6 || balance.HeartbeatInterval != 60 {
		t.Fatalf("unexpected balance: %+v", balance)
	}
}

func TestChangePasswordEmpty(t *testing.T) {
	c := NewClient(XlmConfig{BaseUrl: "http://x", AppId: "a", DeviceId: "d"})
	r := c.ChangePassword(ChangePasswordRequest{Username: "", OldPassword: "o", NewPassword: "n"})
	if r != ResultErrorInvalidArgument {
		t.Fatal("should reject empty username")
	}
}

func TestResetRequestEmpty(t *testing.T) {
	c := NewClient(XlmConfig{BaseUrl: "http://x", AppId: "a", DeviceId: "d"})
	r := c.ResetRequest(ResetRequestInput{Username: ""})
	if r != ResultErrorInvalidArgument {
		t.Fatal("should reject empty username")
	}
}

func TestCloudSaveEmpty(t *testing.T) {
	c := NewClient(XlmConfig{BaseUrl: "http://x", AppId: "a", DeviceId: "d"})
	if r := c.CloudSave("", "v"); r != ResultErrorInvalidArgument {
		t.Fatal("should reject empty key")
	}
	if r := c.CloudSave("k", ""); r != ResultErrorInvalidArgument {
		t.Fatal("should reject empty value")
	}
}

func TestCloudDelEmpty(t *testing.T) {
	c := NewClient(XlmConfig{BaseUrl: "http://x", AppId: "a", DeviceId: "d"})
	if r := c.CloudDel(""); r != ResultErrorInvalidArgument {
		t.Fatal("should reject empty key")
	}
}

func TestIsLoggedIn(t *testing.T) {
	c := NewClient(XlmConfig{BaseUrl: "http://x", AppId: "a", DeviceId: "d"})
	if c.IsLoggedIn() {
		t.Fatal("should not be logged in initially")
	}
}

func TestClearSession(t *testing.T) {
	c := NewClient(XlmConfig{BaseUrl: "http://x", AppId: "a", DeviceId: "d"})
	if r := c.ClearSession(); r != ResultOk {
		t.Fatal("clear session should succeed")
	}
}

func TestUnbindDeviceNoSession(t *testing.T) {
	c := NewClient(XlmConfig{BaseUrl: "http://x", AppId: "a", DeviceId: "d"})
	if r := c.UnbindDevice(); r != ResultErrorState {
		t.Fatal("should require session")
	}
}

func TestHeartbeatNoSession(t *testing.T) {
	c := NewClient(XlmConfig{BaseUrl: "http://x", AppId: "a", DeviceId: "d"})
	r, _ := c.Heartbeat()
	if r != ResultErrorState {
		t.Fatal("should require session")
	}
}

func TestHeartbeatReturnsStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/client/heartbeat" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":100,"message":"ok","data":{"server_time":1778061600,"session_status":"online","next_heartbeat":75}}`))
	}))
	defer server.Close()

	c := NewClient(XlmConfig{BaseUrl: server.URL, AppId: "a", DeviceId: "d"})
	c.sessionTok.Set("session-token")

	r, status := c.Heartbeat()
	if r != ResultOk {
		t.Fatalf("heartbeat failed: %d", r)
	}
	if status.ServerTime != 1778061600 {
		t.Fatalf("expected server time, got %d", status.ServerTime)
	}
	if status.SessionStatus != "online" {
		t.Fatalf("expected online status, got %s", status.SessionStatus)
	}
	if status.NextHeartbeat != 75 {
		t.Fatalf("expected next heartbeat 75, got %d", status.NextHeartbeat)
	}
}

func TestCloudListNoSession(t *testing.T) {
	c := NewClient(XlmConfig{BaseUrl: "http://x", AppId: "a", DeviceId: "d"})
	r, _ := c.CloudList()
	if r != ResultErrorState {
		t.Fatal("should require session")
	}
}

func TestValidateConsultKey(t *testing.T) {
	if !validateConsultKey("MDEyMzQ1Njc4OTAxMjM0NTY3ODkwMTIzNDU2Nzg5MDE=") {
		t.Fatal("valid consult key rejected")
	}
	if validateConsultKey("") {
		t.Fatal("empty consult key accepted")
	}
	if validateConsultKey("AAAA") {
		t.Fatal("short consult key accepted")
	}
}

func TestGetConfigUsesGETAndVersionID(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/public/client/config" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		if r.Method != http.MethodGet {
			t.Fatalf("expected GET, got %s", r.Method)
		}
		if got := r.Header.Get("X-Version-ID"); got != "v1.2.3" {
			t.Fatalf("expected X-Version-ID v1.2.3, got %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":100,"message":"ok","data":{"encryption_mode":"plain"}}`))
	}))
	defer server.Close()

	c := NewClient(XlmConfig{BaseUrl: server.URL, AppId: "a", DeviceId: "d", ClientVersion: "v1.2.3"})
	if r := c.GetConfig(); r != ResultOk {
		t.Fatalf("GetConfig failed: %d %s", r, c.LastError())
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("entropy unavailable") }

func TestUUID4UsesVersionAndSecureReader(t *testing.T) {
	got, err := uuid4(bytes.NewReader(make([]byte, 16)))
	if err != nil {
		t.Fatalf("uuid generation failed: %v", err)
	}
	if !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(got) {
		t.Fatalf("unexpected UUID v4: %q", got)
	}
}

func TestUUID4PropagatesReaderFailure(t *testing.T) {
	if _, err := uuid4(failingReader{}); err == nil {
		t.Fatal("expected entropy reader failure")
	}
}

func TestClientRejectsRequestsWhenNonceGenerationFails(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"code":100}`))
	}))
	defer server.Close()

	client := NewClient(XlmConfig{BaseUrl: server.URL, AppId: "app"})
	client.nonceReader = failingReader{}
	if got := client.Ping(); got != ResultErrorHttp {
		t.Fatalf("expected ping nonce failure, got %d", got)
	}
	if got := client.GetConfig(); got != ResultErrorHttp {
		t.Fatalf("expected config nonce failure, got %d", got)
	}
	if got, _ := client.send("POST", "/client/login", `{}`, false); got != ResultErrorHttp {
		t.Fatalf("expected send nonce failure, got %d", got)
	}
	if got := requests.Load(); got != 0 {
		t.Fatalf("nonce failure must prevent requests, got %d", got)
	}
}

func TestClientNonceConcurrentUniqueness(t *testing.T) {
	client := NewClient(XlmConfig{})
	const count = 256
	values := make(chan string, count)
	for i := 0; i < count; i++ {
		go func() {
			value, err := client.nonce()
			if err != nil {
				t.Errorf("nonce generation failed: %v", err)
				return
			}
			values <- value
		}()
	}
	seen := make(map[string]struct{}, count)
	for i := 0; i < count; i++ {
		value := <-values
		if _, exists := seen[value]; exists {
			t.Fatalf("duplicate nonce: %s", value)
		}
		seen[value] = struct{}{}
	}
}

func TestPublicRequestPayloadsEncodeFieldsStructurally(t *testing.T) {
	requests := make(chan map[string]interface{}, 3)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		var payload map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("invalid request JSON: %v", err)
			return
		}
		requests <- payload
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":100,"data":{"token":"token"}}`))
	}))
	defer server.Close()

	client := NewClient(XlmConfig{BaseUrl: server.URL, AppId: "app"})
	username := `alice\"},\"injected\":true`
	if got := client.Register(RegisterRequest{Username: username, Password: `p\\"`}); got != ResultOk {
		t.Fatalf("register failed: %d %s", got, client.LastError())
	}
	if got := client.ChangePassword(ChangePasswordRequest{Username: username, OldPassword: "old", NewPassword: "new"}); got != ResultOk {
		t.Fatalf("change password failed: %d %s", got, client.LastError())
	}
	if got, _ := client.LoginAccount(LoginRequest{Username: username, Password: "secret"}); got != ResultOk {
		t.Fatalf("login failed: %d %s", got, client.LastError())
	}

	for i := 0; i < 3; i++ {
		payload := <-requests
		if len(payload) < 2 {
			t.Fatalf("payload lost fields: %#v", payload)
		}
		if got, ok := payload["username"].(string); ok && got != username {
			t.Fatalf("username was altered: %q", got)
		}
		if i == 0 && payload["injected"] != nil {
			t.Fatalf("input escaped into a new field: %#v", payload)
		}
	}
}

func TestCloudStorageEscapesKeysAndValidatesLists(t *testing.T) {
	var escapedPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		escapedPath = r.URL.EscapedPath()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/client/storage":
			_, _ = w.Write([]byte(`{"code":100,"data":{"total":1,"items":[{"key":"key","size":1,"updated_at":2}]}}`))
		default:
			_, _ = w.Write([]byte(`{"code":100,"data":{"value":"value"}}`))
		}
	}))
	defer server.Close()

	client := NewClient(XlmConfig{BaseUrl: server.URL, AppId: "app"})
	client.sessionTok.Set("session")
	if result, value := client.CloudRead("folder/a?b#c"); result != ResultOk || value != "value" {
		t.Fatalf("cloud read failed: %d %q", result, value)
	}
	if escapedPath != "/client/storage/folder%2Fa%3Fb%23c" {
		t.Fatalf("key was not encoded as one path segment: %q", escapedPath)
	}
	if result, entries := client.CloudList(); result != ResultOk || len(entries) != 1 || entries[0].UpdatedAt != 2 {
		t.Fatalf("valid cloud list rejected: %d %#v", result, entries)
	}
}

func TestCloudListRejectsInvalidCounts(t *testing.T) {
	for _, body := range []string{
		`{"code":100,"data":{"total":-1,"items":[]}}`,
		`{"code":100,"data":{"total":10001,"items":[]}}`,
		`{"code":100,"data":{"total":2,"items":[{"key":"only"}]}}`,
		`not-json`,
	} {
		t.Run(body, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(body))
			}))
			defer server.Close()
			client := NewClient(XlmConfig{BaseUrl: server.URL, AppId: "app"})
			client.sessionTok.Set("session")
			if result, entries := client.CloudList(); result != ResultErrorJson || entries != nil {
				t.Fatalf("invalid list accepted: %d %#v", result, entries)
			}
		})
	}
}

func TestGetConfigCoalescesConcurrentRequests(t *testing.T) {
	var requestCount atomic.Int32
	firstRequestStarted := make(chan struct{})
	releaseFirstRequest := make(chan struct{})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requestCount.Add(1) == 1 {
			close(firstRequestStarted)
			<-releaseFirstRequest
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":100,"message":"ok","data":{"encryption_mode":"plain"}}`))
	}))
	defer server.Close()

	client := NewClient(XlmConfig{BaseUrl: server.URL, AppId: "app-config-coalesce", DeviceId: "device-1"})
	results := make(chan int, 2)
	go func() { results <- client.GetConfig() }()
	<-firstRequestStarted

	go func() { results <- client.GetConfig() }()
	time.Sleep(25 * time.Millisecond)
	close(releaseFirstRequest)

	for range 2 {
		if result := <-results; result != ResultOk {
			t.Fatalf("GetConfig failed: %d", result)
		}
	}
	requireSingleConfigRequest(t, requestCount.Load())
}

func requireSingleConfigRequest(t *testing.T, count int32) {
	t.Helper()
	if count != 1 {
		t.Fatalf("expected one concurrent config request, got %d", count)
	}
}

func TestRequestSignMatchesLegacyBackendBlake3Contract(t *testing.T) {
	body := `{"authCode":"alice","password":"secret"}`
	got := calcSign("/client/login", body, "1778061600", "nonce123", "sign-secret")
	want := "69e23922b6af5322b02d975f613112d02de20d07cdeda8f0b9e4921cda1faa74"
	if got != want {
		t.Fatalf("unexpected sign: got %s want %s", got, want)
	}
}

func TestRequestSignV2UsesLengthDelimitedAuthenticatedFields(t *testing.T) {
	first := calcSignV2("/client/a", "bc", "1", "2", "sign-secret")
	second := calcSignV2("/client/ab", "c", "1", "2", "sign-secret")
	if first == second {
		t.Fatal("v2 signatures must preserve field boundaries")
	}
	if first == calcSignV2("/client/a", "bc", "1", "2", "other-secret") {
		t.Fatal("v2 signatures must authenticate with the signing key")
	}
}

func TestLightweightV2RejectsTamperingAndAADCollisions(t *testing.T) {
	key := base64.StdEncoding.EncodeToString([]byte("01234567890123456789012345678901"))
	ok, ciphertext, errText := lightweightEncryptV2(`{"code":100}`, key, "ab", "c")
	if !ok {
		t.Fatal(errText)
	}
	if ok, plaintext, _ := lightweightDecryptV2(ciphertext, key, "ab", "c"); !ok || plaintext != `{"code":100}` {
		t.Fatal("v2 lightweight round trip failed")
	}
	if ok, _, _ := lightweightDecryptV2(ciphertext, key, "a", "bc"); ok {
		t.Fatal("AAD boundaries must reject ambiguous app/timestamp values")
	}
	raw, _ := base64.StdEncoding.DecodeString(ciphertext)
	raw[len(raw)-1] ^= 1
	if ok, _, _ := lightweightDecryptV2(base64.StdEncoding.EncodeToString(raw), key, "ab", "c"); ok {
		t.Fatal("tampered v2 lightweight payload must fail authentication")
	}
}

func TestDynamicResponseUsesResponseTimestamp(t *testing.T) {
	serverPriv := make([]byte, 32)
	if _, err := rand.Read(serverPriv); err != nil {
		t.Fatalf("rand: %v", err)
	}
	serverPriv[0] &= 248
	serverPriv[31] &= 127
	serverPriv[31] |= 64
	serverPub, err := curve25519.X25519(serverPriv, curve25519.Basepoint)
	if err != nil {
		t.Fatalf("server pub: %v", err)
	}
	serverPubB64 := base64.StdEncoding.EncodeToString(serverPub)
	responseTimestamp := "1778061666"
	plaintext := `{"code":100,"message":"ok"}`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bodyBytes, _ := io.ReadAll(r.Body)
		payload, err := base64.StdEncoding.DecodeString(string(bodyBytes))
		if err != nil || len(payload) < pubKeySize {
			t.Fatalf("request did not include client ephemeral public key")
		}
		clientPubB64 := base64.StdEncoding.EncodeToString(payload[:pubKeySize])
		ok, encrypted, _, encErr := x25519EncryptV2(plaintext, clientPubB64, "app-dynamic", responseTimestamp, dynamicContext)
		if !ok {
			t.Fatalf("response encrypt failed: %s", encErr)
		}
		w.Header().Set("X-Timestamp", responseTimestamp)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(encrypted))
	}))
	defer server.Close()

	c := NewClient(XlmConfig{BaseUrl: server.URL, AppId: "app-dynamic", DeviceId: "d", EncryptionMode: "dynamic", ConsultKey: serverPubB64})
	result, body := c.send("POST", "/client/login", `{"authCode":"alice"}`, false)
	if result != ResultOk {
		t.Fatalf("send failed: %d %s", result, c.LastError())
	}
	if body != plaintext {
		t.Fatalf("expected decrypted response %s, got %s", plaintext, body)
	}
}

func TestDynamicGETSendsSignedResponsePubKey(t *testing.T) {
	serverPriv := make([]byte, 32)
	if _, err := rand.Read(serverPriv); err != nil {
		t.Fatalf("rand: %v", err)
	}
	serverPriv[0] &= 248
	serverPriv[31] &= 127
	serverPriv[31] |= 64
	serverPub, err := curve25519.X25519(serverPriv, curve25519.Basepoint)
	if err != nil {
		t.Fatalf("server pub: %v", err)
	}
	serverPubB64 := base64.StdEncoding.EncodeToString(serverPub)
	responseTimestamp := "1778061777"
	plaintext := `{"code":100,"data":{"value":"secret"}}`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		responsePub := r.Header.Get("X-Response-Pub-Key")
		if responsePub == "" {
			t.Fatalf("missing X-Response-Pub-Key")
		}
		if got := r.Header.Get("X-Version-ID"); got != "1.0.0" {
			t.Fatalf("unexpected X-Version-ID: %s", got)
		}
		if got := r.Header.Get("X-Client-Protocol"); got != clientProtocolV2 {
			t.Fatalf("unexpected protocol version: %s", got)
		}
		wantSign := calcSignV2(r.URL.Path, responsePub, r.Header.Get("X-Timestamp"), r.Header.Get("X-Nonce"), "version-secret")
		if got := r.Header.Get("X-Sign"); got != wantSign {
			t.Fatalf("X-Sign not bound to response key: got %s want %s", got, wantSign)
		}
		ok, encrypted, _, encErr := x25519EncryptV2(plaintext, responsePub, "app-dynamic-get", responseTimestamp, dynamicContext)
		if !ok {
			t.Fatalf("response encrypt failed: %s", encErr)
		}
		w.Header().Set("X-Timestamp", responseTimestamp)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(encrypted))
	}))
	defer server.Close()

	c := NewClient(XlmConfig{BaseUrl: server.URL, AppId: "app-dynamic-get", DeviceId: "d", EncryptionMode: "dynamic", ClientVersion: "1.0.0", ConsultKey: serverPubB64, VersionKey: "version-secret"})
	c.sessionTok.Set("session-token")
	result, body := c.send("GET", "/client/configs", "{}", true)
	if result != ResultOk {
		t.Fatalf("send failed: %d %s", result, c.LastError())
	}
	if body != plaintext {
		t.Fatalf("expected decrypted response %s, got %s", plaintext, body)
	}
}
