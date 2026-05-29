package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"golang.org/x/time/rate"
)

func TestRateLimitMiddlewareAllowsRequestsWithinLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(RateLimitMiddleware(rate.Limit(1000), 2))
	router.GET("/limited", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req := httptest.NewRequest(http.MethodGet, "/limited", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
}

func TestRateLimitMiddlewareRejectsRequestsOverLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(RateLimitMiddleware(rate.Limit(1000), 1))
	router.GET("/limited", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req1 := httptest.NewRequest(http.MethodGet, "/limited", nil)
	rec1 := httptest.NewRecorder()
	router.ServeHTTP(rec1, req1)
	require.Equal(t, http.StatusOK, rec1.Code)

	req2 := httptest.NewRequest(http.MethodGet, "/limited", nil)
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, req2)

	require.Equal(t, http.StatusTooManyRequests, rec2.Code)

	var body map[string]any
	require.NoError(t, json.Unmarshal(rec2.Body.Bytes(), &body))
	require.Equal(t, "请求过于频繁，请稍后再试", body["error"])
	require.Equal(t, "Rate limit exceeded", body["message"])
}

func TestRateLimitMiddlewareSeparatesClientIPCounters(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(RateLimitMiddleware(rate.Limit(1000), 1))
	router.GET("/limited", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req1 := httptest.NewRequest(http.MethodGet, "/limited", nil)
	req1.RemoteAddr = "192.0.2.1:1234"
	rec1 := httptest.NewRecorder()
	router.ServeHTTP(rec1, req1)
	require.Equal(t, http.StatusOK, rec1.Code)

	req2 := httptest.NewRequest(http.MethodGet, "/limited", nil)
	req2.RemoteAddr = "192.0.2.2:1234"
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, req2)

	require.Equal(t, http.StatusOK, rec2.Code)
}

func TestMultiLevelRateLimitMiddlewareSeparatesUserCounters(t *testing.T) {
	require.NoError(t, kit.InitLogger("", "error", false))
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.GET("/limited/:user", func(c *gin.Context) {
		c.Set("agent_id", c.Param("user"))
	}, MultiLevelRateLimitMiddleware(rate.Limit(1000), 1, rate.Limit(1000), 1), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	first := httptest.NewRequest(http.MethodGet, "/limited/agent-a", nil)
	first.RemoteAddr = "192.0.2.10:1234"
	firstRec := httptest.NewRecorder()
	router.ServeHTTP(firstRec, first)
	require.Equal(t, http.StatusOK, firstRec.Code)

	sameUser := httptest.NewRequest(http.MethodGet, "/limited/agent-a", nil)
	sameUser.RemoteAddr = "192.0.2.10:1234"
	sameUserRec := httptest.NewRecorder()
	router.ServeHTTP(sameUserRec, sameUser)
	require.Equal(t, http.StatusTooManyRequests, sameUserRec.Code)

	otherUser := httptest.NewRequest(http.MethodGet, "/limited/agent-b", nil)
	otherUser.RemoteAddr = "192.0.2.10:1234"
	otherUserRec := httptest.NewRecorder()
	router.ServeHTTP(otherUserRec, otherUser)
	require.Equal(t, http.StatusOK, otherUserRec.Code)
}
