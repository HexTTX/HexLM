package xlm

import (
	"crypto/rand"
	"encoding/base64"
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
