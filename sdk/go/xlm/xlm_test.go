package xlm

import (
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"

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
	priv := make([]byte, 32)
	rand.Read(priv)
	priv[0] &= 248
	priv[31] &= 127
	priv[31] |= 64
	pub, _ := curve25519.X25519(priv, curve25519.Basepoint)

	// Use the generated public key as consult key
	ck := base64.StdEncoding.EncodeToString(pub)
	ok, enc, pk, err := x25519Encrypt("test-data", ck, "app", "ts", staticContext)
	if !ok {
		t.Fatalf("encrypt failed: %s", err)
	}
	ok, dec, _ := x25519Decrypt(enc, pk, ck, "app", "ts", staticContext)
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

func TestRequestSignMatchesBackendBlake3Contract(t *testing.T) {
	body := `{"authCode":"alice","password":"secret"}`
	got := calcSign("/client/login", body, "1778061600", "nonce123", "sign-secret")
	want := "69e23922b6af5322b02d975f613112d02de20d07cdeda8f0b9e4921cda1faa74"
	if got != want {
		t.Fatalf("unexpected sign: got %s want %s", got, want)
	}
}
