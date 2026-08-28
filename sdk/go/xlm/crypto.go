/******************************************************************************
 *  File: sdk/go/xlm/crypto.go
 *  Description: xlm module for cryptography, with helper functions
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
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"

	"github.com/zeebo/blake3"
	"golang.org/x/crypto/curve25519"
)

// ── Lightweight (Blake3 derive-key based KDF) ──

const (
	lwContext                  = "HEXLM-LIGHTWEIGHT-XOR"
	lwNonceSize                = 16
	lwBlockSize                = 32
	lwV2Context                = "HEXLM-LIGHTWEIGHT-AES-128-GCM"
	errInvalidVersionKey       = "invalid version key"
	errInvalidCiphertext       = "invalid ciphertext"
	errLightweightCipherFailed = "lightweight cipher failed"
	errX25519Failed            = "x25519 failed"
)

func isLightweight(mode string) bool { return mode == "lightweight" }

func lightweightEncrypt(plaintext, versionKey string) (bool, string, string) {
	key, err := base64.StdEncoding.DecodeString(versionKey)
	if err != nil || len(key) < 16 {
		return false, "", errInvalidVersionKey
	}
	key16 := key[:16]
	nonce := make([]byte, lwNonceSize)
	rand.Read(nonce)
	plain := []byte(plaintext)
	stream := deriveKeyStream(key16, nonce, len(plain))
	cipher := make([]byte, len(plain))
	for i := range plain {
		cipher[i] = plain[i] ^ stream[i]
	}
	payload := append(nonce, cipher...)
	return true, base64.StdEncoding.EncodeToString(payload), ""
}

func lightweightDecrypt(encrypted, versionKey string) (bool, string, string) {
	key, err := base64.StdEncoding.DecodeString(versionKey)
	if err != nil || len(key) < 16 {
		return false, "", errInvalidVersionKey
	}
	data, err := base64.StdEncoding.DecodeString(encrypted)
	if err != nil || len(data) < lwNonceSize+1 {
		return false, "", errInvalidCiphertext
	}
	key16 := key[:16]
	nonce := data[:lwNonceSize]
	cipher := data[lwNonceSize:]
	stream := deriveKeyStream(key16, nonce, len(cipher))
	plain := make([]byte, len(cipher))
	for i := range cipher {
		plain[i] = cipher[i] ^ stream[i]
	}
	return true, string(plain), ""
}

func lightweightEncryptV2(plaintext, versionKey, appID, timestamp string) (bool, string, string) {
	key, err := base64.StdEncoding.DecodeString(versionKey)
	if err != nil || len(key) < 16 {
		return false, "", errInvalidVersionKey
	}

	block, err := aes.NewCipher(deriveKeyV2(key, lwV2Context))
	if err != nil {
		return false, "", errLightweightCipherFailed
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return false, "", errLightweightCipherFailed
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return false, "", "lightweight random failed"
	}
	payload := append(nonce, gcm.Seal(nil, nonce, []byte(plaintext), protocolV2AAD("lightweight", appID, timestamp, lwV2Context))...)
	return true, base64.StdEncoding.EncodeToString(payload), ""
}

func lightweightDecryptV2(encrypted, versionKey, appID, timestamp string) (bool, string, string) {
	key, err := base64.StdEncoding.DecodeString(versionKey)
	if err != nil || len(key) < 16 {
		return false, "", errInvalidVersionKey
	}
	data, err := base64.StdEncoding.DecodeString(encrypted)
	if err != nil {
		return false, "", errInvalidCiphertext
	}
	block, err := aes.NewCipher(deriveKeyV2(key, lwV2Context))
	if err != nil {
		return false, "", errLightweightCipherFailed
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return false, "", errLightweightCipherFailed
	}
	if len(data) < gcm.NonceSize()+gcm.Overhead() {
		return false, "", errInvalidCiphertext
	}
	plain, err := gcm.Open(nil, data[:gcm.NonceSize()], data[gcm.NonceSize():], protocolV2AAD("lightweight", appID, timestamp, lwV2Context))
	if err != nil {
		return false, "", "lightweight decrypt failed"
	}
	return true, string(plain), ""
}

func deriveKeyStream(key16, nonce []byte, needed int) []byte {
	material := append(append([]byte{}, key16...), nonce...)
	hasher := blake3.NewDeriveKey(lwContext)
	_, _ = hasher.Write(material)
	result := make([]byte, needed)
	_, _ = hasher.Digest().Read(result)
	return result
}

// ── Static / Dynamic (X25519 + AES-128-GCM) ──

const (
	staticContext  = "HEXLM-STATIC-AES-128-GCM"
	dynamicContext = "HEXLM-DYNAMIC-AES-128-GCM"
	pubKeySize     = 32
	gcmNonceSize   = 12
	gcmTagSize     = 16
)

func isStatic(mode string) bool  { return mode == "static" }
func isDynamic(mode string) bool { return mode == "dynamic" }

func validateConsultKey(ck string) bool {
	if ck == "" {
		return false
	}
	b, err := base64.StdEncoding.DecodeString(ck)
	return err == nil && len(b) == pubKeySize
}

func x25519KeyPair() ([]byte, string, string) {
	priv := make([]byte, pubKeySize)
	if _, err := rand.Read(priv); err != nil {
		return nil, "", "x25519 random failed"
	}
	priv[0] &= 248
	priv[31] &= 127
	priv[31] |= 64
	pub, err := curve25519.X25519(priv, curve25519.Basepoint)
	if err != nil {
		return nil, "", errX25519Failed
	}
	return priv, base64.StdEncoding.EncodeToString(pub), ""
}

func x25519Encrypt(plaintext, consultKey, appId, timestamp, ctx string) (bool, string, []byte, string) {
	return x25519EncryptWithProtocol(plaintext, consultKey, appId, timestamp, ctx, false)
}

func x25519EncryptV2(plaintext, consultKey, appID, timestamp, context string) (bool, string, []byte, string) {
	return x25519EncryptWithProtocol(plaintext, consultKey, appID, timestamp, context, true)
}

func x25519EncryptWithProtocol(plaintext, consultKey, appID, timestamp, context string, protocolV2 bool) (bool, string, []byte, string) {
	serverPub, err := base64.StdEncoding.DecodeString(consultKey)
	if err != nil || len(serverPub) != pubKeySize {
		return false, "", nil, "invalid consult key"
	}
	ephPriv := make([]byte, pubKeySize)
	rand.Read(ephPriv)
	ephPriv[0] &= 248
	ephPriv[31] &= 127
	ephPriv[31] |= 64
	ephPub, err := curve25519.X25519(ephPriv, curve25519.Basepoint)
	if err != nil {
		return false, "", nil, errX25519Failed
	}
	shared, err := curve25519.X25519(ephPriv, serverPub)
	if err != nil {
		return false, "", nil, errX25519Failed
	}
	aesKey := deriveAesKey(shared, context)
	nonce := make([]byte, gcmNonceSize)
	rand.Read(nonce)
	block, _ := aes.NewCipher(aesKey)
	gcm, _ := cipher.NewGCM(block)
	aad := []byte(appID + timestamp)
	if protocolV2 {
		aad = protocolV2AAD("x25519", appID, timestamp, context)
	}
	ciphertext := gcm.Seal(nil, nonce, []byte(plaintext), aad)
	payload := append(ephPub, nonce...)
	payload = append(payload, ciphertext...)
	return true, base64.StdEncoding.EncodeToString(payload), ephPriv, ""
}

func x25519Decrypt(encrypted string, privKey []byte, consultKey, appId, timestamp, ctx string) (bool, string, string) {
	return x25519DecryptWithProtocol(encrypted, privKey, consultKey, appId, timestamp, ctx, false)
}

func x25519DecryptV2(encrypted string, privKey []byte, consultKey, appID, timestamp, context string) (bool, string, string) {
	return x25519DecryptWithProtocol(encrypted, privKey, consultKey, appID, timestamp, context, true)
}

func x25519DecryptWithProtocol(encrypted string, privKey []byte, consultKey, appID, timestamp, context string, protocolV2 bool) (bool, string, string) {
	data, err := base64.StdEncoding.DecodeString(encrypted)
	if err != nil || len(data) < pubKeySize+gcmNonceSize+gcmTagSize {
		return false, "", errInvalidCiphertext
	}
	peerPub := data[:pubKeySize]
	nonce := data[pubKeySize : pubKeySize+gcmNonceSize]
	ciphertext := data[pubKeySize+gcmNonceSize:]
	shared, err := curve25519.X25519(privKey, peerPub)
	if err != nil {
		return false, "", errX25519Failed
	}
	aesKey := deriveAesKey(shared, context)
	block, _ := aes.NewCipher(aesKey)
	gcm, _ := cipher.NewGCM(block)
	aad := []byte(appID + timestamp)
	if protocolV2 {
		aad = protocolV2AAD("x25519", appID, timestamp, context)
	}
	plain, err := gcm.Open(nil, nonce, ciphertext, aad)
	if err != nil {
		return false, "", "aes-gcm decrypt failed"
	}
	return true, string(plain), ""
}

func deriveAesKey(shared []byte, ctx string) []byte {
	mac := hmac.New(sha256.New, shared)
	mac.Write([]byte(ctx))
	return mac.Sum(nil)[:16]
}

func deriveKeyV2(secret []byte, context string) []byte {
	hasher := blake3.NewDeriveKey(context)
	_, _ = hasher.Write(secret)
	key := make([]byte, 16)
	_, _ = hasher.Digest().Read(key)
	return key
}
