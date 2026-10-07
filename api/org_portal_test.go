package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/middleware"
	"hexlm/internal/services"
	"hexlm/internal/termsession"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func callPortalAPI(t *testing.T, handler gin.HandlerFunc, method, path, adminID string, org *models.Organization, params gin.Params) *httptest.ResponseRecorder {
	t.Helper()
	return invokeJSONHandler(t, handler, method, path, nil, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", adminID)
		if org != nil {
			c.Set(middleware.OrgAdminOrganizationKey, org)
		}
		c.Params = params
	})
}

func TestOrgPortalWorksOnItsOwnOrganizationWithoutAddresses(t *testing.T) {
	db := setupEnterpriseAPITest(t)
	orgs := services.NewOrganizationService(db)
	org, err := orgs.Create("end-user-line", services.OrganizationInput{Name: "Lab", SeatCap: 1}, time.Now())
	require.NoError(t, err)
	account, err := orgs.CreateSharedAccount("end-user-line", org.OrganizationID, "lab_shared", "Correct-Horse-9", "", time.Now())
	require.NoError(t, err)
	shared := account.EndUser.EndUserID
	app, err := services.LoadTerminalApp(db, "end-user-line")
	require.NoError(t, err)
	issued, err := services.NewDeviceChainService(db).OpenChain(services.OpenChainInput{App: app, EndUserID: shared, DeviceID: "pc-1", Now: time.Now(), Organization: org})
	require.NoError(t, err)
	chain := issued.Chain.ChainID
	_, err = orgs.Grant("end-user-line", org.OrganizationID, chain, "owner", time.Now())
	require.NoError(t, err)
	now := time.Now()
	_, err = termsession.Default().CreateSeated(termsession.Session{
		SessionID: "s-1", AppID: "end-user-line", EndUserID: shared, ChainID: chain, OrganizationID: org.OrganizationID, IP: "203.0.113.7",
		CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(time.Hour), HardExpiresAt: now.Add(time.Hour),
	}, org.SeatCap, now)
	require.NoError(t, err)

	require.Equal(t, http.StatusForbidden, callPortalAPI(t, GetPortalEnterprise, http.MethodGet, "/", "org-admin", nil, nil).Code)
	response := callPortalAPI(t, GetPortalEnterprise, http.MethodGet, "/", "org-admin", org, nil)
	require.Equal(t, http.StatusOK, response.Code)
	body := decodeJSONBody(t, response)
	require.Equal(t, "Line", body["line_name"])
	require.EqualValues(t, 1, body["organization"].(map[string]any)["seats_in_use"])

	response = callPortalAPI(t, GetPortalEnterpriseDevices, http.MethodGet, "/", "org-admin", org, nil)
	require.Equal(t, http.StatusOK, response.Code)
	require.NotContains(t, response.Body.String(), "203.0.113.7", "the enterprise admin never sees where machines are")

	require.Len(t, decodeJSONBody(t, callPortalAPI(t, GetPortalEnterpriseCredentials, http.MethodGet, "/", "org-admin", org, nil))["items"], 1)
	response = callPortalAPI(t, ResetPortalEnterprisePassword, http.MethodPost, "/", "org-admin", org, gin.Params{{Key: "end_user_id", Value: shared}})
	require.Equal(t, http.StatusOK, response.Code)
	require.Len(t, decodeJSONBody(t, response)["password"], 12)

	params := gin.Params{{Key: "chain_id", Value: chain}}
	require.Equal(t, http.StatusOK, callPortalAPI(t, UngrantPortalEnterpriseDevice, http.MethodPost, "/", "org-admin", org, params).Code)
	_, err = termsession.Default().Get("s-1", time.Now())
	require.Error(t, err, "taking the machine off the list ends its session")
	require.Equal(t, http.StatusOK, callPortalAPI(t, GrantPortalEnterpriseDevice, http.MethodPost, "/", "org-admin", org, params).Code)
	require.Equal(t, http.StatusOK, callPortalAPI(t, DropPortalEnterpriseDevice, http.MethodDelete, "/", "org-admin", org, params).Code)
	require.Equal(t, http.StatusOK, callPortalAPI(t, GetPortalEnterpriseSeatLogs, http.MethodGet, "/", "org-admin", org, nil).Code)

	// Another organization's machine is out of reach even with its chain in hand.
	other, err := orgs.Create("end-user-line", services.OrganizationInput{Name: "Office", SeatCap: 1}, time.Now())
	require.NoError(t, err)
	require.Equal(t, http.StatusNotFound, callPortalAPI(t, GrantPortalEnterpriseDevice, http.MethodPost, "/", "org-admin", other, params).Code)

	var logs []models.OperationLog
	require.NoError(t, db.Where("module = ? AND target_id = ?", enterpriseAuditModule, org.OrganizationID).Find(&logs).Error)
	require.Len(t, logs, 4)
	for _, log := range logs {
		require.Equal(t, "org-admin", log.UserID, "the log names the enterprise admin")
	}
}
