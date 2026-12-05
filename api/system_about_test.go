/******************************************************************************
 *  File: api/system_about_test.go
 *  Description: Unit tests for system_about module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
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
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestGetSystemAboutReturnsVersionEnvironmentAndSections(t *testing.T) {
	prevGinMode := gin.Mode()
	t.Cleanup(func() { gin.SetMode(prevGinMode) })
	gin.SetMode(gin.ReleaseMode)
	t.Setenv("GIN_MODE", "release")
	t.Setenv("DEBUG", "")

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/system/about", nil)

	GetSystemAbout(c)

	require.Equal(t, http.StatusOK, recorder.Code)

	var body struct {
		SystemInfo map[string]string   `json:"system_info"`
		Features   []map[string]string `json:"features"`
		TechStack  []map[string]string `json:"tech_stack"`
		Members    []map[string]string `json:"team_members"`
		Links      []map[string]string `json:"links"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))

	require.Equal(t, "HexLM", body.SystemInfo["name"])
	require.Equal(t, Version, body.SystemInfo["version"])
	require.Equal(t, BuildDate, body.SystemInfo["build_date"])
	require.Equal(t, BuildNumber, body.SystemInfo["build_number"])
	require.Equal(t, "Enterprise", body.SystemInfo["license"])
	require.Equal(t, "Production", body.SystemInfo["environment"])
	require.Equal(t, strings.TrimPrefix(runtime.Version(), "go"), body.SystemInfo["go_version"])
	require.Equal(t, runtime.GOOS+"/"+runtime.GOARCH, body.SystemInfo["platform"])

	require.Len(t, body.Features, 4)
	require.Equal(t, "安全授权", body.Features[0]["title"])
	require.Len(t, body.Members, 4)
	require.Equal(t, "技术团队", body.Members[0]["name"])
	require.Len(t, body.Links, 4)
	require.Equal(t, "/docs/api", body.Links[0]["url"])

	// 技术栈按名称/分类查找，避免对位置索引的脆弱断言
	require.Len(t, body.TechStack, 8)
	var dbEntry map[string]string
	for _, item := range body.TechStack {
		if item["category"] == "数据库" {
			dbEntry = item
		}
	}
	require.NotNil(t, dbEntry)
	require.Equal(t, "SQLite", dbEntry["name"])
	require.Equal(t, "3.41.2", dbEntry["version"])

	stack := make(map[string]map[string]string, len(body.TechStack))
	for _, item := range body.TechStack {
		stack[item["name"]] = item
	}
	require.Equal(t, "3.5.47", stack["Vue"]["version"])
	require.Equal(t, "3.0.4", stack["Pinia"]["version"])
	require.Equal(t, "状态管理", stack["Pinia"]["category"])
	require.Equal(t, strings.TrimPrefix(runtime.Version(), "go"), stack["Go"]["version"])
	require.Equal(t, strings.TrimPrefix(gin.Version, "v"), stack["Gin"]["version"])
}

func TestDetectDatabaseTech(t *testing.T) {
	// nil DB 回退到默认 SQLite
	name, ver := databaseTech(nil)
	require.Equal(t, "SQLite", name)
	require.Equal(t, "3.41.2", ver)

	// 真实 SQLite 连接读取 sqlite_version()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	defer func() {
		sdb, e := db.DB()
		if e == nil {
			_ = sdb.Close()
		}
	}()

	name, ver = databaseTech(db)
	require.Equal(t, "SQLite", name)
	require.Equal(t, "3.41.2", ver)
}

func TestSystemAboutEnvironmentDetection(t *testing.T) {
	prevGinMode := gin.Mode()
	t.Cleanup(func() { gin.SetMode(prevGinMode) })

	tests := []struct {
		name        string
		ginMode     string
		ginModeEnv  string
		debug       string
		environment string
	}{
		{name: "release without exported GIN_MODE env", ginMode: gin.ReleaseMode, ginModeEnv: "", debug: "", environment: "Production"},
		{name: "release with exported GIN_MODE env", ginMode: gin.ReleaseMode, ginModeEnv: "release", debug: "", environment: "Production"},
		{name: "debug env override", ginMode: gin.ReleaseMode, ginModeEnv: "release", debug: "true", environment: "Development"},
		{name: "non release mode", ginMode: gin.DebugMode, ginModeEnv: "debug", debug: "", environment: "Development"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gin.SetMode(tt.ginMode)
			t.Setenv("GIN_MODE", tt.ginModeEnv)
			t.Setenv("DEBUG", tt.debug)

			require.Equal(t, tt.environment == "Development", IsDebugMode())
			require.Equal(t, tt.environment, getEnvironment())
		})
	}
}
