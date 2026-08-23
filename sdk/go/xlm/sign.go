/******************************************************************************
 *  File: sdk/go/xlm/sign.go
 *  Description: xlm module for signature, with helper functions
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
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"

	"github.com/zeebo/blake3"
)

func hmacSha256Hex(key, message string) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(message))
	return hex.EncodeToString(mac.Sum(nil))
}

func blake3Hex(message string) string {
	sum := blake3.Sum256([]byte(message))
	return hex.EncodeToString(sum[:])
}

func calcSign(path, body, ts, nonce, signKey string) string {
	return blake3Hex(path + body + ts + nonce + signKey)
}

func modeRequiresSign(encMode string) bool {
	return encMode != "" && encMode != "plain" && encMode != "stone"
}
