package api

import (
	"bufio"
	"bytes"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/services"
	"hexlm/internal/termsession"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestDataHostAPITransfersAndTheConsole(t *testing.T) {
	db := setupEnterpriseAPITest(t)
	require.NoError(t, db.AutoMigrate(&models.DataHostCfg{}, &models.DataHostObject{}, &models.AppFileCleanupTask{}))
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", "end-user-line").Update("cloud_enabled", true).Error)
	previousConfigPath := config.ConfigPath
	config.ConfigPath = filepath.Join(t.TempDir(), "config.yaml")
	t.Cleanup(func() { config.ConfigPath = previousConfigPath })
	call := func(handler gin.HandlerFunc, method, path, owner string, params gin.Params, body any) map[string]any {
		t.Helper()
		response := callEnterpriseAPI(t, handler, method, path, owner, params, body)
		result := map[string]any{"_code": response.Code}
		if response.Code < 300 {
			for key, value := range decodeJSONBody(t, response) {
				result[key] = value
			}
		}
		return result
	}

	overview := call(GetCloudStorage, http.MethodGet, "/cloud/storage?app_id=end-user-line", endUserTestOwner, nil, nil)
	require.Equal(t, http.StatusOK, overview["_code"])
	require.Nil(t, overview["config"])
	require.EqualValues(t, 10<<20, overview["limits"].(map[string]any)["max_file_bytes"])
	require.Equal(t, http.StatusForbidden, call(GetCloudStorage, http.MethodGet, "/cloud/storage?app_id=end-user-line", "someone-else", nil, nil)["_code"])
	require.Equal(t, http.StatusBadRequest, call(SaveCloudStorageQuota, http.MethodPut, "/", endUserTestOwner, nil,
		map[string]any{"app_id": "end-user-line", "per_user_bytes": 51 << 20})["_code"])
	saved := call(SaveCloudStorageQuota, http.MethodPut, "/", endUserTestOwner, nil, map[string]any{"app_id": "end-user-line", "per_user_bytes": 20 << 20})
	require.Equal(t, http.StatusOK, saved["_code"])
	require.EqualValues(t, 20<<20, saved["per_user_bytes"])

	// The bytes travel over the transfer endpoint, outside the terminal protocol.
	router := gin.New()
	router.PUT("/api/xfer/:token", PutDataHostTransfer)
	router.GET("/api/xfer/:token", GetDataHostTransfer)
	hosting := services.NewDataHostService(db)
	now := time.Now()
	require.NoError(t, db.Create(&models.EndUser{
		EndUserID: "person-1", AppID: "end-user-line", Mode: models.EndUserModeAccount, CreatedAt: now,
	}).Error)
	_, err := hosting.Presign("end-user-line", "person-1", "saves/slot 1.dat", true, 11, now)
	require.ErrorIs(t, err, services.ErrCloudKeyInvalid)
	upload, err := hosting.Presign("end-user-line", "person-1", "saves/slot1.dat", true, 11, now)
	require.NoError(t, err)

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPut, upload.URL, strings.NewReader("hello world"))
	request.ContentLength = -1
	router.ServeHTTP(response, request)
	require.Equal(t, http.StatusLengthRequired, response.Code, "a chunked body is refused")

	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPut, upload.URL, bytes.NewReader([]byte("hello world"))))
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())

	// Replaying the same PUT address must be rejected.
	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPut, upload.URL, bytes.NewReader([]byte("hello world"))))
	require.Equal(t, http.StatusForbidden, response.Code)

	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPut, upload.URL+"x", bytes.NewReader([]byte("hello world"))))
	require.Equal(t, http.StatusForbidden, response.Code)

	download, err := hosting.Presign("end-user-line", "person-1", "saves/slot1.dat", false, 0, now)
	require.NoError(t, err)
	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, download.URL, nil))
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, "hello world", response.Body.String())
	require.Contains(t, response.Header().Get("Content-Disposition"), "slot1.dat")
	require.Equal(t, "nosniff", response.Header().Get("X-Content-Type-Options"))

	// The console sees who keeps what, never the contents.
	overview = call(GetCloudStorage, http.MethodGet, "/cloud/storage?app_id=end-user-line", endUserTestOwner, nil, nil)
	require.EqualValues(t, 11, overview["used_bytes"])
	users := overview["users"].([]any)
	require.Len(t, users, 1)
	listed := call(GetCloudStorageObjects, http.MethodGet, "/?app_id=end-user-line", endUserTestOwner, gin.Params{{Key: "id", Value: "person-1"}}, nil)
	items := listed["items"].([]any)
	require.Len(t, items, 1)
	object := items[0].(map[string]any)
	require.Equal(t, "saves/slot1.dat", object["key"])
	require.NotContains(t, object, "content")
	params := gin.Params{{Key: "id", Value: object["object_id"].(string)}}
	require.Equal(t, http.StatusNotFound, call(DeleteCloudStorageObject, http.MethodDelete, "/", "someone-else", params, nil)["_code"])
	require.Equal(t, http.StatusOK, call(DeleteCloudStorageObject, http.MethodDelete, "/", endUserTestOwner, params, nil)["_code"])
	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, download.URL, nil))
	require.Equal(t, http.StatusNotFound, response.Code, "a deleted file is gone even for an address signed before")

	require.Equal(t, http.StatusOK, call(DisableCloudStorageQuota, http.MethodDelete, "/cloud/storage/quota?app_id=end-user-line", endUserTestOwner, nil, nil)["_code"])
	var logs []models.OperationLog
	require.NoError(t, db.Where("module = ?", dataHostAuditModule).Order("created_at").Find(&logs).Error)
	actions := make([]string, 0, len(logs))
	for _, log := range logs {
		actions = append(actions, log.Action)
		require.NotContains(t, log.Detail, "hello")
	}
	require.ElementsMatch(t, []string{"quota_save", "object_delete", "quota_off"}, actions)
}

