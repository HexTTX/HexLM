/******************************************************************************
 *  File: api/dashboard_geo_test.go
 *  Description: Unit tests for dashboard_geo module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-08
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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGetDashboardGeoMapProxiesWhitelistedAdcode(t *testing.T) {
	gin.SetMode(gin.TestMode)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/areas_v3/bound/100000_full.json", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"features":[{"properties":{"name":"广东省"}}]}`))
	}))
	defer upstream.Close()

	oldBaseURL := geoMapDataVBaseURL
	oldClient := geoMapHTTPClient
	geoMapDataVBaseURL = upstream.URL + "/areas_v3/bound"
	geoMapHTTPClient = upstream.Client()
	t.Cleanup(func() {
		geoMapDataVBaseURL = oldBaseURL
		geoMapHTTPClient = oldClient
	})

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/geo-map?adcode=100000&full=true", nil)

	GetDashboardGeoMap(c)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.JSONEq(t, `{"features":[{"properties":{"name":"广东省"}}]}`, recorder.Body.String())
	require.Equal(t, "application/json; charset=utf-8", recorder.Header().Get("Content-Type"))
}

func TestGetDashboardGeoMapRejectsUnknownAdcode(t *testing.T) {
	gin.SetMode(gin.TestMode)

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/geo-map?adcode=999999", nil)

	GetDashboardGeoMap(c)

	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Contains(t, recorder.Body.String(), "unsupported map adcode")
}

func TestDashboardGeoMapWorldURLUsesAvailableEChartsMapPackage(t *testing.T) {
	gin.SetMode(gin.TestMode)

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/geo-map?world=true", nil)

	targetURL, ok := dashboardGeoMapURL(c)

	require.True(t, ok)
	require.Equal(t, "https://cdn.jsdelivr.net/npm/echarts@4.9.0/map/json/world.json", targetURL)
}

func TestGetDashboardGeoMapUsesTimeoutClient(t *testing.T) {
	require.LessOrEqual(t, geoMapHTTPClient.Timeout, 5*time.Second)
}

func TestGetDashboardGeoMapRejectsInvalidUpstreamPayload(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "empty"},
		{name: "malformed JSON", body: `{"features":`},
		{name: "oversized", body: strings.Repeat(" ", maxGeoMapResponseBytes+1)},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(testCase.body))
			}))
			defer upstream.Close()

			oldBaseURL := geoMapDataVBaseURL
			oldClient := geoMapHTTPClient
			geoMapDataVBaseURL = upstream.URL
			geoMapHTTPClient = upstream.Client()
			t.Cleanup(func() {
				geoMapDataVBaseURL = oldBaseURL
				geoMapHTTPClient = oldClient
			})

			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/geo-map?adcode=100000", nil)

			GetDashboardGeoMap(c)

			require.Equal(t, http.StatusBadGateway, recorder.Code)
		})
	}
}
