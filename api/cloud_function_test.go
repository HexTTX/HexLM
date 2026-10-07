package api

import (
	"net/http"
	"testing"

	"hexlm/database/models"
	"hexlm/internal/funcsts/funcststest"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestCloudFunctionAPIKeepsTheAccountAndItsFunctions(t *testing.T) {
	db := setupEnterpriseAPITest(t)
	require.NoError(t, db.AutoMigrate(&models.FuncAccount{}, &models.FuncCredential{}))
	sts := funcststest.New(t, "s3cret-value")
	t.Cleanup(services.UseFuncSTS(sts.Client()))
	call := func(handler gin.HandlerFunc, method, path, owner string, params gin.Params, body any) map[string]any {
		t.Helper()
		response := callEnterpriseAPI(t, handler, method, path, owner, params, body)
		result := map[string]any{"_code": response.Code}
		if response.Code < 300 {
			for key, value := range decodeJSONBody(t, response) {
				result[key] = value
			}
		}
		return result
	}

	overview := call(GetCloudFunctions, http.MethodGet, "/cloud/functions?app_id=end-user-line", endUserTestOwner, nil, nil)
	require.Equal(t, http.StatusOK, overview["_code"])
	require.Nil(t, overview["account"])
	require.EqualValues(t, 100, overview["max_functions"])
	require.Equal(t, http.StatusForbidden, call(GetCloudFunctions, http.MethodGet, "/cloud/functions?app_id=end-user-line", "someone-else", nil, nil)["_code"])

	// Functions wait for the account.
	function := map[string]any{"app_id": "end-user-line", "function_id": "render", "region": "cn-hangzhou", "function_name": "render_pdf"}
	require.Equal(t, http.StatusConflict, call(CreateCloudFunction, http.MethodPost, "/", endUserTestOwner, nil, function)["_code"])
	require.Equal(t, http.StatusBadRequest, call(SaveCloudFunctionAccount, http.MethodPut, "/", endUserTestOwner, nil,
		map[string]any{"app_id": "end-user-line", "key_id": "LTAI5tAbCdEfGh8Q2", "key_secret": "s3cret-value", "role_arn": "not-an-arn"})["_code"])
	account := call(SaveCloudFunctionAccount, http.MethodPut, "/", endUserTestOwner, nil,
		map[string]any{"app_id": "end-user-line", "key_id": "LTAI5tAbCdEfGh8Q2", "key_secret": "s3cret-value", "role_arn": "acs:ram::1234567890:role/hexlm-fc"})
	require.Equal(t, http.StatusOK, account["_code"])
	require.Equal(t, "LTAI5t****8Q2", account["key_id_masked"])
	require.Equal(t, "alue", account["secret_tail"])
	require.NotContains(t, account, "vendor_key")

	tested := call(TestCloudFunctionAccount, http.MethodPost, "/", endUserTestOwner, nil, map[string]any{"app_id": "end-user-line"})
	require.Equal(t, true, tested["ok"])
	require.NotEmpty(t, tested["expires_at"])
	sts.Set("NoPermission", false)
	tested = call(TestCloudFunctionAccount, http.MethodPost, "/", endUserTestOwner, nil, map[string]any{"app_id": "end-user-line"})
	require.Equal(t, false, tested["ok"])
	require.Equal(t, "NoPermission", tested["error_code"])
	require.Equal(t, http.StatusOK, call(RotateCloudFunctionSecret, http.MethodPost, "/", endUserTestOwner, nil,
		map[string]any{"app_id": "end-user-line", "key_secret": "n3w-secret"})["_code"])

	created := call(CreateCloudFunction, http.MethodPost, "/", endUserTestOwner, nil, function)
	require.Equal(t, http.StatusCreated, created["_code"])
	id := created["id"].(string)
	require.Equal(t, http.StatusConflict, call(CreateCloudFunction, http.MethodPost, "/", endUserTestOwner, nil, function)["_code"])
	params := gin.Params{{Key: "id", Value: id}}
	updated := call(UpdateCloudFunction, http.MethodPut, "/", endUserTestOwner, params, map[string]any{"region": "cn-beijing", "function_name": "render_v2"})
	require.Equal(t, http.StatusOK, updated["_code"])
	require.Equal(t, "render", updated["function_id"])
	require.Equal(t, http.StatusNotFound, call(UpdateCloudFunction, http.MethodPut, "/", "someone-else", params, map[string]any{"region": "cn-beijing", "function_name": "x"})["_code"])
	require.Equal(t, http.StatusOK, call(DeleteCloudFunction, http.MethodDelete, "/", endUserTestOwner, params, nil)["_code"])

	var logs []models.OperationLog
	require.NoError(t, db.Where("module = ?", funcAuditModule).Order("created_at").Find(&logs).Error)
	actions := make([]string, 0, len(logs))
	for _, log := range logs {
		actions = append(actions, log.Action)
		require.NotContains(t, log.Detail, "s3cret")
		require.NotContains(t, log.Detail, "n3w-secret")
	}
	require.ElementsMatch(t, []string{"account_save", "account_rotate", "create", "update", "delete"}, actions)
}