func TestDataHostAPISlowlorisDeadlineAndSecurityControls(t *testing.T) {
	db := setupEnterpriseAPITest(t)
	require.NoError(t, db.AutoMigrate(&models.DataHostCfg{}, &models.DataHostObject{}, &models.AppFileCleanupTask{}))
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", "end-user-line").Update("cloud_enabled", true).Error)
	previousConfigPath := config.ConfigPath
	config.ConfigPath = filepath.Join(t.TempDir(), "config.yaml")
	t.Cleanup(func() { config.ConfigPath = previousConfigPath })

	previousTimeout := dataHostTransferTimeout
	dataHostTransferTimeout = func() time.Duration { return 150 * time.Millisecond }
	t.Cleanup(func() { dataHostTransferTimeout = previousTimeout })

	now := time.Now()
	hosting := services.NewDataHostService(db)
	_, err := hosting.SaveQuota("end-user-line", 1<<20, endUserTestOwner, now)
	require.NoError(t, err)
	for _, userID := range []string{"slow-user", "held-user"} {
		require.NoError(t, db.Create(&models.EndUser{
			EndUserID: userID, AppID: "end-user-line", Mode: models.EndUserModeAccount, CreatedAt: now,
		}).Error)
	}

	router := gin.New()
	router.PUT("/api/xfer/:token", PutDataHostTransfer)
	router.GET("/api/xfer/:token", GetDataHostTransfer)
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)

	// A stalled slowloris upload is terminated by the connection read deadline and frees its slot.
	slowAddr, err := hosting.Presign("end-user-line", "slow-user", "slow.bin", true, 100, now)
	require.NoError(t, err)
	conn, err := net.DialTimeout("tcp", server.Listener.Addr().String(), time.Second)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	_, err = fmt.Fprintf(conn, "PUT %s HTTP/1.1\r\nHost: %s\r\nContent-Length: 100\r\n\r\na", slowAddr.URL, server.Listener.Addr().String())
	require.NoError(t, err)
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(3*time.Second)))
	resp, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: http.MethodPut})
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusRequestTimeout, resp.StatusCode)

	// Once timed out, slow-user's slot is released and a fresh upload succeeds.
	okAddr, err := hosting.Presign("end-user-line", "slow-user", "ok.bin", true, 4, now)
	require.NoError(t, err)
	req, err := http.NewRequest(http.MethodPut, server.URL+okAddr.URL, bytes.NewReader([]byte("good")))
	require.NoError(t, err)
	okResp, err := server.Client().Do(req)
	require.NoError(t, err)
	_ = okResp.Body.Close()
	require.Equal(t, http.StatusOK, okResp.StatusCode)

	// Session revocation and active manual hold both surface 403 on /api/xfer/:token.
	store := termsession.Default()
	_, err = store.Create(termsession.Session{
		SessionID: "api-sess-1", AppID: "end-user-line", EndUserID: "held-user", ChainID: "chain-api-1",
		CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(time.Hour), HardExpiresAt: now.Add(24 * time.Hour),
	}, 0, now)
	require.NoError(t, err)
	sessAddr, err := hosting.PresignForSession("end-user-line", "held-user", "api-sess-1", "bound.bin", true, 4, now)
	require.NoError(t, err)
	require.True(t, store.EndOne("api-sess-1", termsession.EndRevoked, now))

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPut, sessAddr.URL, bytes.NewReader([]byte("test"))))
	require.Equal(t, http.StatusForbidden, recorder.Code)

	heldAddr, err := hosting.Presign("end-user-line", "held-user", "held.bin", true, 4, now)
	require.NoError(t, err)
	_, err = services.NewEnforcementService(db).Hold("end-user-line", "held-user", now)
	require.NoError(t, err)
	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPut, heldAddr.URL, bytes.NewReader([]byte("test"))))
	require.Equal(t, http.StatusForbidden, recorder.Code)
}
