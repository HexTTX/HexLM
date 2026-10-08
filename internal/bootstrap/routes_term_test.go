package bootstrap

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termclient"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/config"
	"hexlm/database/core"
	"hexlm/internal/kit"
	"hexlm/internal/middleware"
	"hexlm/internal/termserver"
	"hexlm/internal/termsession"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// newTermRouter builds the public router behind the global middleware with a fresh session store.
func newTermRouter(t *testing.T, configure func(*config.Config)) *gin.Engine {
	t.Helper()
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Logging.Enabled = false
	if configure != nil {
		configure(config.ConfigData)
	}
	wasInstalled := core.IsRuntimeInstalled()
	core.SetRuntimeInstalled(true)
	restoreStore := termsession.SetDefault(termsession.NewMemoryStore())
	t.Cleanup(func() {
		config.ConfigData = oldConfig
		core.SetRuntimeInstalled(wasInstalled)
		restoreStore()
	})
	gin.SetMode(gin.TestMode)
	router := gin.New()
	SetupMiddleware(router)
	registerPublicRoutes(router)
	return router
}

func postFrame(router *gin.Engine, body []byte) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/term", bytes.NewReader(body))
	request.Header.Set("Content-Type", termserver.ContentType)
	router.ServeHTTP(recorder, request)
	return recorder
}

// heartbeatFrame opens a session in the default store and builds a heartbeat on it.
func heartbeatFrame(t *testing.T, now time.Time) (*termclient.Session, *termclient.Request) {
	t.Helper()
	sessionKey, signKey := bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32)
	_, err := termsession.Default().Create(termsession.Session{
		SessionID: "s1", AppID: "line-a", EndUserID: "user-1", SessionKey: sessionKey, SignKey: signKey,
		CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(time.Minute), HardExpiresAt: now.Add(time.Hour),
	}, 0, now)
	require.NoError(t, err)
	client, err := termclient.NewSession("s1", sessionKey, signKey)
	require.NoError(t, err)
	req, err := client.Heartbeat(now)
	require.NoError(t, err)
	return client, req
}

// Terminal frames pass the global middleware untouched: neither CSRF nor the SQLite write gate
// may answer POST /term with JSON, because a terminal only reads frames.
func TestTerminalFramesPassTheGlobalMiddleware(t *testing.T) {
	router := newTermRouter(t, func(c *config.Config) {
		c.CSRF.Enabled = true
		c.Database.Type = "sqlite"
	})
	release, acquired := kit.TryAcquireSQLiteWriteAdmission()
	require.True(t, acquired)
	defer release()

	notFrame := postFrame(router, []byte("not a frame"))
	require.Equal(t, http.StatusBadRequest, notFrame.Code)
	require.Empty(t, notFrame.Body.String())

	client, req := heartbeatFrame(t, time.Now())
	heartbeat := postFrame(router, req.Frame)
	require.Equal(t, http.StatusOK, heartbeat.Code)
	require.True(t, strings.HasPrefix(heartbeat.Header().Get("Content-Type"), termserver.ContentType))
	result, err := client.ReadHeartbeat(req, heartbeat.Body.Bytes())
	require.NoError(t, err)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
}

// The terminal server enforces its own size cap, which may exceed the global JSON body limit: a
// frame between the two reaches the server, and only the server's cap answers SIZE_EXCEEDED.
func TestTerminalFramesAreCappedOnlyByTheTerminalSizeCap(t *testing.T) {
	const bodySize = 12 << 20
	require.Greater(t, int64(bodySize), middleware.DefaultJSONRequestBodyLimit)

	router := newTermRouter(t, func(c *config.Config) { c.TerminalProtocol.SizeCapBytes = 16 << 20 })
	client, req := heartbeatFrame(t, time.Now())
	padded := append(bytes.Clone(req.Frame), make([]byte, bodySize-len(req.Frame))...)

	under := postFrame(router, padded)
	if under.Code == http.StatusOK {
		result, err := client.ReadHeartbeat(req, under.Body.Bytes())
		require.NoError(t, err)
		require.NotEqual(t, termv1.Status_STATUS_SIZE_EXCEEDED, result.Status, "a frame under the size cap is not too large")
	} else {
		require.Equal(t, http.StatusBadRequest, under.Code, "the server parsed the whole frame")
	}

	config.ConfigData.TerminalProtocol.SizeCapBytes = 11 << 20
	over := postFrame(router, padded)
	require.Equal(t, http.StatusOK, over.Code)
	result, err := client.ReadHeartbeat(req, over.Body.Bytes())
	require.NoError(t, err)
	require.Equal(t, termv1.Status_STATUS_SIZE_EXCEEDED, result.Status)
}

// Ordinary JSON routes keep the global body limit.
func TestJSONRoutesKeepTheGlobalBodyLimit(t *testing.T) {
	router := newTermRouter(t, nil)
	router.POST("/api/probe", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	recorder := httptest.NewRecorder()
	body := bytes.Repeat([]byte(" "), int(middleware.DefaultJSONRequestBodyLimit)+1)
	request := httptest.NewRequest(http.MethodPost, "/api/probe", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, request)
	require.Equal(t, http.StatusRequestEntityTooLarge, recorder.Code)
}
