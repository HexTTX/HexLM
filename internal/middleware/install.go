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
