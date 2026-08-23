/******************************************************************************
 *  File: internal/middleware/install.go
 *  Description: HTTP middleware for install, exposing InstallGuard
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

package middleware

import (
	"hexlm/database/core"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

func InstallGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		if core.IsRuntimeInstalled() {
			c.Next()
			return
		}

		path := c.Request.URL.Path
		if path == "/install" || path == "/ping" || isInstallAPIPath(path) || strings.HasPrefix(path, "/assets/") || path == "/favicon.ico" {
			c.Next()
			return
		}

		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{
			"error":            "系统尚未完成安装",
			"install_required": true,
		})
	}
}

func isInstallAPIPath(path string) bool {
	return path == "/api/install" || strings.HasPrefix(path, "/api/install/")
}
