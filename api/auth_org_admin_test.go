package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

func TestEnterpriseAdminsSignInAndSeeTheirOrganization(t *testing.T) {
	env := setupAuthTestEnv(t)
	require.NoError(t, env.db.AutoMigrate(&models.Organization{}))
	require.NoError(t, env.db.Create(&models.Organization{
		OrganizationID: "org-lab", AppID: env.app1.AppID, Name: "Lab", SeatCap: 2, MemberMode: models.OrgMemberShared,
		Status: models.OrgStatusActive, CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}).Error)
	hash, err := bcrypt.GenerateFromPassword([]byte("Lab-Admin-9"), bcrypt.MinCost)
	require.NoError(t, err)
	orgID := "org-lab"
	require.NoError(t, env.db.Create(&models.User{
		UserID: "org-admin", Username: "lab_admin", PasswordHash: string(hash), Role: models.UserRoleOrgAdmin,
		Status: models.AdminAccountStatusEnabled, OrganizationID: &orgID,
	}).Error)

	router := gin.New()
	router.POST("/auth/login", Login)
	router.GET("/auth/me", GetProfile)
	router.PUT("/auth/me", UpdateProfile)
	send := func(method, path, token string, body any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	login := send(http.MethodPost, "/auth/login", "", map[string]any{"username": "lab_admin", "password": "Lab-Admin-9"})
	require.Equal(t, http.StatusOK, login.Code, login.Body.String())
	var signedIn map[string]any
	require.NoError(t, json.Unmarshal(login.Body.Bytes(), &signedIn))
	require.Equal(t, models.UserRoleOrgAdmin, signedIn["user"].(map[string]any)["role"])
	token := signedIn["access_token"].(string)
	var sessions int64
	require.NoError(t, env.db.Model(&models.Session{}).Where("app_id = ? AND user_id = ?", models.AdminConsoleAppID, "org-admin").Count(&sessions).Error)
	require.EqualValues(t, 1, sessions, "enterprise admins keep a console session like the owner")

	profile := send(http.MethodGet, "/auth/me", token, nil)
	require.Equal(t, http.StatusOK, profile.Code, profile.Body.String())
	var me map[string]any
	require.NoError(t, json.Unmarshal(profile.Body.Bytes(), &me))
	organization := me["organization"].(map[string]any)
	require.Equal(t, "Lab", organization["name"])
	require.Equal(t, env.app1.Name, organization["line_name"])

	changed := send(http.MethodPut, "/auth/me", token, map[string]any{"old_password": "Lab-Admin-9", "new_password": "Lab-Admin-10"})
	require.Equal(t, http.StatusOK, changed.Code, changed.Body.String())
}
