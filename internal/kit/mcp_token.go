package kit

import (
	"crypto/sha256"
	"encoding/hex"
)

// MCPTokenHash returns the one-way persistence identifier for an MCP bearer
// token. Callers must never store or log the token itself.
func MCPTokenHash(token string) string {
	digest := sha256.Sum256([]byte(token))
	return hex.EncodeToString(digest[:])
}
