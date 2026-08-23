/******************************************************************************
 *  File: api/dashboard_geo.go
 *  Description: HTTP API handlers for dashboard, exposing GetDashboardGeoMap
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
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

var geoMapHTTPClient = &http.Client{Timeout: 5 * time.Second}
var geoMapDataVBaseURL = "https://geo.datav.aliyun.com/areas_v3/bound"
var geoMapWorldURL = "https://cdn.jsdelivr.net/npm/echarts@4.9.0/map/json/world.json" // #nosec G101 -- public map asset URL, not a credential

const maxGeoMapResponseBytes = 16 * 1024 * 1024

var allowedGeoMapAdcodes = map[int]struct{}{
	100000: {},
	110000: {}, 120000: {}, 130000: {}, 140000: {}, 150000: {},
	210000: {}, 220000: {}, 230000: {},
	310000: {}, 320000: {}, 330000: {}, 340000: {}, 350000: {}, 360000: {}, 370000: {},
	410000: {}, 420000: {}, 430000: {}, 440000: {}, 450000: {}, 460000: {},
	500000: {}, 510000: {}, 520000: {}, 530000: {}, 540000: {},
	610000: {}, 620000: {}, 630000: {}, 640000: {}, 650000: {},
	710000: {}, 810000: {}, 820000: {},
}

// GetDashboardGeoMap proxies fixed dashboard map JSON assets through the same-origin API.
func GetDashboardGeoMap(c *gin.Context) {
	targetURL, ok := dashboardGeoMapURL(c)
	if !ok {
		return
	}

	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodGet, targetURL, nil)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to build map request"})
		return
	}
	req.Header.Set("Accept", "application/json")

	resp, err := geoMapHTTPClient.Do(req)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "failed to fetch map data"})
		return
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound {
		c.JSON(http.StatusNotFound, gin.H{"error": "map data not found"})
		return
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		c.JSON(http.StatusBadGateway, gin.H{"error": "map data upstream failed"})
		return
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxGeoMapResponseBytes+1))
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "failed to read map data"})
		return
	}
	if len(data) > maxGeoMapResponseBytes {
		c.JSON(http.StatusBadGateway, gin.H{"error": "map data exceeds size limit"})
		return
	}
	if !json.Valid(data) {
		c.JSON(http.StatusBadGateway, gin.H{"error": "map data upstream returned invalid JSON"})
		return
	}

	c.Header("Cache-Control", "public, max-age=86400")
	c.Data(http.StatusOK, "application/json; charset=utf-8", data)
}

func dashboardGeoMapURL(c *gin.Context) (string, bool) {
	if c.Query("world") == "true" {
		return geoMapWorldURL, true
	}

	adcode, err := strconv.Atoi(c.Query("adcode"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid map adcode"})
		return "", false
	}
	if _, ok := allowedGeoMapAdcodes[adcode]; !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported map adcode"})
		return "", false
	}

	suffix := ""
	if c.Query("full") == "true" {
		suffix = "_full"
	}
	return fmt.Sprintf("%s/%d%s.json", strings.TrimRight(geoMapDataVBaseURL, "/"), adcode, suffix), true
}
