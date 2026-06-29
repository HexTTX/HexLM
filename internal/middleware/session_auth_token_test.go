package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// SessionToken 只能通过 X-Session-Token 头传递，不接受 URL query。
// query 参数会泄漏到访问日志、Referer、浏览器历史与代理日志中。
func TestSessionAuthRejectsTokenFromQuery(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(SessionAuth())
	router.GET("/protected", func(c *gin.Context) { c.String(http.StatusOK, "ok") })

	req := httptest.NewRequest(http.MethodGet, "/protected?token=session_secret_from_url", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusUnauthorized, rec.Code, "query token 不应被接受")
	require.Contains(t, rec.Body.String(), "未登录", "应走到空 token 路径，而非会话校验路径")
}
