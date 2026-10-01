package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func orgAdminTestRouter() *gin.Engine {
	router := gin.New()
	router.GET("/org", OrgAdminAuthMiddleware(), func(c *gin.Context) {
		value, _ := c.Get(OrgAdminOrganizationKey)
		c.JSON(http.StatusOK, gin.H{"organization_id": value.(*models.Organization).OrganizationID, "user_id": c.GetString("user_id")})
	})
	router.GET("/admin", AdminAuthMiddleware(), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"user_id": c.GetString("user_id")})
	})
	return router
}

// seedConsoleAccount stores a console account with a live console session and returns its token.
func seedConsoleAccount(t *testing.T, db *gorm.DB, user models.User) string {
	t.Helper()
	require.NoError(t, db.Create(&user).Error)
	accessToken, refreshToken, err := kit.GenerateTokenPair(user.UserID, user.Username, user.Role)
	require.NoError(t, err)
	refreshClaims, err := kit.ParseToken(refreshToken)
	require.NoError(t, err)
	require.NoError(t, db.Create(&models.Session{
		SessionID: "session-" + user.UserID, AppID: models.AdminConsoleAppID, UserID: user.UserID,
		SessionToken: refreshClaims.ID, Status: models.SessionStatusOnline, LastHeartbeatAt: time.Now(),
	}).Error)
	return accessToken
}

func requestWith(router *gin.Engine, path, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestOrgAdminAuthMiddlewareAdmitsEnterpriseAdminsToTheirOwnOrganization(t *testing.T) {
	db := setupAdminAuthMiddlewareTest(t)
	require.NoError(t, db.AutoMigrate(&models.Organization{}))
	lab, gone := "org-lab", "org-gone"
	require.NoError(t, db.Create(&models.Organization{
		OrganizationID: lab, AppID: "line-1", Name: "Lab", SeatCap: 2, MemberMode: models.OrgMemberShared,
		Status: models.OrgStatusDisabled, CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}).Error)
	router := orgAdminTestRouter()

	orgAdmin := seedConsoleAccount(t, db, models.User{UserID: "org-admin", Username: "lab_admin", PasswordHash: "hash", Role: models.UserRoleOrgAdmin, Status: models.AdminAccountStatusEnabled, OrganizationID: &lab})
	rec := requestWith(router, "/org", orgAdmin)
	require.Equal(t, http.StatusOK, rec.Code, "a disabled organization still lets its admin in")
	require.Contains(t, rec.Body.String(), lab)

	rec = requestWith(router, "/admin", orgAdmin)
	require.Equal(t, http.StatusForbidden, rec.Code)
	require.Contains(t, rec.Body.String(), "无权访问此接口")

	admin := seedConsoleAccount(t, db, models.User{UserID: "owner", Username: "owner", PasswordHash: "hash", Role: models.UserRoleAdmin, Status: models.AdminAccountStatusEnabled})
	require.Equal(t, http.StatusForbidden, requestWith(router, "/org", admin).Code)

	stopped := seedConsoleAccount(t, db, models.User{UserID: "org-stopped", Username: "lab_stopped", PasswordHash: "hash", Role: models.UserRoleOrgAdmin, Status: models.AdminAccountStatusDisabled, OrganizationID: &lab})
	rec = requestWith(router, "/org", stopped)
	require.Equal(t, http.StatusForbidden, rec.Code)
	require.Contains(t, rec.Body.String(), "账户已停用")

	orphan := seedConsoleAccount(t, db, models.User{UserID: "org-orphan", Username: "gone_admin", PasswordHash: "hash", Role: models.UserRoleOrgAdmin, Status: models.AdminAccountStatusEnabled, OrganizationID: &gone})
	rec = requestWith(router, "/org", orphan)
	require.Equal(t, http.StatusForbidden, rec.Code)
	require.Contains(t, rec.Body.String(), "所属企业已不存在")

	require.Equal(t, http.StatusUnauthorized, requestWith(router, "/org", "not-a-token").Code)
}
