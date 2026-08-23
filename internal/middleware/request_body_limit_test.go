/******************************************************************************
 *  File: internal/middleware/request_body_limit_test.go
 *  Description: Unit tests for request_body_limit module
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
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type unknownLengthReader struct {
	remaining int
	read      int
}

func (reader *unknownLengthReader) Read(buffer []byte) (int, error) {
	if reader.remaining == 0 {
		return 0, io.EOF
	}
	read := len(buffer)
	if read > reader.remaining {
		read = reader.remaining
	}
	for index := 0; index < read; index++ {
		buffer[index] = 'x'
	}
	reader.remaining -= read
	reader.read += read
	return read, nil
}

func TestJSONRequestBodyLimitRejectsUnknownLengthBodyBeforeHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	handlerCalls := 0
	router.POST("/write", JSONRequestBodyLimit(DefaultJSONRequestBodyLimit), func(c *gin.Context) {
		handlerCalls++
		c.Status(http.StatusNoContent)
	})

	body := &unknownLengthReader{remaining: int(DefaultJSONRequestBodyLimit * 2)}
	request := httptest.NewRequest(http.MethodPost, "/write", body)
	request.Header.Set("Content-Type", "application/json")
	request.ContentLength = -1
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	require.Equal(t, http.StatusRequestEntityTooLarge, response.Code)
	require.Zero(t, handlerCalls)
	require.LessOrEqual(t, body.read, int(DefaultJSONRequestBodyLimit+1))
}

func TestJSONRequestBodyLimitEnforcesLimitForNonJSONContentType(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	handlerCalls := 0
	router.POST("/write", JSONRequestBodyLimit(DefaultJSONRequestBodyLimit), func(c *gin.Context) {
		handlerCalls++
		_, _ = io.ReadAll(c.Request.Body)
		c.Status(http.StatusNoContent)
	})

	body := &unknownLengthReader{remaining: int(DefaultJSONRequestBodyLimit * 2)}
	request := httptest.NewRequest(http.MethodPost, "/write", body)
	request.Header.Set("Content-Type", "text/plain")
	request.ContentLength = -1
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	require.Equal(t, 1, handlerCalls)
	require.LessOrEqual(t, body.read, int(DefaultJSONRequestBodyLimit+1))
}

func TestJSONRequestBodyLimitAllowsSmallNonJSONBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	handlerCalls := 0
	router.POST("/write", JSONRequestBodyLimit(DefaultJSONRequestBodyLimit), func(c *gin.Context) {
		handlerCalls++
		c.Status(http.StatusNoContent)
	})

	body := &unknownLengthReader{remaining: 256}
	request := httptest.NewRequest(http.MethodPost, "/write", body)
	request.Header.Set("Content-Type", "text/plain")
	request.ContentLength = -1
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	require.Equal(t, http.StatusNoContent, response.Code)
	require.Equal(t, 1, handlerCalls)
}

func TestJSONRequestBodyLimitCapsBufferedBodyConfiguration(t *testing.T) {
	require.Equal(t, MaxBufferedJSONRequestBodyLimit, effectiveJSONRequestBodyLimit(MaxBufferedJSONRequestBodyLimit+1))
	require.Equal(t, DefaultJSONRequestBodyLimit, effectiveJSONRequestBodyLimit(DefaultJSONRequestBodyLimit))
	require.Equal(t, DefaultJSONRequestBodyLimit, effectiveJSONRequestBodyLimit(0))
	require.Equal(t, DefaultJSONRequestBodyLimit, effectiveJSONRequestBodyLimit(-1))
}

func TestRequestBodyLimitNormalizesNonPositiveConfiguration(t *testing.T) {
	gin.SetMode(gin.TestMode)

	for _, limit := range []int64{0, -1} {
		t.Run("limit", func(t *testing.T) {
			router := gin.New()
			router.POST("/write", RequestBodyLimit(limit), func(c *gin.Context) {
				body, err := io.ReadAll(c.Request.Body)
				require.NoError(t, err)
				require.Equal(t, []byte("{}"), body)
				c.Status(http.StatusNoContent)
			})

			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/write", strings.NewReader("{}")))
			require.Equal(t, http.StatusNoContent, response.Code)
		})
	}
}
