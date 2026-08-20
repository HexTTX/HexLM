package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/mcp"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupMCPAuthMiddlewareTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open("file:"+strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.User{}, &models.MCPToken{}))
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func createMCPAuthToken(t *testing.T, db *gorm.DB, userID string) services.IssuedMCPToken {
	t.Helper()
	require.NoError(t, db.Create(&models.User{
		UserID:       userID,
		Username:     userID,
		PasswordHash: "hash",
		Role:         models.UserRoleAdmin,
		Status:       models.AdminAccountStatusEnabled,
	}).Error)
	issued, err := services.NewMCPTokenService(db).Issue(services.MCPTokenIssueInput{
		OwnerUserID:     userID,
		Name:            "MCP integration",
		PermissionLevel: models.MCPTokenPermissionReadOnly,
		ExpiresAt:       time.Now().Add(time.Hour),
	})
	require.NoError(t, err)
	return issued
}

func mcpAuthTestRouter(db *gorm.DB) *gin.Engine {
	router := gin.New()
	router.GET("/mcp", MCPAuthMiddleware(db), func(c *gin.Context) {
		principal, ok := MCPPrincipalFromContext(c)
		requestPrincipal, requestOK := mcp.PrincipalFromContext(c.Request.Context())
		if !ok || !requestOK {
			c.Status(http.StatusInternalServerError)
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"token_id":         principal.TokenID,
			"request_token_id": requestPrincipal.TokenID,
			"user_id":          principal.UserID,
		})
	})
	return router
}

func callMCPAuthEndpoint(router *gin.Engine, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/mcp", nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestMCPAuthMiddlewareRejectsMissingMalformedAndBrowserJWTs(t *testing.T) {
	db := setupMCPAuthMiddlewareTestDB(t)
	router := mcpAuthTestRouter(db)

	oldSecret := kit.SecretKey
	kit.SecretKey = []byte("test-mcp-browser-jwt-secret-32-bytes")
	t.Cleanup(func() { kit.SecretKey = oldSecret })
	accessToken, refreshToken, err := kit.GenerateTokenPair("browser-user", "browser", models.UserRoleAdmin)
	require.NoError(t, err)

	for name, token := range map[string]string{
		"missing":     "",
		"malformed":   "not-an-mcp-token",
		"access JWT":  accessToken,
		"refresh JWT": refreshToken,
	} {
		t.Run(name, func(t *testing.T) {
			rec := callMCPAuthEndpoint(router, token)
			require.Equal(t, http.StatusUnauthorized, rec.Code)
			require.Equal(t, "Bearer", rec.Header().Get("WWW-Authenticate"))
			if token != "" {
				require.NotContains(t, rec.Body.String(), token)
			}
		})
	}
}

func TestMCPAuthMiddlewareInjectsPrincipalAndTouchesUsage(t *testing.T) {
	db := setupMCPAuthMiddlewareTestDB(t)
	issued := createMCPAuthToken(t, db, "mcp-active-user")

	rec := callMCPAuthEndpoint(mcpAuthTestRouter(db), issued.Plaintext)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), issued.Token.ID)
	require.NotContains(t, rec.Body.String(), issued.Plaintext)

	var stored models.MCPToken
	require.NoError(t, db.Where("token_id = ?", issued.Token.ID).First(&stored).Error)
	require.NotNil(t, stored.LastUsedAt)
}

func TestMCPAuthMiddlewareRechecksTokenAndAccountState(t *testing.T) {
	testCases := []struct {
		name   string
		mutate func(t *testing.T, db *gorm.DB, issued services.IssuedMCPToken)
		status int
	}{
		{
			name: "revoked token",
			mutate: func(t *testing.T, db *gorm.DB, issued services.IssuedMCPToken) {
				_, err := services.NewMCPTokenService(db).Revoke(issued.Token.OwnerUserID, issued.Token.ID)
				require.NoError(t, err)
			},
			status: http.StatusUnauthorized,
		},
		{
			name: "expired token",
			mutate: func(t *testing.T, db *gorm.DB, issued services.IssuedMCPToken) {
				require.NoError(t, db.Model(&models.MCPToken{}).Where("token_id = ?", issued.Token.ID).Update("expires_at", time.Now().Add(-time.Second)).Error)
			},
			status: http.StatusUnauthorized,
		},
		{
			name: "disabled account",
			mutate: func(t *testing.T, db *gorm.DB, issued services.IssuedMCPToken) {
				require.NoError(t, db.Model(&models.User{}).Where("user_id = ?", issued.Token.OwnerUserID).Update("status", models.AdminAccountStatusDisabled).Error)
			},
			status: http.StatusForbidden,
		},
		{
			name: "ineligible role",
			mutate: func(t *testing.T, db *gorm.DB, issued services.IssuedMCPToken) {
				require.NoError(t, db.Model(&models.User{}).Where("user_id = ?", issued.Token.OwnerUserID).Update("role", models.UserRoleReadonlyOps).Error)
			},
			status: http.StatusForbidden,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			db := setupMCPAuthMiddlewareTestDB(t)
			issued := createMCPAuthToken(t, db, "mcp-runtime-user")
			testCase.mutate(t, db, issued)

			rec := callMCPAuthEndpoint(mcpAuthTestRouter(db), issued.Plaintext)
			require.Equal(t, testCase.status, rec.Code)
			require.NotContains(t, rec.Body.String(), issued.Plaintext)
		})
	}
}
