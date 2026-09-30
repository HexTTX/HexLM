package kit

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
)

// OpDigest returns the keyed digest an idempotency record keeps of a request. It is keyed with
// the server pepper rather than a plain hash: a request may carry a password, and the record
// sits in the cache for a whole retention period, where a plain hash could be guessed offline.
func OpDigest(parts ...[]byte) (string, error) {
	pepper, err := passwordPepper()
	if err != nil {
		return "", err
	}
	defer zeroBytes(pepper)
	mac := hmac.New(sha256.New, pepper)
	_, _ = mac.Write([]byte("hexlm/op/v1\x00"))
	for _, part := range parts {
		_, _ = mac.Write(part)
	}
	return hex.EncodeToString(mac.Sum(nil)), nil
}
