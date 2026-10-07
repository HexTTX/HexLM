package api

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/services"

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
	upload, err := hosting.Presign("end-user-line", "person-1", "saves/slot 1.dat", true, 11, now)
	require.ErrorIs(t, err, services.ErrCloudKeyInvalid)
	upload, err = hosting.Presign("end-user-line", "person-1", "saves/slot1.dat", true, 11, now)
	require.NoError(t, err)

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPut, upload.URL, strings.NewReader("hello world"))
	request.ContentLength = -1
	router.ServeHTTP(response, request)
	require.Equal(t, http.StatusLengthRequired, response.Code, "a chunked body is refused")

	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPut, upload.URL, bytes.NewReader([]byte("hello world"))))
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())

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
