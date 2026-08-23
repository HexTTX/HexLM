/******************************************************************************
 *  File: api/random.go
 *  Description: HTTP API handlers for random, with helper functions
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-06-30
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package api

import (
	"crypto/rand"
	"encoding/hex"
	"io"
)

var randomReader io.Reader = rand.Reader

func generateRandomHex(bytesLen int) (string, error) {
	bytes := make([]byte, bytesLen)
	if _, err := io.ReadFull(randomReader, bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}
