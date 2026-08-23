/******************************************************************************
 *  File: internal/middleware/request_body_limit.go
 *  Description: HTTP middleware for rate limit, exposing RequestBodyLimit, JSONRequestBodyLimit
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-19
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package middleware

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

const DefaultJSONRequestBodyLimit int64 = 10 << 20

// MaxBufferedJSONRequestBodyLimit bounds the heap allocation used by the
// pre-handler JSON buffering path when a route supplies an oversized limit.
const MaxBufferedJSONRequestBodyLimit int64 = 64 << 20

// RequestBodyLimit wraps a route group's body before its handlers parse it.
func RequestBodyLimit(maxBytes int64) gin.HandlerFunc {
	maxBytes = effectiveRequestBodyLimit(maxBytes)
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		c.Next()
	}
}

// JSONRequestBodyLimit rejects oversized JSON before any binding handler runs.
func JSONRequestBodyLimit(maxBytes int64) gin.HandlerFunc {
	maxBytes = effectiveJSONRequestBodyLimit(maxBytes)
	return func(c *gin.Context) {
		if !strings.HasPrefix(strings.ToLower(c.GetHeader("Content-Type")), "application/json") {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
			c.Next()
			return
		}
		if c.Request.ContentLength > maxBytes {
			c.AbortWithStatus(http.StatusRequestEntityTooLarge)
			return
		}

		limitedBody := http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		body, err := io.ReadAll(limitedBody)
		_ = limitedBody.Close()
		if err != nil {
			var maxBytesError *http.MaxBytesError
			if errors.As(err, &maxBytesError) {
				c.AbortWithStatus(http.StatusRequestEntityTooLarge)
				return
			}
			c.AbortWithStatus(http.StatusBadRequest)
			return
		}

		c.Request.Body = io.NopCloser(bytes.NewReader(body))
		c.Next()
	}
}

func effectiveJSONRequestBodyLimit(maxBytes int64) int64 {
	maxBytes = effectiveRequestBodyLimit(maxBytes)
	if maxBytes > MaxBufferedJSONRequestBodyLimit {
		return MaxBufferedJSONRequestBodyLimit
	}
	return maxBytes
}

func effectiveRequestBodyLimit(maxBytes int64) int64 {
	if maxBytes <= 0 {
		return DefaultJSONRequestBodyLimit
	}
	return maxBytes
}
