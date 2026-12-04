package kit

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func TestEncryptKeyRoundTrip(t *testing.T) {
	for _, plain := range []string{"hello", "a key with spaces and 中文字符", strings.Repeat("x", 1024)} {
		ciphertext, err := EncryptKey(plain)
		if err != nil {
			t.Fatalf("EncryptKey(%q) error: %v", plain, err)
		}
		got, err := DecryptKey(ciphertext)
		if err != nil {
			t.Fatalf("DecryptKey error: %v", err)
		}
		if got != plain {
			t.Fatalf("round trip mismatch: want %q, got %q", plain, got)
		}
	}
}

func TestEncryptKeyProducesUniqueCiphertexts(t *testing.T) {
	c1, err := EncryptKey("same-plaintext")
	if err != nil {
		t.Fatalf("EncryptKey err: %v", err)
	}
	c2, err := EncryptKey("same-plaintext")
	if err != nil {
		t.Fatalf("EncryptKey err: %v", err)
	}
	if c1 == c2 {
		t.Fatalf("expected different ciphertexts due to random nonce, got identical %q", c1)
	}
}

func TestDecryptKeyRejectsCorrupt(t *testing.T) {
	cases := map[string]string{
		"non-base64":      "!!!not base64!!!",
		"too short":       base64.StdEncoding.EncodeToString([]byte{1, 2, 3}),
		"tampered cipher": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
	}
	for name, bad := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := DecryptKey(bad); err == nil {
				t.Fatalf("DecryptKey(%q) expected error, got nil", bad)
			}
		})
	}
}

func TestEncryptDecryptKeyEmptyShortCircuits(t *testing.T) {
	if got, err := EncryptKey(""); err != nil || got != "" {
		t.Fatalf("EncryptKey(\"\") want \"\", nil; got %q, %v", got, err)
	}
	if got, err := DecryptKey(""); err != nil || got != "" {
		t.Fatalf("DecryptKey(\"\") want \"\", nil; got %q, %v", got, err)
	}
}

func TestEncryptKeyFailsWithoutServerSecrets(t *testing.T) {
	ciphertext, err := EncryptKey("before")
	if err != nil {
		t.Fatalf("EncryptKey err: %v", err)
	}
	withoutServerSecrets(t)
	if _, err := EncryptKey("value"); !errors.Is(err, ErrServerSecretsNotLoaded) {
		t.Fatalf("EncryptKey without secrets: want ErrServerSecretsNotLoaded, got %v", err)
	}
	if _, err := DecryptKey(ciphertext); !errors.Is(err, ErrServerSecretsNotLoaded) {
		t.Fatalf("DecryptKey without secrets: want ErrServerSecretsNotLoaded, got %v", err)
	}
}

func TestDecryptKeyRejectsCiphertextFromOtherSecrets(t *testing.T) {
	ciphertext, err := EncryptKey("secret")
	if err != nil {
		t.Fatalf("EncryptKey err: %v", err)
	}
	useFreshServerSecrets(t)
	if _, err := DecryptKey(ciphertext); err == nil {
		t.Fatal("ciphertext sealed under other secrets must not decrypt")
	}
}

func TestGenerateRandomKey(t *testing.T) {
	for _, n := range []int{1, 16, 32, 64} {
		key, err := GenerateRandomKey(n)
		if err != nil {
			t.Fatalf("GenerateRandomKey(%d) err: %v", n, err)
		}
		decoded, err := base64.StdEncoding.DecodeString(key)
		if err != nil {
			t.Fatalf("returned key not valid base64: %v", err)
		}
		if len(decoded) != n {
			t.Fatalf("want %d decoded bytes, got %d", n, len(decoded))
		}
	}
	a, _ := GenerateRandomKey(32)
	b, _ := GenerateRandomKey(32)
	if a == b {
		t.Fatalf("two random keys should differ, both = %q", a)
	}
	if _, err := GenerateRandomKey(-1); err == nil {
		t.Fatal("expected negative key length to return an error")
	}
}

func TestEncryptBoundKeyPreventsCrossContextSubstitutionAndReadsLegacy(t *testing.T) {
	sealed, err := EncryptBoundKey("merchant-private-key", "merchant_config", "mc-001", "merchant_key")
	if err != nil {
		t.Fatalf("EncryptBoundKey err: %v", err)
	}
	got, err := DecryptBoundKey(sealed, "merchant_config", "mc-001", "merchant_key")
	if err != nil || got != "merchant-private-key" {
		t.Fatalf("DecryptBoundKey exact context: got (%q, %v)", got, err)
	}
	if _, err := DecryptBoundKey(sealed, "merchant_config", "mc-001", "api_v3_key"); err == nil {
		t.Fatal("cross-column ciphertext substitution must fail")
	}
	if _, err := DecryptBoundKey(sealed, "merchant_config", "mc-002", "merchant_key"); err == nil {
		t.Fatal("cross-row ciphertext substitution must fail")
	}
	if _, err := DecryptBoundKey(sealed, "sender_config", "mc-001", "merchant_key"); err == nil {
		t.Fatal("cross-domain ciphertext substitution must fail")
	}

	legacy, err := EncryptKey("legacy-secret")
	if err != nil {
		t.Fatalf("EncryptKey err: %v", err)
	}
	gotLegacy, err := DecryptBoundKey(legacy, "merchant_config", "mc-001", "merchant_key")
	if err != nil || gotLegacy != "legacy-secret" {
		t.Fatalf("DecryptBoundKey legacy fallback: got (%q, %v)", gotLegacy, err)
	}
}
