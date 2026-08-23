/******************************************************************************
 *  File: internal/kit/mcp_token.go
 *  Description: Shared utilities for token, exposing MCPTokenHash
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-20
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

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
