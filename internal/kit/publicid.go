package kit

import (
	"crypto/rand"
	"crypto/sha256"
)

// base58Alphabet leaves out 0, O, I and l so an identifier survives being read out or retyped.
const base58Alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"

// devFriendlyBodyLen gives 47 bits of entropy, enough for entities that never come near the
// birthday bound of about 13 million rows, such as software lines and versions.
const devFriendlyBodyLen = 8

// protocolBodyLen gives about 94 bits of entropy, for entities that grow with traffic, such as
// purchases, and whose identifier alone opens a page.
const protocolBodyLen = 16

// displayCodeLen is the length of the short code people read out to find a record.
const displayCodeLen = 8

// NewDevFriendlyID returns a developer-friendly identifier: the prefix and eight random Base58
// characters in two groups of four, such as "vr-8kQm-2xTz".
func NewDevFriendlyID(prefix string) string {
	body := randomBase58(devFriendlyBodyLen)
	return prefix + "-" + body[:4] + "-" + body[4:]
}

// NewProtocolID returns a protocol-only identifier: the prefix and sixteen random Base58
// characters with no separator, stored and sent as is; pages that show it group it themselves.
func NewProtocolID(prefix string) string {
	return prefix + randomBase58(protocolBodyLen)
}

// DisplayCodeOf derives the eight-character Base58 code people read out for an identifier from
// its SHA-256. Codes may collide, so a lookup by code is always narrowed by its line as well.
func DisplayCodeOf(id string) string {
	out := make([]byte, 0, displayCodeLen)
	sum := sha256.Sum256([]byte(id))
	for len(out) < displayCodeLen {
		for _, b := range sum {
			if b < 4*58 && len(out) < displayCodeLen {
				out = append(out, base58Alphabet[b%58])
			}
		}
		sum = sha256.Sum256(sum[:])
	}
	return string(out)
}

func randomBase58(n int) string {
	out := make([]byte, 0, n)
	buf := make([]byte, 2*n)
	for len(out) < n {
		_, _ = rand.Read(buf)
		for _, b := range buf {
			// Bytes from 232 up are dropped so every character is equally likely.
			if b < 4*58 && len(out) < n {
				out = append(out, base58Alphabet[b%58])
			}
		}
	}
	return string(out)
}
