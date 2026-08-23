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
	lwContext   = "HEXLM-LIGHTWEIGHT-XOR"
	lwNonceSize = 16
	lwBlockSize = 32
)

func isLightweight(mode string) bool { return mode == "lightweight" }

func lightweightEncrypt(plaintext, versionKey string) (bool, string, string) {
	key, err := base64.StdEncoding.DecodeString(versionKey)
	if err != nil || len(key) < 16 {
		return false, "", "invalid version key"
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
		return false, "", "invalid version key"
	}
	data, err := base64.StdEncoding.DecodeString(encrypted)
	if err != nil || len(data) < lwNonceSize+1 {
		return false, "", "invalid ciphertext"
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
		return nil, "", "x25519 failed"
	}
	return priv, base64.StdEncoding.EncodeToString(pub), ""
}

func x25519Encrypt(plaintext, consultKey, appId, timestamp, ctx string) (bool, string, []byte, string) {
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
		return false, "", nil, "x25519 failed"
	}
	shared, err := curve25519.X25519(ephPriv, serverPub)
	if err != nil {
		return false, "", nil, "x25519 failed"
	}
	aesKey := deriveAesKey(shared, ctx)
	nonce := make([]byte, gcmNonceSize)
	rand.Read(nonce)
	block, _ := aes.NewCipher(aesKey)
	gcm, _ := cipher.NewGCM(block)
	aad := []byte(appId + timestamp)
	ciphertext := gcm.Seal(nil, nonce, []byte(plaintext), aad)
	payload := append(ephPub, nonce...)
	payload = append(payload, ciphertext...)
	return true, base64.StdEncoding.EncodeToString(payload), ephPriv, ""
}

func x25519Decrypt(encrypted string, privKey []byte, consultKey, appId, timestamp, ctx string) (bool, string, string) {
	data, err := base64.StdEncoding.DecodeString(encrypted)
	if err != nil || len(data) < pubKeySize+gcmNonceSize+gcmTagSize {
		return false, "", "invalid ciphertext"
	}
	peerPub := data[:pubKeySize]
	nonce := data[pubKeySize : pubKeySize+gcmNonceSize]
	ciphertext := data[pubKeySize+gcmNonceSize:]
	shared, err := curve25519.X25519(privKey, peerPub)
	if err != nil {
		return false, "", "x25519 failed"
	}
	aesKey := deriveAesKey(shared, ctx)
	block, _ := aes.NewCipher(aesKey)
	gcm, _ := cipher.NewGCM(block)
	aad := []byte(appId + timestamp)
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
