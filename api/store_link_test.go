package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestStoreLinkAPIOpensRotatesAndTakesBackLinks(t *testing.T) {
	db := setupCreateAppSecurityTest(t)
	require.NoError(t, db.AutoMigrate(&models.Agent{}, &models.StoreLink{}))
	createLineTestApp(t, db, "line-links", "links-owner", "account")
	createLineTestApp(t, db, "line-foreign", "someone-else", "account")
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-zhang", UserID: "links-owner", Name: "张三", Status: models.AgentStatusActive, Username: "zhang"}).Error)

	call := func(handler gin.HandlerFunc, method, sid, storeID, body string) *httpResponse {
		params := gin.Params{{Key: "sid", Value: sid}}
		if storeID != "" {
			params = append(params, gin.Param{Key: "storeId", Value: storeID})
		}
		recorder := callPayCaseHandler(t, handler, method, "/api/v1/lines/"+sid+"/store-links", "links-owner", params, body)
		return &httpResponse{code: recorder.Code, body: recorder.Body.Bytes()}
	}

	response := call(GetStoreLinks, http.MethodGet, "line-links", "", "")
	require.Equal(t, http.StatusOK, response.code, string(response.body))
	var list services.StoreLinkList
	require.NoError(t, json.Unmarshal(response.body, &list))
	require.Len(t, list.Items, 1)
	owner := list.Items[0].StoreID
	require.Equal(t, []services.StoreLinkAgent{{AgentID: "agent-zhang", Name: "张三"}}, list.Unlinked)

	require.Equal(t, http.StatusNotFound, call(GetStoreLinks, http.MethodGet, "line-foreign", "", "").code, "another owner's line")
	require.Equal(t, http.StatusBadRequest, call(OpenStoreLink, http.MethodPost, "line-links", "", `{}`).code)

	response = call(OpenStoreLink, http.MethodPost, "line-links", "", `{"agent_id":"agent-zhang"}`)
	require.Equal(t, http.StatusOK, response.code, string(response.body))
	var opened services.StoreLinkView
	require.NoError(t, json.Unmarshal(response.body, &opened))
	require.Equal(t, http.StatusConflict, call(OpenStoreLink, http.MethodPost, "line-links", "", `{"agent_id":"agent-zhang"}`).code)

	response = call(RotateStoreLink, http.MethodPost, "line-links", opened.StoreID, "")
	require.Equal(t, http.StatusOK, response.code, string(response.body))
	var rotated services.StoreLinkView
	require.NoError(t, json.Unmarshal(response.body, &rotated))
	require.NotEqual(t, opened.StoreID, rotated.StoreID)
	require.Equal(t, http.StatusConflict, call(RotateStoreLink, http.MethodPost, "line-links", opened.StoreID, "").code)

	require.Equal(t, http.StatusBadRequest, call(RetireStoreLink, http.MethodPost, "line-links", owner, "").code, "the owner's link is only replaced")
	require.Equal(t, http.StatusOK, call(RetireStoreLink, http.MethodPost, "line-links", rotated.StoreID, "").code)
	require.Equal(t, http.StatusNotFound, call(RetireStoreLink, http.MethodPost, "line-links", "stNoSuchLink000001", "").code)

	var logs []models.OperationLog
	require.NoError(t, db.Where("module = ?", storeLinkAuditModule).Order("created_at").Find(&logs).Error)
	require.Len(t, logs, 3)
	for i, action := range []string{"open_link", "rotate_link", "retire_link"} {
		require.Equal(t, action, logs[i].Action)
		require.Contains(t, logs[i].Detail, "游商 张三", "the log names whose link it was")
	}
}

type httpResponse struct {
	code int
	body []byte
}
