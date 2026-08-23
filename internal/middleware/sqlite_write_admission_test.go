/******************************************************************************
 *  File: internal/middleware/sqlite_write_admission_test.go
 *  Description: Unit tests for sqlite_write_admission module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-14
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
	"net/http"
	"net/http/httptest"
	"testing"

	"hexlm/config"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestSQLiteWriteAdmissionRejectsConcurrentWriteWithoutWaiting(t *testing.T) {
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "sqlite"
	t.Cleanup(func() { config.ConfigData = oldConfig })

	gin.SetMode(gin.TestMode)
	releaseFirst := make(chan struct{})
	firstStarted := make(chan struct{})
	firstDone := make(chan struct{})
	router := gin.New()
	router.Use(SQLiteWriteAdmissionMiddleware())
	router.POST("/write", func(c *gin.Context) {
		close(firstStarted)
		<-releaseFirst
		c.Status(http.StatusNoContent)
	})

	go func() {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/write", nil))
		close(firstDone)
	}()
	<-firstStarted

	secondRecorder := httptest.NewRecorder()
	router.ServeHTTP(secondRecorder, httptest.NewRequest(http.MethodPost, "/write", nil))
	require.Equal(t, http.StatusServiceUnavailable, secondRecorder.Code)
	require.JSONEq(t, `{"code":503,"message":"SQLite 写入繁忙，请稍后重试"}`, secondRecorder.Body.String())

	close(releaseFirst)
	<-firstDone
}

func TestSQLiteWriteAdmissionSkipsReadRequestsAndServerDatabases(t *testing.T) {
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	t.Cleanup(func() { config.ConfigData = oldConfig })

	for _, tc := range []struct {
		name   string
		dbType string
		method string
	}{
		{name: "sqlite read", dbType: "sqlite", method: http.MethodGet},
		{name: "mysql write", dbType: "mysql", method: http.MethodPost},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config.ConfigData.Database.Type = tc.dbType
			router := gin.New()
			router.Use(SQLiteWriteAdmissionMiddleware())
			router.Handle(tc.method, "/request", func(c *gin.Context) { c.Status(http.StatusNoContent) })

			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, httptest.NewRequest(tc.method, "/request", nil))
			require.Equal(t, http.StatusNoContent, recorder.Code)
		})
	}
}

func TestSQLiteWriteAdmissionAllowsAuditedReadOnlyPostWhenGateIsBusy(t *testing.T) {
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "sqlite"
	t.Cleanup(func() {
		config.ConfigData = oldConfig
	})

	release, acquired := kit.TryAcquireSQLiteWriteAdmission()
	require.True(t, acquired)
	defer release()
	router := gin.New()
	router.Use(SQLiteWriteAdmissionMiddleware())
	router.POST("/client/access/decision", func(c *gin.Context) { c.Status(http.StatusNoContent) })

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/client/access/decision", nil))
	require.Equal(t, http.StatusNoContent, recorder.Code)
}

func TestSQLiteWriteAdmissionDefersHeartbeatWriteAdmissionToService(t *testing.T) {
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "sqlite"
	t.Cleanup(func() {
		config.ConfigData = oldConfig
	})

	release, acquired := kit.TryAcquireSQLiteWriteAdmission()
	require.True(t, acquired)
	defer release()
	router := gin.New()
	router.Use(SQLiteWriteAdmissionMiddleware())
	router.POST("/client/heartbeat", func(c *gin.Context) { c.Status(http.StatusNoContent) })

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/client/heartbeat", nil))
	require.Equal(t, http.StatusNoContent, recorder.Code)
}

func TestSQLiteWriteAdmissionDefersClientLoginButProtectsOtherWritesWhenGateIsBusy(t *testing.T) {
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "sqlite"
	t.Cleanup(func() {
		config.ConfigData = oldConfig
	})

	release, acquired := kit.TryAcquireSQLiteWriteAdmission()
	require.True(t, acquired)
	defer release()

	router := gin.New()
	router.Use(SQLiteWriteAdmissionMiddleware())
	router.POST("/client/login", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	router.POST("/unmigrated-write", func(c *gin.Context) { c.Status(http.StatusNoContent) })

	loginRecorder := httptest.NewRecorder()
	router.ServeHTTP(loginRecorder, httptest.NewRequest(http.MethodPost, "/client/login", nil))
	require.Equal(t, http.StatusNoContent, loginRecorder.Code)

	writeRecorder := httptest.NewRecorder()
	router.ServeHTTP(writeRecorder, httptest.NewRequest(http.MethodPost, "/unmigrated-write", nil))
	require.Equal(t, http.StatusServiceUnavailable, writeRecorder.Code)
}

func TestSQLiteWriteAdmissionDefersWebhookTestUntilPersistence(t *testing.T) {
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "sqlite"
	t.Cleanup(func() { config.ConfigData = oldConfig })

	release, acquired := kit.TryAcquireSQLiteWriteAdmission()
	require.True(t, acquired)
	defer release()

	router := gin.New()
	router.Use(SQLiteWriteAdmissionMiddleware())
	router.POST("/api/v1/system/webhooks/:id/test", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	router.POST("/ordinary-write", func(c *gin.Context) { c.Status(http.StatusNoContent) })

	webhookRecorder := httptest.NewRecorder()
	router.ServeHTTP(webhookRecorder, httptest.NewRequest(http.MethodPost, "/api/v1/system/webhooks/channel-1/test", nil))
	require.Equal(t, http.StatusNoContent, webhookRecorder.Code)

	writeRecorder := httptest.NewRecorder()
	router.ServeHTTP(writeRecorder, httptest.NewRequest(http.MethodPost, "/ordinary-write", nil))
	require.Equal(t, http.StatusServiceUnavailable, writeRecorder.Code)
}
