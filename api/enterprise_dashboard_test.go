package api

import (
	"net/http"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestEnterpriseDashboardServesOwnerAndPortalAlike(t *testing.T) {
	db := setupEnterpriseAPITest(t)
	orgs := services.NewOrganizationService(db)
	org, err := orgs.Create("end-user-line", services.OrganizationInput{Name: "Lab", SeatCap: 2}, time.Now())
	require.NoError(t, err)
	account, err := orgs.CreateSharedAccount("end-user-line", org.OrganizationID, "lab_shared", "Correct-Horse-9", "", time.Now())
	require.NoError(t, err)
	shared := account.EndUser.EndUserID
	app, err := services.LoadTerminalApp(db, "end-user-line")
	require.NoError(t, err)
	issued, err := services.NewDeviceChainService(db).OpenChain(services.OpenChainInput{App: app, EndUserID: shared, DeviceID: "pc-1", Now: time.Now(), Organization: org})
	require.NoError(t, err)
	chainParams := orgParams(org.OrganizationID, "chain_id", issued.Chain.ChainID)
	require.Equal(t, http.StatusOK, callEnterpriseAPI(t, GrantEnterpriseDevice, http.MethodPost, "/", endUserTestOwner, chainParams, nil).Code)
	require.NoError(t, orgs.RecordGate(org, issued.Chain.ChainID, models.SeatUnassigned, time.Now()))

	params := orgParams(org.OrganizationID)
	usage := decodeJSONBody(t, callEnterpriseAPI(t, GetEnterpriseSeatUsage, http.MethodGet, "/", endUserTestOwner, params, nil))
	require.Len(t, usage["days"], 30)
	require.EqualValues(t, 1, usage["refused_today"])
	require.EqualValues(t, 2, usage["seat_cap"])

	trail := decodeJSONBody(t, callEnterpriseAPI(t, GetEnterpriseSeatTrail, http.MethodGet, "/", endUserTestOwner, params, nil))
	require.EqualValues(t, 1, trail["total"])
	devices := decodeJSONBody(t, callEnterpriseAPI(t, GetEnterpriseDeviceTrail, http.MethodGet, "/", endUserTestOwner, params, nil))
	require.EqualValues(t, 1, devices["total"])
	admin := decodeJSONBody(t, callEnterpriseAPI(t, GetEnterpriseAdminTrail, http.MethodGet, "/?limit=5", endUserTestOwner, params, nil))
	require.Len(t, admin["items"], 1, "the grant above is the one operation on this organization")
	require.NotContains(t, callEnterpriseAPI(t, GetEnterpriseAdminTrail, http.MethodGet, "/", endUserTestOwner, params, nil).Body.String(), `"ip"`)
	require.Equal(t, http.StatusForbidden, callEnterpriseAPI(t, GetEnterpriseSeatUsage, http.MethodGet, "/", "someone-else", params, nil).Code)

	export := callEnterpriseAPI(t, ExportEnterpriseCredential, http.MethodGet, "/", endUserTestOwner, orgParams(org.OrganizationID, "end_user_id", shared), nil)
	require.Equal(t, http.StatusOK, export.Code)
	require.Contains(t, export.Header().Get("Content-Disposition"), "attachment")
	body := decodeJSONBody(t, export)
	require.Equal(t, "lab_shared", body["credential"].(map[string]any)["user_name"])
	require.Len(t, body["seat_logs"], 1)

	// The portal reads the same panels for its own organization.
	portalUsage := callPortalAPI(t, GetPortalSeatUsage, http.MethodGet, "/", "org-admin", org, nil)
	require.Equal(t, http.StatusOK, portalUsage.Code)
	require.Equal(t, http.StatusOK, callPortalAPI(t, GetPortalSeatTrail, http.MethodGet, "/", "org-admin", org, nil).Code)
	require.Equal(t, http.StatusOK, callPortalAPI(t, GetPortalDeviceTrail, http.MethodGet, "/", "org-admin", org, nil).Code)
	require.Equal(t, http.StatusOK, callPortalAPI(t, GetPortalAdminTrail, http.MethodGet, "/", "org-admin", org, nil).Code)
	require.Equal(t, http.StatusOK, callPortalAPI(t, ExportPortalCredential, http.MethodGet, "/", "org-admin", org, gin.Params{{Key: "end_user_id", Value: shared}}).Code)

	// The owner's operation log narrows to one organization only if the owner owns it.
	other, err := services.NewOrganizationService(db).Lookup(org.OrganizationID)
	require.NoError(t, err)
	require.NoError(t, db.Model(&models.Organization{}).Where("organization_id = ?", other.OrganizationID).Update("app_id", "end-user-other-line").Error)
	require.Equal(t, http.StatusForbidden, callEnterpriseAPI(t, GetOperationLogs, http.MethodGet, "/?organization_id="+org.OrganizationID, endUserTestOwner, nil, nil).Code)
	require.NoError(t, db.Model(&models.Organization{}).Where("organization_id = ?", other.OrganizationID).Update("app_id", "end-user-line").Error)
	logs := callEnterpriseAPI(t, GetOperationLogs, http.MethodGet, "/?organization_id="+org.OrganizationID, endUserTestOwner, nil, nil)
	require.Equal(t, http.StatusOK, logs.Code, logs.Body.String())

	portalLogs := callPortalAPI(t, GetPortalEnterpriseLogs, http.MethodGet, "/?keyword=导出", "org-admin", org, nil)
	require.Equal(t, http.StatusOK, portalLogs.Code)
	require.NotContains(t, portalLogs.Body.String(), `"ip"`)
	require.EqualValues(t, 2, decodeJSONBody(t, portalLogs)["total"], "both exports above match")

	var exports int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ? AND action = ? AND target_id = ?", enterpriseAuditModule, "data_export", org.OrganizationID).Count(&exports).Error)
	require.EqualValues(t, 2, exports, "every export is audited")
}
