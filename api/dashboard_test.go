/******************************************************************************
 *  File: api/dashboard_test.go
 *  Description: Unit tests for dashboard module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-22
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
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"hexlm/database/core"
	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestGetDashboardStatsRejectsDatabaseQueryFailure(t *testing.T) {
	gin.SetMode(gin.TestMode)
	oldDB := core.DB
	t.Cleanup(func() { core.DB = oldDB })

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	core.DB = db
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/stats", nil)
	c.Set("user_id", "owner-dashboard-failure")

	GetDashboardStats(c)

	require.Equal(t, http.StatusInternalServerError, response.Code)
}

func TestGetDashboardStatsDoesNotUseDatabaseAfterRequestCancellation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	oldDB := core.DB
	t.Cleanup(func() { core.DB = oldDB })

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	core.DB = db
	require.NoError(t, db.AutoMigrate(&models.App{}))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/stats", nil).WithContext(ctx)
	c.Set("user_id", "owner-dashboard-canceled")

	GetDashboardStats(c)

	require.Equal(t, http.StatusInternalServerError, response.Code)
}

func TestGetRealtimeStatsRejectsDatabaseQueryFailure(t *testing.T) {
	gin.SetMode(gin.TestMode)
	oldDB := core.DB
	t.Cleanup(func() { core.DB = oldDB })

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	core.DB = db
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/realtime", nil)
	c.Set("user_id", "owner-dashboard-realtime-failure")

	GetRealtimeStats(c)

	require.Equal(t, http.StatusInternalServerError, response.Code)
}

func TestGetFinanceStatsRejectsDatabaseQueryFailure(t *testing.T) {
	gin.SetMode(gin.TestMode)
	oldDB := core.DB
	t.Cleanup(func() { core.DB = oldDB })

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	core.DB = db
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/finance", nil)
	c.Set("user_id", "owner-dashboard-finance-failure")

	GetFinanceStats(c)

	require.Equal(t, http.StatusInternalServerError, response.Code)
}
