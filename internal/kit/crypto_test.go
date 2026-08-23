/******************************************************************************
 *  File: internal/kit/crypto_test.go
 *  Description: Unit tests for crypto module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package kit

import (
	"encoding/base64"
	"strings"
	"testing"
)

// 注意：crypto_test.go 中的测试涉及 Argon2id 主密钥派生（64MB / 3 iter），
// 单次约 100ms。第一次调用会缓存主密钥，后续调用直接复用。

func TestEncryptKeyRoundTrip(t *testing.T) {
	// 预热缓存
	ClearMasterKeyCache()

	cases := []string{
		"",
		"hello",
		"short",
		"a key with spaces and 中文字符",
		strings.Repeat("x", 1024),
	}

	for _, plain := range cases {
		ciphertext, err := EncryptKey(plain)
		if err != nil {
			t.Fatalf("EncryptKey(%q) error: %v", plain, err)
		}

		// 空串应该返回空串而不是带 nonce 的 base64
		if plain == "" {
			if ciphertext != "" {
				t.Fatalf("EncryptKey(\"\") want empty, got %q", ciphertext)
			}
			continue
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
	// 同一明文加密两次，因为 nonce 随机，密文应当不同
	const plain = "same-plaintext"
	c1, err := EncryptKey(plain)
	if err != nil {
		t.Fatalf("EncryptKey err: %v", err)
	}
	c2, err := EncryptKey(plain)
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

func TestEncryptKeyWithSaltRoundTrip(t *testing.T) {
	const salt = "test-salt-1"
	t.Setenv("HEXLM_INSTANCE_ID", "instance-a")
	ciphertext, err := EncryptKeyWithSalt("hello", salt)
	if err != nil {
		t.Fatalf("EncryptKeyWithSalt err: %v", err)
	}
	t.Setenv("HEXLM_INSTANCE_ID", "instance-b")
	got, err := DecryptKeyWithSalt(ciphertext, salt)
	if err != nil {
		t.Fatalf("DecryptKeyWithSalt err: %v", err)
	}
	if got != "hello" {
		t.Fatalf("want %q, got %q", "hello", got)
	}
}

func TestDecryptKeyWithSaltRejectsWrongSalt(t *testing.T) {
	ciphertext, err := EncryptKeyWithSalt("secret", "salt-A")
	if err != nil {
		t.Fatalf("EncryptKeyWithSalt err: %v", err)
	}
	if _, err := DecryptKeyWithSalt(ciphertext, "salt-B"); err == nil {
		t.Fatalf("expected decryption with wrong salt to fail")
	}
}

func TestEncryptDecryptKeyEmptyShortCircuits(t *testing.T) {
	if got, err := EncryptKeyWithSalt("", "any"); err != nil || got != "" {
		t.Fatalf("EncryptKeyWithSalt(\"\") want \"\", nil; got %q, %v", got, err)
	}
	if got, err := DecryptKeyWithSalt("", "any"); err != nil || got != "" {
		t.Fatalf("DecryptKeyWithSalt(\"\") want \"\", nil; got %q, %v", got, err)
	}
	if got, err := EncryptKey(""); err != nil || got != "" {
		t.Fatalf("EncryptKey(\"\") want \"\", nil; got %q, %v", got, err)
	}
	if got, err := DecryptKey(""); err != nil || got != "" {
		t.Fatalf("DecryptKey(\"\") want \"\", nil; got %q, %v", got, err)
	}
}

func TestGenerateRandomKey(t *testing.T) {
	cases := []int{1, 16, 32, 64}
	for _, n := range cases {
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

	// 同一长度连续生成应该几乎不可能产生相同结果
	a, _ := GenerateRandomKey(32)
	b, _ := GenerateRandomKey(32)
	if a == b {
		t.Fatalf("two random keys should differ, both = %q", a)
	}
	if _, err := GenerateRandomKey(-1); err == nil {
		t.Fatal("expected negative key length to return an error")
	}
}

func TestGenerateMasterSaltAndValidate(t *testing.T) {
	salt, err := GenerateMasterSalt()
	if err != nil {
		t.Fatalf("GenerateMasterSalt err: %v", err)
	}
	if err := ValidateMasterSalt(salt); err != nil {
		t.Fatalf("ValidateMasterSalt rejected freshly generated salt: %v", err)
	}

	// 合法但不是 base64 的字符串应被拒绝
	if err := ValidateMasterSalt("!!!not base64!!!"); err == nil {
		t.Fatalf("expected ValidateMasterSalt to reject non-base64 input")
	}

	// 长度不足应被拒绝
	if err := ValidateMasterSalt(base64.StdEncoding.EncodeToString([]byte{1, 2})); err == nil {
		t.Fatalf("expected ValidateMasterSalt to reject too-short salt")
	}
	if err := ValidateMasterSalt(base64.StdEncoding.EncodeToString(make([]byte, 12))); err == nil {
		t.Fatalf("expected ValidateMasterSalt to measure decoded bytes")
	}
}

func TestRotateMasterKeyValidatesArguments(t *testing.T) {
	good, _ := GenerateMasterSalt()
	if err := RotateMasterKey("bad", good); err == nil {
		t.Fatalf("expected error for invalid old salt")
	}
	if err := RotateMasterKey(good, "bad"); err == nil {
		t.Fatalf("expected error for invalid new salt")
	}
	if err := RotateMasterKey(good, good); err == nil {
		t.Fatal("expected valid rotation arguments to be rejected until persistent re-encryption is implemented")
	}
}

func TestRotateMasterKeyDoesNotReencryptExistingCiphertextYet(t *testing.T) {
	oldSalt, err := GenerateMasterSalt()
	if err != nil {
		t.Fatalf("GenerateMasterSalt old err: %v", err)
	}
	newSalt, err := GenerateMasterSalt()
	if err != nil {
		t.Fatalf("GenerateMasterSalt new err: %v", err)
	}

	ciphertext, err := EncryptKeyWithSalt("app-secret", oldSalt)
	if err != nil {
		t.Fatalf("EncryptKeyWithSalt err: %v", err)
	}

	if err := RotateMasterKey(oldSalt, newSalt); err == nil {
		t.Fatal("expected incomplete master-key rotation to return an error")
	}

	if _, err := DecryptKeyWithSalt(ciphertext, newSalt); err == nil {
		t.Fatalf("expected old ciphertext to remain unreadable with new salt until DB re-encryption is implemented")
	}
	got, err := DecryptKeyWithSalt(ciphertext, oldSalt)
	if err != nil {
		t.Fatalf("DecryptKeyWithSalt old salt err: %v", err)
	}
	if got != "app-secret" {
		t.Fatalf("want %q, got %q", "app-secret", got)
	}
}

func TestValidateConfiguredMasterSaltRejectsMissingAndDevelopmentValues(t *testing.T) {
	t.Setenv("HEXLM_MASTER_SALT", "")
	if err := ValidateConfiguredMasterSalt(); err == nil {
		t.Fatal("expected missing master salt to be rejected")
	}

	t.Setenv("HEXLM_MASTER_SALT", developmentMasterSalt)
	if err := ValidateConfiguredMasterSalt(); err == nil {
		t.Fatal("expected development master salt to be rejected")
	}

	salt, err := GenerateMasterSalt()
	if err != nil {
		t.Fatalf("GenerateMasterSalt err: %v", err)
	}
	t.Setenv("HEXLM_MASTER_SALT", salt)
	if err := ValidateConfiguredMasterSalt(); err != nil {
		t.Fatalf("expected generated master salt to be accepted: %v", err)
	}
}

func TestClearMasterKeyCacheForcesRederivation(t *testing.T) {
	k1, err := GetMasterKey()
	if err != nil {
		t.Fatalf("GetMasterKey err: %v", err)
	}
	ClearMasterKeyCache()
	k2, err := GetMasterKey()
	if err != nil {
		t.Fatalf("GetMasterKey after clear err: %v", err)
	}
	// 同一盐值派生出的主密钥应当是确定性的
	if string(k1) != string(k2) {
		t.Fatalf("master key changed after clear without salt change")
	}
}
