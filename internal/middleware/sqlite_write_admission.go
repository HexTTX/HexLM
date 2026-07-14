package middleware

import (
	"net/http"
	"strings"

	"hexlm/config"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"

	"github.com/gin-gonic/gin"
)

var sqliteWriteAdmission = make(chan struct{}, 1)

// SQLiteWriteAdmissionMiddleware protects lightweight SQLite deployments from
// accumulating write requests that would otherwise wait for database locks.
func SQLiteWriteAdmissionMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !requiresSQLiteWriteAdmission(c) || !strings.EqualFold(config.GetDatabaseType(), "sqlite") {
			c.Next()
			return
		}

		select {
		case sqliteWriteAdmission <- struct{}{}:
			defer func() { <-sqliteWriteAdmission }()
			c.Next()
		default:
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
}

func requiresSQLiteWriteAdmission(c *gin.Context) bool {
	switch c.Request.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return !isAuditedReadOnlyPost(c)
	default:
		return false
	}
}

// isAuditedReadOnlyPost lists POST routes whose handlers are verified not to
// mutate database state. Unknown POST routes stay protected by default.
func isAuditedReadOnlyPost(c *gin.Context) bool {
	return c.Request.Method == http.MethodPost && c.FullPath() == "/client/access/decision"
}
