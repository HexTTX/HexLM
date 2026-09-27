/******************************************************************************
 *  File: sdk/go/xlm/protocol.go
 *  Description: Client protocol v2 canonical field encoding and signing primitives for the Go SDK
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

package xlm

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
)

const clientProtocolV2 = "2"

// protocolV2Fields provides a canonical representation for security-sensitive
// client protocol fields. Length prefixes prevent concatenation ambiguity.
func protocolV2Fields(fields ...[]byte) []byte {
	total := 0
	for _, field := range fields {
		total += 4 + len(field)
	}

	encoded := make([]byte, 0, total)
	var length [4]byte
	for _, field := range fields {
		binary.BigEndian.PutUint32(length[:], uint32(len(field)))
		encoded = append(encoded, length[:]...)
		encoded = append(encoded, field...)
	}
	return encoded
}

func protocolV2AAD(mode, appID, timestamp, context string) []byte {
	return protocolV2Fields(
		[]byte("hexlm-client-protocol-v2"),
		[]byte("aead"),
		[]byte(mode),
		[]byte(appID),
		[]byte(timestamp),
		[]byte(context),
	)
}

func calcSignV2(path, body, timestamp, nonce, signKey string) string {
	mac := hmac.New(sha256.New, []byte(signKey))
	_, _ = mac.Write(protocolV2Fields(
		[]byte("hexlm-client-protocol-v2"),
		[]byte("request-sign"),
		[]byte(path),
		[]byte(body),
		[]byte(timestamp),
		[]byte(nonce),
	))
	return hex.EncodeToString(mac.Sum(nil))
}
