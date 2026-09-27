package kit

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
)

// Card numbers are 20 Crockford Base32 symbols (no I, L, O or U) in four groups of five, about
// 100 bits of entropy. The number is never stored: it is HMAC-SHA256 of RedeemCodeID under the
// card derive key, so order pages can show it again while a stolen database yields none.
// RedeemCode.CodeHash and Credential.CardNumber both hold CardCodeHash of the normalized number.
const (
	cardCodeAlphabet  = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	cardCodeLength    = 20
	cardCodeGroupSize = 5
)

// ErrCardCodeInvalid rejects input that is not a well-formed card number.
var ErrCardCodeInvalid = errors.New("invalid card number")

// DeriveCardCode returns the grouped card number for a RedeemCode row.
func DeriveCardCode(redeemCodeID string) (string, error) {
	if strings.TrimSpace(redeemCodeID) == "" {
		return "", errors.New("redeem code id is empty")
	}
	key, err := cardDeriveKey()
	if err != nil {
		return "", err
	}
	defer zeroBytes(key)
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(redeemCodeID))
	return FormatCardCode(encodeCardSymbols(mac.Sum(nil))), nil
}

// encodeCardSymbols reads the first 100 bits of digest, five bits per symbol, most significant first.
func encodeCardSymbols(digest []byte) string {
	symbols := make([]byte, cardCodeLength)
	for index := range symbols {
		bit := index * 5
		// Two bytes always cover a 5-bit window; the digest is long enough for the last one.
		window := uint16(digest[bit/8])<<8 | uint16(digest[bit/8+1])
		symbols[index] = cardCodeAlphabet[(window>>(11-bit%8))&0x1f]
	}
	return string(symbols)
}

// FormatCardCode groups a normalized card number as XXXXX-XXXXX-XXXXX-XXXXX.
func FormatCardCode(normalized string) string {
	groups := make([]string, 0, cardCodeLength/cardCodeGroupSize)
	for start := 0; start < len(normalized); start += cardCodeGroupSize {
		end := min(start+cardCodeGroupSize, len(normalized))
		groups = append(groups, normalized[start:end])
	}
	return strings.Join(groups, "-")
}

// NormalizeCardCode strips hyphens and spaces and uppercases. Following Crockford decoding,
// O reads as 0 and I or L as 1; those letters never appear in an issued number, so the mapping
// only rescues typing mistakes and never changes the hash of a correctly typed number.
func NormalizeCardCode(input string) (string, error) {
	var builder strings.Builder
	for _, r := range strings.ToUpper(strings.TrimSpace(input)) {
		switch {
		case r == '-' || r == ' ':
			continue
		case r == 'O':
			r = '0'
		case r == 'I' || r == 'L':
			r = '1'
		}
		if r > 127 || !strings.ContainsRune(cardCodeAlphabet, r) {
			return "", ErrCardCodeInvalid
		}
		builder.WriteRune(r)
	}
	normalized := builder.String()
	if len(normalized) != cardCodeLength {
		return "", ErrCardCodeInvalid
	}
	return normalized, nil
}

// CardCodeHash is SHA-256 of a normalized card number, hex-encoded. It is a fast hash on
// purpose: the number is a high-entropy machine string, so a slow KDF would buy nothing.
func CardCodeHash(normalized string) string {
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}

// HashCardCode normalizes user input and returns its CodeHash.
func HashCardCode(input string) (string, error) {
	normalized, err := NormalizeCardCode(input)
	if err != nil {
		return "", err
	}
	return CardCodeHash(normalized), nil
}
