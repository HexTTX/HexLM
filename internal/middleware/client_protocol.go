/******************************************************************************
 *  File: internal/middleware/client_protocol.go
 *  Description: Client protocol v1/v2 request signing verification and lightweight encryption helpers
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-27
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package middleware

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"

	"golang.org/x/crypto/curve25519"
)

const (
	clientProtocolV1     = "1"
	clientProtocolV2     = "2"
	lwV2Context          = "HEXLM-LIGHTWEIGHT-AES-128-GCM"
	staticV2Context      = "HEXLM-STATIC-AES-128-GCM"
	dynamicV2Context     = "HEXLM-DYNAMIC-AES-128-GCM"
	protocolV2AADType    = "aead"
	protocolV2SignType   = "request-sign"
	protocolV2LightMode  = "lightweight"
	protocolV2X25519Mode = "x25519"
)

func normalizeClientProtocol(value string) (string, error) {
	switch value {
	case "", clientProtocolV1:
		return clientProtocolV1, nil
	case clientProtocolV2:
		return clientProtocolV2, nil
	default:
		return "", errors.New("不支持的客户端协议版本")
	}
}

func isClientProtocolV2(value string) bool {
	return value == clientProtocolV2
}

func protocolV2Fields(fields ...[]byte) []byte {
	var total int
	for _, field := range fields {
		if len(field) > int(^uint32(0)) || total > maxInt()-4-len(field) {
			return nil
		}
		total += 4 + len(field)
	}

	encoded := make([]byte, 0, total)
	var length [4]byte
	for _, field := range fields {
		// The range check above guarantees this narrowing conversion is safe.
		binary.BigEndian.PutUint32(length[:], uint32(len(field))) // #nosec G115 -- checked against MaxUint32 above
		encoded = append(encoded, length[:]...)
		encoded = append(encoded, field...)
	}
	return encoded
}

func maxInt() int {
	return int(^uint(0) >> 1)
}

func protocolV2AAD(mode, appID, timestamp, context string) []byte {
	return protocolV2Fields(
		[]byte("hexlm-client-protocol-v2"),
		[]byte(protocolV2AADType),
		[]byte(mode),
		[]byte(appID),
		[]byte(timestamp),
		[]byte(context),
	)
}

func verifyRequestSignV2(path string, body []byte, timestamp, nonce, signKey, providedSign string) bool {
	if signKey == "" || providedSign == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(signKey))
	structured := protocolV2Fields(
		[]byte("hexlm-client-protocol-v2"),
		[]byte(protocolV2SignType),
		[]byte(path),
		body,
		[]byte(timestamp),
		[]byte(nonce),
	)
	if structured == nil {
		return false
	}
	_, _ = mac.Write(structured)
	expected := hex.EncodeToString(mac.Sum(nil))
	return subtle.ConstantTimeCompare([]byte(expected), []byte(providedSign)) == 1
}

type clientProtocolSignInput struct {
	path           string
	body           []byte
	timestamp      string
	nonce          string
	signKey        string
	providedSign   string
	encryptionMode string
	protocol       string
	edPublicKey    []byte
}

func VerifyRequestSignWithProtocol(input clientProtocolSignInput) bool {
	if isClientProtocolV2(input.protocol) {
		return verifyRequestSignV2(input.path, input.body, input.timestamp, input.nonce, input.signKey, input.providedSign)
	}
	return verifyLegacyRequestSign(legacyRequestSignInput{
		path: input.path, body: input.body, timestamp: input.timestamp, nonce: input.nonce,
		signKey: input.signKey, providedSign: input.providedSign,
	})
}

func LightweightEncryptV2(plaintext []byte, versionKey, appID, timestamp string) ([]byte, error) {
	key, err := decodeLightweightKey(versionKey)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(deriveKeyFromBytes(key, lwV2Context, AESKeySize))
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return append(nonce, gcm.Seal(nil, nonce, plaintext, protocolV2AAD(protocolV2LightMode, appID, timestamp, lwV2Context))...), nil
}

func LightweightDecryptV2(data []byte, versionKey, appID, timestamp string) ([]byte, error) {
	key, err := decodeLightweightKey(versionKey)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(deriveKeyFromBytes(key, lwV2Context, AESKeySize))
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(data) < gcm.NonceSize()+gcm.Overhead() {
		return nil, ErrDataTooShort
	}
	return gcm.Open(nil, data[:gcm.NonceSize()], data[gcm.NonceSize():], protocolV2AAD(protocolV2LightMode, appID, timestamp, lwV2Context))
}

func decodeLightweightKey(versionKey string) ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(versionKey)
	if err != nil {
		return nil, fmt.Errorf("解码版本密钥失败: %w", err)
	}
	if len(key) < 16 {
		return nil, errors.New("版本密钥长度不足")
	}
	return key, nil
}

func x25519EncryptV2(plaintext []byte, peerPublicKey, appID, timestamp, context string) ([]byte, error) {
	peerPublicKeyBytes, err := base64.StdEncoding.DecodeString(peerPublicKey)
	if err != nil {
		return nil, fmt.Errorf("解码客户端公钥失败: %w", err)
	}
	if len(peerPublicKeyBytes) != 32 {
		return nil, errors.New("客户端公钥长度错误")
	}

	var ephemeralPriv, ephemeralPub [32]byte
	if _, err := rand.Read(ephemeralPriv[:]); err != nil {
		return nil, err
	}
	curve25519.ScalarBaseMult(&ephemeralPub, &ephemeralPriv)
	sharedSecret, err := curve25519.X25519(ephemeralPriv[:], peerPublicKeyBytes)
	if err != nil {
		return nil, fmt.Errorf("协商协议密钥失败: %w", err)
	}
	block, err := aes.NewCipher(deriveKeyFromBytes(sharedSecret, context, AESKeySize))
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	result := append(ephemeralPub[:], nonce...)
	return append(result, gcm.Seal(nil, nonce, plaintext, protocolV2AAD(protocolV2X25519Mode, appID, timestamp, context))...), nil
}

func x25519DecryptV2(data []byte, privateKey, appID, timestamp, context string) ([]byte, []byte, []byte, error) {
	if len(data) < 32+AESNonceSize+16 {
		return nil, nil, nil, ErrDataTooShort
	}
	privateKeyBytes, err := base64.StdEncoding.DecodeString(privateKey)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("解码服务端私钥失败: %w", err)
	}
	if len(privateKeyBytes) != 32 {
		return nil, nil, nil, errors.New("服务端私钥长度错误")
	}
	peerPublicKey := data[:32]
	nonce := data[32 : 32+AESNonceSize]
	sharedSecret, err := curve25519.X25519(privateKeyBytes, peerPublicKey)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("协商协议密钥失败: %w", err)
	}
	block, err := aes.NewCipher(deriveKeyFromBytes(sharedSecret, context, AESKeySize))
	if err != nil {
		return nil, nil, nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, nil, err
	}
	plain, err := gcm.Open(nil, nonce, data[32+AESNonceSize:], protocolV2AAD(protocolV2X25519Mode, appID, timestamp, context))
	if err != nil {
		return nil, nil, nil, err
	}
	return plain, sharedSecret, peerPublicKey, nil
}

func DynamicEncryptV2(plaintext []byte, clientEphemeralPubKey, appID, timestamp string) ([]byte, error) {
	return x25519EncryptV2(plaintext, clientEphemeralPubKey, appID, timestamp, dynamicV2Context)
}

func StaticEncryptV2(plaintext []byte, clientPublicKey, appID, timestamp string) ([]byte, error) {
	return x25519EncryptV2(plaintext, clientPublicKey, appID, timestamp, staticV2Context)
}

func StaticDecryptV2(data []byte, serverPrivateKey, appID, timestamp string) ([]byte, error) {
	plain, _, _, err := x25519DecryptV2(data, serverPrivateKey, appID, timestamp, staticV2Context)
	return plain, err
}

func DynamicDecryptV2(data []byte, serverPrivateKey, appID, timestamp string) (*DynamicDecryptResult, error) {
	plain, sharedSecret, clientPublicKey, err := x25519DecryptV2(data, serverPrivateKey, appID, timestamp, dynamicV2Context)
	if err != nil {
		return nil, err
	}
	return &DynamicDecryptResult{Plaintext: plain, SharedSecret: sharedSecret, ClientPubKey: clientPublicKey}, nil
}

func DynamicEncryptReuseV2(plaintext, sharedSecret []byte, appID, timestamp string) ([]byte, error) {
	block, err := aes.NewCipher(deriveKeyFromBytes(sharedSecret, dynamicV2Context, AESKeySize))
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return append(nonce, gcm.Seal(nil, nonce, plaintext, protocolV2AAD(protocolV2X25519Mode, appID, timestamp, dynamicV2Context))...), nil
}
