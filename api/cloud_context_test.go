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
	require.NoError(t, db.Create(&models.App{AppID: "app", UserID: "owner", Name: "app"}).Error)

	callbackName := "review:api024-cloud-function-query"
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	var enteredOnce sync.Once
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement.Schema == nil || tx.Statement.Schema.Table != "func_accounts" {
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
		ginContext.Request = httptest.NewRequest(http.MethodGet, "/cloud/functions?app_id=app", nil).WithContext(ctx)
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
		if tx.Statement.Schema == nil || tx.Statement.Schema.Table != "data_host_cfgs" {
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
		GetCloudStorage(ginContext)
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

func TestReviewAPI024CloudFunctionWriteHonorsCanceledRequest(t *testing.T) {
	db := setupAPI024CloudContextTest(t)
	require.NoError(t, db.Create(&models.App{AppID: "app", UserID: "owner", Name: "app"}).Error)
	require.NoError(t, db.Create(&models.FuncAccount{AppID: "app", Provider: models.FuncProviderAliyun, KeyID: "LTAI5tContext", VendorKey: "sealed", RoleArn: "acs:ram::1234567890:role/hexlm", UpdatedAt: time.Now()}).Error)

	callbackName := "review:api024-cloud-function-create"
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	require.NoError(t, db.Callback().Create().Before("gorm:create").Register(callbackName, func(tx *gorm.DB) {
		if _, ok := tx.Statement.Dest.(*models.FuncCredential); !ok {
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
		ginContext.Request = httptest.NewRequest(http.MethodPost, "/cloud/functions", bytes.NewBufferString(`{"app_id":"app","function_id":"fn","region":"cn-hangzhou","function_name":"fn"}`)).WithContext(ctx)
		ginContext.Set("user_id", "owner")
		CreateCloudFunction(ginContext)
		close(done)
	}()

	requireAPI024HandlerStopsAfterCancellation(t, entered, cancel, done)
	require.Equal(t, http.StatusInternalServerError, response.Code)

	var functionCount int64
	require.NoError(t, db.Model(&models.FuncCredential{}).Where("app_id = ? AND function_id = ?", "app", "fn").Count(&functionCount).Error)
	require.Zero(t, functionCount)
	assertNoSuccessfulAPI024Audit(t, db, "cloud_function", "create")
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
		&models.FuncAccount{},
		&models.FuncCredential{},
		&models.DataHostCfg{},
		&models.DataHostObject{},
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
