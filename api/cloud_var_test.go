package api

import (
	"net/http"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestCloudVarAPIKeepsLineKeysForTheOwner(t *testing.T) {
	db := setupEndUserAPITest(t)
	require.NoError(t, db.Create(&models.EditionBase{AppID: "end-user-line", FeatCodes: "pro"}).Error)
	call := func(handler gin.HandlerFunc, method, path, owner string, params gin.Params, body any) map[string]any {
		t.Helper()
		response := callEnterpriseAPI(t, handler, method, path, owner, params, body)
		result := decodeJSONBody(t, response)
		result["_code"] = float64(response.Code)
		return result
	}

	created := call(CreateCloudVar, http.MethodPost, "/", endUserTestOwner, nil, map[string]any{
		"app_id": "end-user-line", "key": "ad.home", "value": `{"text":"sale"}`, "required_feat": "pro", "note": "home banner",
	})
	require.EqualValues(t, http.StatusCreated, created["_code"], created)
	id := created["entry_id"].(string)

	for _, tc := range []struct {
		body map[string]any
		code int
	}{
		{map[string]any{"app_id": "end-user-line", "key": "ad.home", "value": "x"}, http.StatusConflict},
		{map[string]any{"app_id": "end-user-line", "key": "has space", "value": "x"}, http.StatusBadRequest},
		{map[string]any{"app_id": "end-user-line", "key": "locked", "value": "x", "required_feat": "typo"}, http.StatusBadRequest},
		{map[string]any{"app_id": "end-user-line", "key": "noted", "value": "x", "note": string(make([]rune, 101))}, http.StatusBadRequest},
	} {
		response := callEnterpriseAPI(t, CreateCloudVar, http.MethodPost, "/", endUserTestOwner, nil, tc.body)
		require.Equal(t, tc.code, response.Code, "%v: %s", tc.body["key"], response.Body.String())
	}
	require.Equal(t, http.StatusForbidden, callEnterpriseAPI(t, CreateCloudVar, http.MethodPost, "/", "someone-else", nil,
		map[string]any{"app_id": "end-user-line", "key": "theirs", "value": "x"}).Code)

	now := time.Now()
	require.NoError(t, db.Create(&models.CloudVarEntry{EntryID: "user-1", AppID: "end-user-line", Scope: models.CloudVarScopeUser, EndUserID: "someone", Key: "theme", Value: "dark", CreatedAt: now, UpdatedAt: now}).Error)
	shadow := call(GetCloudVarUserKeys, http.MethodGet, "/?app_id=end-user-line&key=theme", endUserTestOwner, nil, nil)
	require.EqualValues(t, 1, shadow["count"])

	listed := call(GetCloudVars, http.MethodGet, "/?app_id=end-user-line", endUserTestOwner, nil, nil)
	items := listed["items"].([]any)
	require.Len(t, items, 1, "user keys are never listed")
	require.Equal(t, "home banner", items[0].(map[string]any)["note"])
	require.EqualValues(t, 200, listed["max_keys"])

	updated := call(UpdateCloudVar, http.MethodPut, "/", endUserTestOwner, gin.Params{{Key: "id", Value: id}}, map[string]any{"key": "renamed", "value": "plain", "required_feat": ""})
	require.EqualValues(t, http.StatusOK, updated["_code"], updated)
	require.Equal(t, "ad.home", updated["key"], "a key is never renamed")
	require.Empty(t, updated["required_feat"])
	require.Equal(t, http.StatusNotFound, callEnterpriseAPI(t, UpdateCloudVar, http.MethodPut, "/", endUserTestOwner, gin.Params{{Key: "id", Value: "user-1"}}, map[string]any{"value": "x"}).Code,
		"a user key is not reachable from the console")
	require.Equal(t, http.StatusNotFound, callEnterpriseAPI(t, DeleteCloudVar, http.MethodDelete, "/", "someone-else", gin.Params{{Key: "id", Value: id}}, nil).Code,
		"another owner's key answers like a missing one")
	require.Equal(t, http.StatusForbidden, callEnterpriseAPI(t, GetCloudVars, http.MethodGet, "/?app_id=end-user-line", "someone-else", nil, nil).Code)

	require.Equal(t, http.StatusOK, callEnterpriseAPI(t, DeleteCloudVar, http.MethodDelete, "/", endUserTestOwner, gin.Params{{Key: "id", Value: id}}, nil).Code)
	var actions []string
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ?", cloudVarAuditModule).Order("created_at").Pluck("action", &actions).Error)
	require.Equal(t, []string{"create", "update", "delete"}, actions)
	var details []string
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ?", cloudVarAuditModule).Pluck("detail", &details).Error)
	for _, detail := range details {
		require.NotContains(t, detail, "sale", "the audit names the key, never the value")
	}
}
