/******************************************************************************
 *  File: internal/middleware/sqlite_write_admission.go
 *  Description: HTTP middleware for sqlite write admission, exposing SQLiteWriteAdmissionMiddleware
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
	"strings"

	"hexlm/config"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"

	"github.com/gin-gonic/gin"
)

// SQLiteWriteAdmissionMiddleware protects lightweight SQLite deployments from
// accumulating write requests that would otherwise wait for database locks.
func SQLiteWriteAdmissionMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !requiresSQLiteWriteAdmission(c) || !strings.EqualFold(config.GetDatabaseType(), "sqlite") {
			c.Next()
			return
		}

		release, acquired := kit.TryAcquireSQLiteWriteAdmission()
		if acquired {
			c.Set("sqlite_write_admission_held", true)
			defer release()
			c.Next()
			return
		}
		if alert.IsEnabled() {
			alert.SendEvent(
				"runtime.sqlite_write_backpressure",
				alert.LevelWarning,
				"runtime:sqlite_write_backpressure",
				"SQLite 写入负载保护",
				"SQLite 写入请求已因并发闸门满载被拒绝",
				alert.Field{Key: "method", Value: c.Request.Method},
				alert.Field{Key: "path", Value: c.FullPath()},
			)
		}
		kit.Error(c, http.StatusServiceUnavailable, "SQLite 写入繁忙，请稍后重试")
		c.Abort()
	}
}

func requiresSQLiteWriteAdmission(c *gin.Context) bool {
	switch c.Request.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return !bypassesGlobalSQLiteWriteAdmission(c)
	default:
		return false
	}
}

// bypassesGlobalSQLiteWriteAdmission lists routes that either do not mutate
// database state or acquire the shared permit at their actual write boundary.
// Unknown POST routes stay protected by default. The terminal protocol answers
// every failure with a frame, never with this middleware's JSON, and its
// heartbeats and daily checks do not write.
func bypassesGlobalSQLiteWriteAdmission(c *gin.Context) bool {
	return c.Request.Method == http.MethodPost && (c.FullPath() == "/term" || c.FullPath() == "/client/access/decision" || c.FullPath() == "/client/heartbeat" || c.FullPath() == "/client/login" || c.FullPath() == "/api/v1/system/webhooks/:id/test")
}
