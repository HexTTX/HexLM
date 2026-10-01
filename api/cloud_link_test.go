package api

import (
	"net/http"
	"testing"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestCloudLinkAPIKeepsHostedLinksForTheOwner(t *testing.T) {
	db := setupEndUserAPITest(t)
	require.NoError(t, db.AutoMigrate(&models.LinkHostEntry{}))
	require.NoError(t, db.Create(&models.EditionBase{AppID: "end-user-line", FeatCodes: "pro"}).Error)

	response := callEnterpriseAPI(t, CreateCloudLink, http.MethodPost, "/", endUserTestOwner, nil, map[string]any{
		"app_id": "end-user-line", "key": "tutorial.intro", "target_url": "https://cdn.example.com/intro.mp4", "required_feat": "pro", "note": "入门视频",
	})
	require.Equal(t, http.StatusCreated, response.Code, response.Body.String())
	id := decodeJSONBody(t, response)["entry_id"].(string)

	for _, tc := range []struct {
		url  string
		code int
	}{
		{"javascript:alert(1)", http.StatusBadRequest},
		{"data:text/html,hi", http.StatusBadRequest},
		{"ftp://files.example.com/a.zip", http.StatusBadRequest},
		{"https://", http.StatusBadRequest},
		{"https://user:pass@example.com/a", http.StatusBadRequest},
		{"https://cdn.example.com/has space.mp4", http.StatusBadRequest},
	} {
		got := callEnterpriseAPI(t, CreateCloudLink, http.MethodPost, "/", endUserTestOwner, nil, map[string]any{"app_id": "end-user-line", "key": "bad.link", "target_url": tc.url})
		require.Equal(t, tc.code, got.Code, tc.url)
	}
	require.Equal(t, http.StatusConflict, callEnterpriseAPI(t, CreateCloudLink, http.MethodPost, "/", endUserTestOwner, nil,
		map[string]any{"app_id": "end-user-line", "key": "tutorial.intro", "target_url": "https://example.com"}).Code)
	require.Equal(t, http.StatusForbidden, callEnterpriseAPI(t, GetCloudLinks, http.MethodGet, "/?app_id=end-user-line", "someone-else", nil, nil).Code)

	listed := decodeJSONBody(t, callEnterpriseAPI(t, GetCloudLinks, http.MethodGet, "/?app_id=end-user-line", endUserTestOwner, nil, nil))
	require.Len(t, listed["items"], 1)
	require.Equal(t, "入门视频", listed["items"].([]any)[0].(map[string]any)["note"])
	require.EqualValues(t, 2048, listed["max_url_chars"])

	updated := callEnterpriseAPI(t, UpdateCloudLink, http.MethodPut, "/", endUserTestOwner, gin.Params{{Key: "id", Value: id}},
		map[string]any{"key": "renamed", "target_url": "http://cdn.example.com/intro-v2.mp4"})
	require.Equal(t, http.StatusOK, updated.Code, updated.Body.String())
	body := decodeJSONBody(t, updated)
	require.Equal(t, "tutorial.intro", body["key"], "a key is never renamed")
	require.Empty(t, body["required_feat"])
	require.Equal(t, http.StatusNotFound, callEnterpriseAPI(t, DeleteCloudLink, http.MethodDelete, "/", "someone-else", gin.Params{{Key: "id", Value: id}}, nil).Code)
	require.Equal(t, http.StatusOK, callEnterpriseAPI(t, DeleteCloudLink, http.MethodDelete, "/", endUserTestOwner, gin.Params{{Key: "id", Value: id}}, nil).Code)

	var actions []string
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ?", linkHostAuditModule).Order("created_at").Pluck("action", &actions).Error)
	require.Equal(t, []string{"create", "update", "delete"}, actions)
}
