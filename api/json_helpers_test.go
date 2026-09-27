package api

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"hexlm/database/core"
	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/zeebo/blake3"
)

func invokeJSONHandler(t *testing.T, handler gin.HandlerFunc, method, path string, body any, setup func(*gin.Context, *http.Request)) *httptest.ResponseRecorder {
	t.Helper()

	var reqBody []byte
	var err error
	if body != nil {
		reqBody, err = json.Marshal(body)
		require.NoError(t, err)
	}

	req := httptest.NewRequest(method, path, bytes.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req

	if setup != nil {
		setup(c, req)
	}

	handler(c)
	return w
}

func performJSONRequest(t *testing.T, router http.Handler, method, path string, body any, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()

	var reqBody []byte
	var err error
	if body != nil {
		reqBody, err = json.Marshal(body)
		require.NoError(t, err)
	}

	req := httptest.NewRequest(method, path, bytes.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	if req.Header.Get("X-App-ID") != "" && req.Header.Get("X-Sign") == "" {
		var app models.App
		if err := core.DB.Where("app_id = ?", req.Header.Get("X-App-ID")).First(&app).Error; err == nil && app.SignKey != "" {
			timestamp := req.Header.Get("X-Timestamp")
			nonce := req.Header.Get("X-Nonce")
			signData := []byte(path + string(reqBody) + timestamp + nonce + app.SignKey)
			digest := blake3.Sum256(signData)
			req.Header.Set("X-Sign", hex.EncodeToString(digest[:]))
		}
	}

	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func decodeJSONBody(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()

	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	return body
}
