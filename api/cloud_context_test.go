/******************************************************************************
 *  File: api/cloud_context_test.go
 *  Description: Unit tests for cloud_context module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-30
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
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestReviewAPI024CloudListHonorsCanceledRequest(t *testing.T) {
	db := setupAPI024CloudContextTest(t)

	callbackName := "review:api024-cloud-function-query"
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	var enteredOnce sync.Once
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement.Schema == nil || tx.Statement.Schema.Table != "cloud_functions" {
			return
		}
		enteredOnce.Do(func() { entered <- struct{}{} })
		select {
		case <-tx.Statement.Context.Done():
			_ = tx.AddError(tx.Statement.Context.Err())
		case <-release:
		}
	}))
	t.Cleanup(func() {
		require.NoError(t, db.Callback().Query().Remove(callbackName))
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	defer close(release)

	done := make(chan struct{})
	go func() {
		response := httptest.NewRecorder()
		ginContext, _ := gin.CreateTestContext(response)
		ginContext.Request = httptest.NewRequest(http.MethodGet, "/cloud/functions", nil).WithContext(ctx)
		ginContext.Set("user_id", "owner")
		GetCloudFunctions(ginContext)
		close(done)
	}()

	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("cloud function query did not reach the blocking callback")
	}

	cancel()
	select {
	case <-done:
	case <-time.After(100 * time.Millisecond):
		t.Fatal("handler did not exit after the request context was canceled")
	}
}

func TestReviewAPI030CloudStorageListHonorsCanceledRequest(t *testing.T) {
	db := setupAPI024CloudContextTest(t)
	require.NoError(t, db.Create(&models.App{AppID: "app", UserID: "owner", Name: "app"}).Error)

	callbackName := "review:api030-cloud-storage-query"
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	var enteredOnce sync.Once
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement.Schema == nil || tx.Statement.Schema.Table != "cloud_storage" {
			return
		}
		enteredOnce.Do(func() { entered <- struct{}{} })
		select {
		case <-tx.Statement.Context.Done():
			_ = tx.AddError(tx.Statement.Context.Err())
		case <-release:
		}
	}))
	t.Cleanup(func() {
		require.NoError(t, db.Callback().Query().Remove(callbackName))
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan struct{})
	defer func() {
		close(release)
		<-done
	}()
	go func() {
		response := httptest.NewRecorder()
		ginContext, _ := gin.CreateTestContext(response)
		ginContext.Request = httptest.NewRequest(http.MethodGet, "/cloud/storage?app_id=app", nil).WithContext(ctx)
		ginContext.Set("user_id", "owner")
		GetCloudStorageFiles(ginContext)
		close(done)
	}()

	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("cloud storage query did not reach the blocking callback")
	}

	cancel()
	select {
	case <-done:
	case <-time.After(100 * time.Millisecond):
		t.Fatal("handler did not exit after the request context was canceled")
	}
}

func TestReviewAPI024CloudConfigWriteHonorsCanceledRequest(t *testing.T) {
	db := setupAPI024CloudContextTest(t)
	require.NoError(t, db.Create(&models.App{AppID: "app", UserID: "owner", Name: "app"}).Error)

	callbackName := "review:api024-cloud-config-create"
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	require.NoError(t, db.Callback().Create().Before("gorm:create").Register(callbackName, func(tx *gorm.DB) {
		if _, ok := tx.Statement.Dest.(*models.CloudConfig); !ok {
			return
		}
		entered <- struct{}{}
		select {
		case <-tx.Statement.Context.Done():
			_ = tx.AddError(tx.Statement.Context.Err())
		case <-release:
		}
	}))
	t.Cleanup(func() {
		require.NoError(t, db.Callback().Create().Remove(callbackName))
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	response := httptest.NewRecorder()
	defer func() {
		close(release)
		<-done
	}()
	go func() {
		ginContext, _ := gin.CreateTestContext(response)
		ginContext.Request = httptest.NewRequest(http.MethodPost, "/cloud/configs", bytes.NewBufferString(`{"app_id":"app","key":"flag"}`)).WithContext(ctx)
		ginContext.Set("user_id", "owner")
		CreateCloudConfig(ginContext)
		close(done)
	}()

	requireAPI024HandlerStopsAfterCancellation(t, entered, cancel, done)
	require.Equal(t, http.StatusInternalServerError, response.Code)

	var configCount int64
	require.NoError(t, db.Model(&models.CloudConfig{}).Where("app_id = ? AND key = ?", "app", "flag").Count(&configCount).Error)
	require.Zero(t, configCount)
	assertNoSuccessfulAPI024Audit(t, db, "cloud_config", "create")
}

func TestReviewAPI024CloudPushDispatchHonorsCanceledRequest(t *testing.T) {
	db := setupAPI024CloudContextTest(t)
	require.NoError(t, db.Create(&models.CloudPush{ID: "push", AppID: "app", UserID: "owner", Title: "push", TargetType: "user", TargetValue: "user", Status: models.CloudPushStatusPending}).Error)

	callbackName := "review:api024-cloud-push-dispatch"
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	require.NoError(t, db.Callback().Update().Before("gorm:update").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement.Schema == nil || tx.Statement.Schema.Table != "cloud_pushes" {
			return
		}
		entered <- struct{}{}
		select {
		case <-tx.Statement.Context.Done():
			_ = tx.AddError(tx.Statement.Context.Err())
		case <-release:
		}
	}))
	t.Cleanup(func() {
		require.NoError(t, db.Callback().Update().Remove(callbackName))
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	response := httptest.NewRecorder()
	defer func() {
		close(release)
		<-done
	}()
	go func() {
		ginContext, _ := gin.CreateTestContext(response)
		ginContext.Request = httptest.NewRequest(http.MethodPost, "/cloud/pushes/push/send", nil).WithContext(ctx)
		ginContext.Set("user_id", "owner")
		ginContext.Params = gin.Params{{Key: "id", Value: "push"}}
		SendCloudPush(ginContext)
		close(done)
	}()

	requireAPI024HandlerStopsAfterCancellation(t, entered, cancel, done)
	require.Equal(t, http.StatusInternalServerError, response.Code)

	var push models.CloudPush
	require.NoError(t, db.First(&push, "id = ?", "push").Error)
	require.Equal(t, models.CloudPushStatusPending, push.Status)
	assertNoSuccessfulAPI024Audit(t, db, "cloud_push", "send")
}

func TestReviewAPI024ClientCloudPushReceiptHonorsCanceledRequest(t *testing.T) {
	db := setupAPI024CloudContextTest(t)
	require.NoError(t, db.Create(&models.CloudPush{ID: "push", AppID: "app", UserID: "owner", Title: "push", TargetType: "all", Status: models.CloudPushStatusSent}).Error)

	callbackName := "review:api024-client-cloud-push-receipt"
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	require.NoError(t, db.Callback().Create().Before("gorm:create").Register(callbackName, func(tx *gorm.DB) {
		if _, ok := tx.Statement.Dest.(*models.CloudPushReceipt); !ok {
			return
		}
		entered <- struct{}{}
		select {
		case <-tx.Statement.Context.Done():
			_ = tx.AddError(tx.Statement.Context.Err())
		case <-release:
		}
	}))
	t.Cleanup(func() {
		require.NoError(t, db.Callback().Create().Remove(callbackName))
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	response := httptest.NewRecorder()
	defer func() {
		close(release)
		<-done
	}()
	go func() {
		ginContext, _ := gin.CreateTestContext(response)
		ginContext.Request = httptest.NewRequest(http.MethodPost, "/client/cloud/pushes/push/read", nil).WithContext(ctx)
		ginContext.Set("app", &models.App{AppID: "app"})
		ginContext.Set("user", &models.LicenseUser{UserID: "user"})
		ginContext.Params = gin.Params{{Key: "id", Value: "push"}}
		ClientReadCloudPush(ginContext)
		close(done)
	}()

	requireAPI024HandlerStopsAfterCancellation(t, entered, cancel, done)
	require.Equal(t, http.StatusOK, response.Code)
	var payload kit.BusinessResponse
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &payload))
	require.Equal(t, kit.CodeSystemError, payload.Code)

	var receiptCount int64
	require.NoError(t, db.Model(&models.CloudPushReceipt{}).Where("push_id = ?", "push").Count(&receiptCount).Error)
	require.Zero(t, receiptCount)
}

func requireAPI024HandlerStopsAfterCancellation(t *testing.T, entered <-chan struct{}, cancel context.CancelFunc, done <-chan struct{}) {
	t.Helper()

	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("cloud write did not reach the blocking callback")
	}

	cancel()
	select {
	case <-done:
	case <-time.After(250 * time.Millisecond):
		t.Fatal("handler did not exit after the request context was canceled")
	}
}

func assertNoSuccessfulAPI024Audit(t *testing.T, db *gorm.DB, module, action string) {
	t.Helper()

	var count int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ? AND action = ? AND success = ?", module, action, true).Count(&count).Error)
	require.Zero(t, count)
}

func setupAPI024CloudContextTest(t *testing.T) *gorm.DB {
	t.Helper()

	gin.SetMode(gin.TestMode)
	oldDB := core.DB
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	require.NoError(t, kit.InitLogger("", "error", false))

	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "cloud-context.db")), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{},
		&models.CloudConfig{},
		&models.CloudFunction{},
		&models.CloudFunctionTriggerReconciliationCase{},
		&models.CloudPush{},
		&models.CloudPushReceipt{},
		&models.CloudStorage{},
		&models.OperationLog{},
	))
	core.DB = db
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB = oldDB
		config.ConfigData = oldConfig
	})
	return db
}
