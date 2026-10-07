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
	"hexlm/internal/termserver"
	"hexlm/internal/termsession"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// Terminal frames pass the global middleware untouched: neither CSRF nor the SQLite write gate
// may answer POST /term with JSON, because a terminal only reads frames.
func TestTerminalFramesPassTheGlobalMiddleware(t *testing.T) {
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Logging.Enabled = false
	config.ConfigData.CSRF.Enabled = true
	config.ConfigData.Database.Type = "sqlite"
	wasInstalled := core.IsRuntimeInstalled()
	core.SetRuntimeInstalled(true)
	restoreStore := termsession.SetDefault(termsession.NewMemoryStore())
	t.Cleanup(func() {
		config.ConfigData = oldConfig
		core.SetRuntimeInstalled(wasInstalled)
		restoreStore()
	})
	release, acquired := kit.TryAcquireSQLiteWriteAdmission()
	require.True(t, acquired)
	defer release()

	gin.SetMode(gin.TestMode)
	router := gin.New()
	SetupMiddleware(router)
	registerPublicRoutes(router)
	post := func(body []byte) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/term", bytes.NewReader(body))
		request.Header.Set("Content-Type", termserver.ContentType)
		router.ServeHTTP(recorder, request)
		return recorder
	}

	notFrame := post([]byte("not a frame"))
	require.Equal(t, http.StatusBadRequest, notFrame.Code)
	require.Empty(t, notFrame.Body.String())

	now := time.Now()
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

	heartbeat := post(req.Frame)
	require.Equal(t, http.StatusOK, heartbeat.Code)
	require.True(t, strings.HasPrefix(heartbeat.Header().Get("Content-Type"), termserver.ContentType))
	result, err := client.ReadHeartbeat(req, heartbeat.Body.Bytes())
	require.NoError(t, err)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
}
