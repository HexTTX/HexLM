/******************************************************************************
 *  File: api/client_storage_coverage_test.go
 *  Description: Coverage tests for client storage API handlers
 ******************************************************************************/

package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupClientStorageHandlerTestEnv(t *testing.T) (*gorm.DB, models.App, models.LicenseUser) {
	t.Helper()

	db, app, user, _ := setupClientSessionTestEnv(t)
	require.NoError(t, db.AutoMigrate(&models.UserStorage{}))
	return db, app, user
}

func clientStorageContext(app models.App, user models.LicenseUser, key string) func(*gin.Context, *http.Request) {
	return func(c *gin.Context, _ *http.Request) {
		c.Set("app", &app)
		c.Set("user", &user)
		if key != "" {
			c.Params = gin.Params{{Key: "key", Value: key}}
		}
	}
}

func TestClientStorageHandlersPersistAndReturnScopedData(t *testing.T) {
	db, app, user := setupClientStorageHandlerTestEnv(t)
	key := "preferences"
	context := clientStorageContext(app, user, key)

	setResponse := invokeJSONHandler(t, ClientStorageSet, http.MethodPut, "/client/storage", map[string]any{
		"key":   key,
		"value": "compact",
	}, context)
	setBody := decodeJSONBody(t, setResponse)
	require.Equal(t, http.StatusOK, setResponse.Code)
	require.Equal(t, float64(kit.CodeSuccess), setBody["code"])
	require.Equal(t, key, setBody["data"].(map[string]any)["key"])
	require.Equal(t, float64(len("compact")), setBody["data"].(map[string]any)["size"])

	var stored models.UserStorage
	require.NoError(t, db.Where("app_id = ? AND license_user_id = ? AND key = ?", app.AppID, user.UserID, key).First(&stored).Error)
	require.Equal(t, "compact", stored.Value)

	getResponse := invokeJSONHandler(t, ClientStorageGet, http.MethodGet, "/client/storage/"+key, nil, context)
	getBody := decodeJSONBody(t, getResponse)
	require.Equal(t, http.StatusOK, getResponse.Code)
	require.Equal(t, float64(kit.CodeSuccess), getBody["code"])
	require.Equal(t, "compact", getBody["data"].(map[string]any)["value"])

	listResponse := invokeJSONHandler(t, ClientStorageList, http.MethodGet, "/client/storage", nil, context)
	listBody := decodeJSONBody(t, listResponse)
	require.Equal(t, http.StatusOK, listResponse.Code)
	require.Equal(t, float64(kit.CodeSuccess), listBody["code"])
	listData := listBody["data"].(map[string]any)
	require.Equal(t, float64(1), listData["total"])
	require.Equal(t, float64(len("compact")), listData["total_size"])
	require.Equal(t, float64(services.ClientStorageMaxKeys), listData["max_items"])

	deleteResponse := invokeJSONHandler(t, ClientStorageDel, http.MethodDelete, "/client/storage/"+key, nil, context)
	require.Equal(t, http.StatusOK, deleteResponse.Code)
	require.Equal(t, float64(kit.CodeSuccess), decodeJSONBody(t, deleteResponse)["code"])

	missingGet := invokeJSONHandler(t, ClientStorageGet, http.MethodGet, "/client/storage/"+key, nil, context)
	require.Equal(t, float64(kit.CodeDataNotExist), decodeJSONBody(t, missingGet)["code"])
	missingDelete := invokeJSONHandler(t, ClientStorageDel, http.MethodDelete, "/client/storage/"+key, nil, context)
	require.Equal(t, float64(kit.CodeDataNotExist), decodeJSONBody(t, missingDelete)["code"])
}

