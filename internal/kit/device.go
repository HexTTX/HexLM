package kit

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
)

// ErrDeviceIDEmpty is a device identifier that is empty once trimmed.
var ErrDeviceIDEmpty = errors.New("device identifier is empty")

// DeviceFingerprint returns the peppered hash that Device.FingerprintHash stores for an opaque
// device identifier reported by a terminal. The raw identifier is never kept, and the same
// identifier maps to the same device on every line.
func DeviceFingerprint(reported string) (string, error) {
	reported = strings.TrimSpace(reported)
	if reported == "" {
		return "", ErrDeviceIDEmpty
	}
	pepper, err := passwordPepper()
	if err != nil {
		return "", err
	}
	defer zeroBytes(pepper)
	mac := hmac.New(sha256.New, pepper)
	_, _ = mac.Write([]byte("hexlm/device/v1\x00" + reported))
	return hex.EncodeToString(mac.Sum(nil)), nil
}
