package xlm

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
)

func hmacSha256Hex(key, message string) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(message))
	return hex.EncodeToString(mac.Sum(nil))
}

func calcSign(path, body, ts, nonce, signKey string) string {
	return hmacSha256Hex(signKey, path+body+ts+nonce)
}

func modeRequiresSign(encMode string) bool {
	return encMode != "" && encMode != "plain" && encMode != "stone"
}
