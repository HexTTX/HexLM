package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"hexlm/database/models"
	"hexlm/internal/middleware"
	"hexlm/internal/oidc"
	"hexlm/internal/oidc/oidctest"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func callPortalAPIWithBody(t *testing.T, handler gin.HandlerFunc, org *models.Organization, params gin.Params, body any) *httptest.ResponseRecorder {
	t.Helper()
	return invokeJSONHandler(t, handler, http.MethodPost, "/", body, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", "org-admin")
		c.Set(middleware.OrgAdminOrganizationKey, org)
		c.Params = params
	})
}

func TestPerUserEnterpriseAPIKeepsMembersAndTheIdentitySource(t *testing.T) {
	db := setupEnterpriseAPITest(t)
	provider := oidctest.New(t, "hexlm", "s3cret")
	t.Cleanup(services.UseOIDCClient(oidc.NewClient(provider.Client())))

	response := callEnterpriseAPI(t, CreateEnterprise, http.MethodPost, "/", endUserTestOwner, nil,
		map[string]any{"app_id": "end-user-line", "name": "Office", "member_mode": "per_user"})
	require.Equal(t, http.StatusCreated, response.Code, response.Body.String())
	office := decodeJSONBody(t, response)
	require.Equal(t, models.OrgMemberPerUser, office["member_mode"])
	orgID := office["organization_id"].(string)
	require.Equal(t, http.StatusBadRequest, callEnterpriseAPI(t, CreateEnterprise, http.MethodPost, "/", endUserTestOwner, nil,
		map[string]any{"app_id": "end-user-line", "name": "Other", "member_mode": "everyone"}).Code)

	// Members are accounts or come from the identity source; cards are not for per-user companies.
	require.Equal(t, http.StatusConflict, callEnterpriseAPI(t, CreateEnterpriseCard, http.MethodPost, "/", endUserTestOwner, orgParams(orgID), nil).Code)
	response = callEnterpriseAPI(t, CreateEnterpriseAccount, http.MethodPost, "/", endUserTestOwner, orgParams(orgID), map[string]any{"user_name": "lisi"})
	require.Equal(t, http.StatusCreated, response.Code, response.Body.String())
	member := decodeJSONBody(t, response)["end_user_id"].(string)

	response = callEnterpriseAPI(t, GetEnterpriseMembers, http.MethodGet, "/", endUserTestOwner, orgParams(orgID), nil)
	require.Equal(t, http.StatusOK, response.Code)
	items := decodeJSONBody(t, response)["items"].([]any)
	require.Len(t, items, 1)
	require.Equal(t, "active", items[0].(map[string]any)["status"])
	require.Equal(t, "account", items[0].(map[string]any)["source"])

	memberParams := orgParams(orgID, "end_user_id", member)
	require.Equal(t, http.StatusOK, callEnterpriseAPI(t, StopEnterpriseMember, http.MethodPost, "/", endUserTestOwner, memberParams, nil).Code)
	require.Equal(t, http.StatusOK, callEnterpriseAPI(t, ResumeEnterpriseMember, http.MethodPost, "/", endUserTestOwner, memberParams, nil).Code)
	require.Equal(t, http.StatusNotFound, callEnterpriseAPI(t, StopEnterpriseMember, http.MethodPost, "/", endUserTestOwner, orgParams(orgID, "end_user_id", "nobody"), nil).Code)
	require.Equal(t, http.StatusForbidden, callEnterpriseAPI(t, StopEnterpriseMember, http.MethodPost, "/", "someone-else", memberParams, nil).Code)
	require.Equal(t, http.StatusConflict, callEnterpriseAPI(t, GrantEnterpriseDevice, http.MethodPost, "/", endUserTestOwner, orgParams(orgID, "chain_id", "c-1"), nil).Code,
		"a per-user list holds people, not machines")

	// The identity source: none at first, saved once discovery answers.
	response = callEnterpriseAPI(t, GetEnterpriseProvider, http.MethodGet, "/", endUserTestOwner, orgParams(orgID), nil)
	require.Equal(t, http.StatusOK, response.Code)
	require.Nil(t, decodeJSONBody(t, response)["provider"])
	response = callEnterpriseAPI(t, SaveEnterpriseProvider, http.MethodPut, "/", endUserTestOwner, orgParams(orgID),
		map[string]any{"issuer_url": "https://127.0.0.1:1", "client_id": "hexlm", "client_secret": "s3cret"})
	require.Equal(t, http.StatusBadRequest, response.Code)
	require.Contains(t, response.Body.String(), "读不到这个 Issuer")
	response = callEnterpriseAPI(t, SaveEnterpriseProvider, http.MethodPut, "/", endUserTestOwner, orgParams(orgID),
		map[string]any{"issuer_url": provider.Issuer(), "client_id": "hexlm", "client_secret": "s3cret"})
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	saved := decodeJSONBody(t, response)["provider"].(map[string]any)
	require.Equal(t, provider.Issuer()+"/authorize", saved["authorization_endpoint"])
	require.NotContains(t, response.Body.String(), "s3cret", "the secret never comes back")

	// The enterprise admin sees the members and the source, and may only rotate the secret.
	org, err := services.NewOrganizationService(db).Lookup(orgID)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, callPortalAPI(t, GetPortalEnterpriseMembers, http.MethodGet, "/", "org-admin", org, nil).Code)
	require.Equal(t, http.StatusOK, callPortalAPI(t, StopPortalEnterpriseMember, http.MethodPost, "/", "org-admin", org, gin.Params{{Key: "end_user_id", Value: member}}).Code)
	response = callPortalAPI(t, GetPortalEnterpriseProvider, http.MethodGet, "/", "org-admin", org, nil)
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, saved["provider_id"], decodeJSONBody(t, response)["provider"].(map[string]any)["provider_id"])
	require.Equal(t, http.StatusOK, callPortalAPIWithBody(t, RotatePortalEnterpriseProviderSecret, org, nil, map[string]any{"client_secret": "n3w"}).Code)
	require.Equal(t, http.StatusBadRequest, callPortalAPIWithBody(t, RotatePortalEnterpriseProviderSecret, org, nil, map[string]any{"client_secret": ""}).Code)

	var actions []string
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ? AND target_id = ?", enterpriseAuditModule, orgID).Order("created_at").Pluck("action", &actions).Error)
	require.ElementsMatch(t, []string{"create", "create_account", "member_stop", "member_resume", "provider_save", "member_stop", "provider_rotate"}, actions)

	// A shared organization has neither.
	response = callEnterpriseAPI(t, CreateEnterprise, http.MethodPost, "/", endUserTestOwner, nil, map[string]any{"app_id": "end-user-line", "name": "Lab"})
	labID := decodeJSONBody(t, response)["organization_id"].(string)
	require.Equal(t, http.StatusConflict, callEnterpriseAPI(t, GetEnterpriseMembers, http.MethodGet, "/", endUserTestOwner, orgParams(labID), nil).Code)
}
