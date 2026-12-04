package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const oauthTestOwner = "oauth-owner"

func setupOAuthAppTest(t *testing.T) *gorm.DB {
	t.Helper()
	db := setupCreateAppSecurityTest(t)
	require.NoError(t, db.AutoMigrate(&models.OAuthApp{}, &models.OAuthBinding{}))
	return db
}

func invokeOAuthHandler(t *testing.T, handler gin.HandlerFunc, method, ownerID, issuer, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "/api/v1/system/oauth-apps/"+issuer, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = req
	c.Set("user_id", ownerID)
	c.Params = gin.Params{{Key: "issuer", Value: issuer}}
	handler(c)
	return recorder
}

func listOAuthApps(t *testing.T, ownerID string) []services.OAuthAppView {
	t.Helper()
	recorder := invokeOAuthHandler(t, GetOAuthApps, http.MethodGet, ownerID, "", "")
	require.Equal(t, http.StatusOK, recorder.Code)
	var body struct {
		Items []services.OAuthAppView `json:"items"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
	return body.Items
}

func TestGetOAuthAppsListsEveryIssuerBeforeSetup(t *testing.T) {
	setupOAuthAppTest(t)

	items := listOAuthApps(t, oauthTestOwner)
	require.Len(t, items, 3)
	require.Equal(t, []string{"wechat", "qq", "douyin"}, []string{items[0].Issuer, items[1].Issuer, items[2].Issuer})
	for _, item := range items {
		require.False(t, item.Configured)
		require.Empty(t, item.CallbackURL)
	}
}

func TestUpdateOAuthAppStoresEncryptedSecretAndNeverReturnsIt(t *testing.T) {
	db := setupOAuthAppTest(t)

	recorder := invokeOAuthHandler(t, UpdateOAuthApp, http.MethodPut, oauthTestOwner, "wechat",
		`{"app_id":"wx1234567890","app_secret":"secret-value-1","enabled":true}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.NotContains(t, recorder.Body.String(), "secret-value-1")

	var row models.OAuthApp
	require.NoError(t, db.Where("user_id = ? AND issuer = ?", oauthTestOwner, "wechat").First(&row).Error)
	require.NotEqual(t, "secret-value-1", row.AppSecret, "the secret is stored encrypted")
	plain, err := kit.DecryptBoundKey(row.AppSecret, "oauth_app", row.UserID+":"+row.Issuer, "app_secret")
	require.NoError(t, err)
	require.Equal(t, "secret-value-1", plain)

	items := listOAuthApps(t, oauthTestOwner)
	require.True(t, items[0].Configured)
	require.True(t, items[0].SecretSet)
	require.True(t, items[0].Enabled)
	require.Equal(t, "/api/oauth/callback/wechat", items[0].CallbackURL, "the address is fixed per issuer")
	require.NotContains(t, mustJSON(t, items), "secret-value-1")

	// Leaving the secret out keeps it; false is stored as false.
	recorder = invokeOAuthHandler(t, UpdateOAuthApp, http.MethodPut, oauthTestOwner, "wechat", `{"app_id":"wx0987654321","enabled":false}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var updated models.OAuthApp
	require.NoError(t, db.Where("id = ?", row.ID).First(&updated).Error)
	require.Equal(t, row.AppSecret, updated.AppSecret)
	require.Equal(t, "wx0987654321", updated.AppID)
	require.False(t, updated.Enabled)
}

func TestUpdateOAuthAppRejectsInvalidInput(t *testing.T) {
	db := setupOAuthAppTest(t)

	cases := map[string][2]string{
		"unknown issuer":       {"github", `{"app_id":"abcd1234","app_secret":"s","enabled":true}`},
		"first save no secret": {"qq", `{"app_id":"abcd1234","enabled":true}`},
		"bad app id":           {"qq", `{"app_id":"has space","app_secret":"s","enabled":true}`},
		"secret with spaces":   {"qq", `{"app_id":"abcd1234","app_secret":"a b","enabled":true}`},
		"missing enabled":      {"qq", `{"app_id":"abcd1234","app_secret":"s"}`},
		"unknown field":        {"qq", `{"app_id":"abcd1234","app_secret":"s","enabled":true,"x":1}`},
	}
	for name, tc := range cases {
		recorder := invokeOAuthHandler(t, UpdateOAuthApp, http.MethodPut, oauthTestOwner, tc[0], tc[1])
		require.Equal(t, http.StatusBadRequest, recorder.Code, name)
	}
	var count int64
	require.NoError(t, db.Model(&models.OAuthApp{}).Count(&count).Error)
	require.Zero(t, count)
}

func TestOAuthAppsAreScopedToTheirOwnerAndCanBeCleared(t *testing.T) {
	db := setupOAuthAppTest(t)

	recorder := invokeOAuthHandler(t, UpdateOAuthApp, http.MethodPut, oauthTestOwner, "qq", `{"app_id":"101234567","app_secret":"qq-secret","enabled":true}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())

	// Another owner sees nothing and cannot clear it.
	require.False(t, listOAuthApps(t, "another-owner")[1].Configured)
	require.Equal(t, http.StatusOK, invokeOAuthHandler(t, DeleteOAuthApp, http.MethodDelete, "another-owner", "qq", "").Code)
	require.True(t, listOAuthApps(t, oauthTestOwner)[1].Configured)

	require.Equal(t, http.StatusOK, invokeOAuthHandler(t, DeleteOAuthApp, http.MethodDelete, oauthTestOwner, "qq", "").Code)
	require.False(t, listOAuthApps(t, oauthTestOwner)[1].Configured)
	var count int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ?", "oauth_app").Count(&count).Error)
	require.Equal(t, int64(2), count)
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	body, err := json.Marshal(value)
	require.NoError(t, err)
	return string(body)
}
