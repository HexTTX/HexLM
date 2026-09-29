package kit

import "crypto/rand"

// base58Alphabet leaves out 0, O, I and l so an identifier survives being read out or retyped.
const base58Alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"

// devFriendlyBodyLen gives 47 bits of entropy, enough for entities that never come near the
// birthday bound of about 13 million rows, such as software lines and versions.
const devFriendlyBodyLen = 8

// NewDevFriendlyID returns a developer-friendly identifier: the prefix and eight random Base58
// characters in two groups of four, such as "vr-8kQm-2xTz".
func NewDevFriendlyID(prefix string) string {
	body := randomBase58(devFriendlyBodyLen)
	return prefix + "-" + body[:4] + "-" + body[4:]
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
