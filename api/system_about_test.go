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
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGetSystemAboutReturnsVersionEnvironmentAndSections(t *testing.T) {
	gin.SetMode(gin.TestMode)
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
	require.Equal(t, runtime.Version(), body.SystemInfo["go_version"])
	require.Equal(t, runtime.GOOS+"/"+runtime.GOARCH, body.SystemInfo["platform"])

	require.Len(t, body.Features, 4)
	require.Equal(t, "安全授权", body.Features[0]["title"])
	require.Len(t, body.TechStack, 8)
	require.Equal(t, "Go", body.TechStack[4]["name"])
	require.Equal(t, runtime.Version(), body.TechStack[4]["version"])
	require.Len(t, body.Members, 4)
	require.Equal(t, "技术团队", body.Members[0]["name"])
	require.Len(t, body.Links, 4)
	require.Equal(t, "/docs/api", body.Links[0]["url"])
}

func TestSystemAboutEnvironmentDetection(t *testing.T) {
	tests := []struct {
		name        string
		ginMode     string
		debug       string
		environment string
	}{
		{name: "release", ginMode: "release", debug: "", environment: "Production"},
		{name: "debug env override", ginMode: "release", debug: "true", environment: "Development"},
		{name: "non release mode", ginMode: "debug", debug: "", environment: "Development"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("GIN_MODE", tt.ginMode)
			t.Setenv("DEBUG", tt.debug)

			require.Equal(t, tt.environment == "Development", IsDebugMode())
			require.Equal(t, tt.environment, getEnvironment())
		})
	}
}