func TestClientStorageSetRejectsInvalidAndCapacityLimitedRequests(t *testing.T) {
	t.Run("rejects invalid and oversized values", func(t *testing.T) {
		_, app, user := setupClientStorageHandlerTestEnv(t)
		context := clientStorageContext(app, user, "")

		invalidResponse := invokeJSONHandler(t, ClientStorageSet, http.MethodPut, "/client/storage", map[string]any{"value": "x"}, context)
		require.Equal(t, float64(kit.CodeParamError), decodeJSONBody(t, invalidResponse)["code"])

		tooLargeResponse := invokeJSONHandler(t, ClientStorageSet, http.MethodPut, "/client/storage", map[string]any{
			"key":   "large",
			"value": strings.Repeat("x", int(services.ClientStorageMaxValueSize)+1),
		}, context)
		require.Equal(t, float64(kit.CodeDataSizeExceeded), decodeJSONBody(t, tooLargeResponse)["code"])
	})

	t.Run("rejects exhausted byte quota", func(t *testing.T) {
		db, app, user := setupClientStorageHandlerTestEnv(t)
		require.NoError(t, db.Create(&models.UserStorage{
			AppID:         app.AppID,
			LicenseUserID: user.UserID,
			Key:           "filled",
			Value:         "filled",
			Size:          services.ClientStorageMaxTotalSize,
		}).Error)

		response := invokeJSONHandler(t, ClientStorageSet, http.MethodPut, "/client/storage", map[string]any{"key": "extra", "value": "x"}, clientStorageContext(app, user, ""))
		require.Equal(t, float64(kit.CodeStorageQuotaExhausted), decodeJSONBody(t, response)["code"])
	})

	t.Run("rejects exhausted key quota", func(t *testing.T) {
		db, app, user := setupClientStorageHandlerTestEnv(t)
		items := make([]models.UserStorage, services.ClientStorageMaxKeys)
		for index := range items {
			items[index] = models.UserStorage{
				AppID:         app.AppID,
				LicenseUserID: user.UserID,
				Key:           fmt.Sprintf("key-%04d", index),
				Value:         "x",
			}
		}
		require.NoError(t, db.CreateInBatches(&items, 128).Error)

		response := invokeJSONHandler(t, ClientStorageSet, http.MethodPut, "/client/storage", map[string]any{"key": "one-too-many", "value": "x"}, clientStorageContext(app, user, ""))
		require.Equal(t, float64(kit.CodeStorageQuotaExhausted), decodeJSONBody(t, response)["code"])
	})
}

func TestClientStorageSetRejectsRateLimitedRequests(t *testing.T) {
	_, app, user := setupClientStorageHandlerTestEnv(t)
	user.UserID = t.Name()
	context := clientStorageContext(app, user, "")
	body := map[string]any{"key": "rate-limit", "value": "x"}

	for range 20 {
		response := invokeJSONHandler(t, ClientStorageSet, http.MethodPut, "/client/storage", body, context)
		require.Equal(t, float64(kit.CodeSuccess), decodeJSONBody(t, response)["code"])
	}

	rateLimitedResponse := invokeJSONHandler(t, ClientStorageSet, http.MethodPut, "/client/storage", body, context)
	require.Equal(t, float64(kit.CodeRateLimited), decodeJSONBody(t, rateLimitedResponse)["code"])
}

func TestClientStorageHandlersReportDatabaseFailures(t *testing.T) {
	t.Run("set, get, and list failures", func(t *testing.T) {
		for name, handler := range map[string]gin.HandlerFunc{
			"set":  ClientStorageSet,
			"get":  ClientStorageGet,
			"list": ClientStorageList,
		} {
			t.Run(name, func(t *testing.T) {
				db, app, user := setupClientStorageHandlerTestEnv(t)
				callbackName := "test:client-storage-" + name + "-query-failure"
				require.NoError(t, db.Callback().Query().Before("gorm:query").Register(callbackName, func(tx *gorm.DB) {
					if tx.Statement != nil && tx.Statement.Table == "user_storage" {
						_ = tx.AddError(errors.New("forced client storage query failure"))
					}
				}))
				t.Cleanup(func() { require.NoError(t, db.Callback().Query().Remove(callbackName)) })

				key := "failure"
				response := invokeJSONHandler(t, handler, http.MethodGet, "/client/storage/"+key, map[string]any{"key": key, "value": "x"}, clientStorageContext(app, user, key))
				require.Equal(t, float64(kit.CodeSystemError), decodeJSONBody(t, response)["code"])
			})
		}
	})

	t.Run("delete failure", func(t *testing.T) {
		db, app, user := setupClientStorageHandlerTestEnv(t)
		key := "delete-failure"
		require.NoError(t, db.Create(&models.UserStorage{AppID: app.AppID, LicenseUserID: user.UserID, Key: key, Value: "x", Size: 1}).Error)
		callbackName := "test:client-storage-delete-failure"
		require.NoError(t, db.Callback().Delete().Before("gorm:delete").Register(callbackName, func(tx *gorm.DB) {
			if tx.Statement != nil && tx.Statement.Table == "user_storage" {
				_ = tx.AddError(errors.New("forced client storage delete failure"))
			}
		}))
		t.Cleanup(func() { require.NoError(t, db.Callback().Delete().Remove(callbackName)) })

		response := invokeJSONHandler(t, ClientStorageDel, http.MethodDelete, "/client/storage/"+key, nil, clientStorageContext(app, user, key))
		require.Equal(t, float64(kit.CodeSystemError), decodeJSONBody(t, response)["code"])
	})
}
