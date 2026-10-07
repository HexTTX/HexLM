package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/services"
	"hexlm/internal/termsession"
	"hexlm/internal/termtest"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func callEnterpriseAPI(t *testing.T, handler gin.HandlerFunc, method, path, owner string, params gin.Params, body any) *httptest.ResponseRecorder {
	t.Helper()
	return invokeJSONHandler(t, handler, method, path, body, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", owner)
		c.Params = params
	})
}

func orgParams(orgID string, extra ...string) gin.Params {
	params := gin.Params{{Key: "id", Value: orgID}}
	for i := 0; i+1 < len(extra); i += 2 {
		params = append(params, gin.Param{Key: extra[i], Value: extra[i+1]})
	}
	return params
}

func setupEnterpriseAPITest(t *testing.T) *gorm.DB {
	t.Helper()
	db := setupEndUserAPITest(t)
	require.NoError(t, db.AutoMigrate(&models.User{}, &models.Agent{}))
	t.Cleanup(termsession.SetDefault(termsession.NewMemoryStore()))
	day := 24 * 3600
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", "end-user-line").
		Updates(map[string]any{"enterprise_enabled": true, "reissue_ttl_seconds": day, "status": "active"}).Error)
	return db
}

func TestEnterpriseAPIOpensChangesAndListsOrganizations(t *testing.T) {
	db := setupEnterpriseAPITest(t)
	create := func(owner string, body map[string]any) *httptest.ResponseRecorder {
		return callEnterpriseAPI(t, CreateEnterprise, http.MethodPost, "/license/enterprises", owner, nil, body)
	}
	// A new organization has a name only: its first renewal brings the seats and the end date.
	response := create(endUserTestOwner, map[string]any{"app_id": "end-user-line", "name": "Lab"})
	require.Equal(t, http.StatusCreated, response.Code, response.Body.String())
	lab := decodeJSONBody(t, response)
	orgID := lab["organization_id"].(string)
	require.EqualValues(t, 0, lab["seat_cap"])
	require.Nil(t, lab["expires_at"])

	for _, tc := range []struct {
		owner string
		body  map[string]any
		code  int
	}{
		{endUserTestOwner, map[string]any{"app_id": "end-user-line", "name": "Lab"}, http.StatusConflict},
		{endUserTestOwner, map[string]any{"app_id": "end-user-line", "name": "  "}, http.StatusBadRequest},
		{endUserTestOwner, map[string]any{"app_id": "end-user-line", "name": "Office", "seat_cap": 1}, http.StatusBadRequest},
		{endUserTestOwner, map[string]any{"app_id": "end-user-other-line", "name": "Office"}, http.StatusForbidden},
		{"someone-else", map[string]any{"app_id": "end-user-line", "name": "Office"}, http.StatusForbidden},
	} {
		response := create(tc.owner, tc.body)
		require.Equal(t, tc.code, response.Code, "%v: %s", tc.body, response.Body.String())
	}

	// Seats only come down here; an add-on order brings more.
	response = callEnterpriseAPI(t, UpdateEnterprise, http.MethodPut, "/", endUserTestOwner, orgParams(orgID), map[string]any{"name": "Lab One", "seat_cap": 3})
	require.Equal(t, http.StatusBadRequest, response.Code)
	require.Contains(t, response.Body.String(), "加席位请开加购单")
	expires := time.Date(2030, 12, 31, 0, 0, 0, 0, biztime.GetBizLocation())
	require.NoError(t, db.Model(&models.Organization{}).Where("organization_id = ?", orgID).Updates(map[string]any{"seat_cap": 5, "expires_at": expires}).Error)
	require.Equal(t, http.StatusBadRequest, callEnterpriseAPI(t, UpdateEnterprise, http.MethodPut, "/", endUserTestOwner, orgParams(orgID),
		map[string]any{"name": "Lab One", "seat_cap": 3, "expires_on": "2031-01-01"}).Code, "the end date is not edited here")
	response = callEnterpriseAPI(t, UpdateEnterprise, http.MethodPut, "/", endUserTestOwner, orgParams(orgID), map[string]any{"name": "Lab One", "seat_cap": 3})
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	updated := decodeJSONBody(t, response)
	require.EqualValues(t, 3, updated["seat_cap"])
	updatedExpires, err := time.Parse(time.RFC3339, updated["expires_at"].(string))
	require.NoError(t, err)
	require.True(t, updatedExpires.Equal(expires), "lowering seats keeps the end date")
	require.Equal(t, http.StatusForbidden, callEnterpriseAPI(t, UpdateEnterprise, http.MethodPut, "/", "someone-else", orgParams(orgID), map[string]any{"name": "Mine", "seat_cap": 1}).Code)

	response = callEnterpriseAPI(t, GetEnterprises, http.MethodGet, "/license/enterprises?app_id=end-user-line", endUserTestOwner, nil, nil)
	require.Equal(t, http.StatusOK, response.Code)
	list := decodeJSONBody(t, response)
	require.Equal(t, true, list["enterprise_enabled"])
	require.Len(t, list["items"], 1)
	require.Equal(t, http.StatusBadRequest, callEnterpriseAPI(t, GetEnterprises, http.MethodGet, "/license/enterprises", endUserTestOwner, nil, nil).Code)
	require.Equal(t, http.StatusBadRequest, callEnterpriseAPI(t, GetEnterprises, http.MethodGet, "/license/enterprises?app_id=end-user-line&status=gone", endUserTestOwner, nil, nil).Code)
	require.Equal(t, http.StatusForbidden, callEnterpriseAPI(t, GetEnterprises, http.MethodGet, "/license/enterprises?app_id=end-user-other-line", endUserTestOwner, nil, nil).Code)

	require.Equal(t, http.StatusOK, callEnterpriseAPI(t, GetEnterprise, http.MethodGet, "/", endUserTestOwner, orgParams(orgID), nil).Code)
	require.Equal(t, http.StatusForbidden, callEnterpriseAPI(t, GetEnterprise, http.MethodGet, "/", "someone-else", orgParams(orgID), nil).Code)
	require.Equal(t, http.StatusNotFound, callEnterpriseAPI(t, GetEnterprise, http.MethodGet, "/", endUserTestOwner, orgParams("missing"), nil).Code)

	// Deleting needs the organization disabled and its name typed back.
	require.Equal(t, http.StatusConflict, callEnterpriseAPI(t, DeleteEnterprise, http.MethodDelete, "/", endUserTestOwner, orgParams(orgID), map[string]any{"confirm": "Lab One"}).Code)
	response = callEnterpriseAPI(t, DisableEnterprise, http.MethodPost, "/", endUserTestOwner, orgParams(orgID), nil)
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, models.OrgStatusDisabled, decodeJSONBody(t, response)["organization"].(map[string]any)["status"])
	require.Equal(t, http.StatusBadRequest, callEnterpriseAPI(t, DeleteEnterprise, http.MethodDelete, "/", endUserTestOwner, orgParams(orgID), map[string]any{"confirm": "Lab"}).Code)
	require.Equal(t, http.StatusOK, callEnterpriseAPI(t, EnableEnterprise, http.MethodPost, "/", endUserTestOwner, orgParams(orgID), nil).Code)
	require.Equal(t, http.StatusOK, callEnterpriseAPI(t, DisableEnterprise, http.MethodPost, "/", endUserTestOwner, orgParams(orgID), nil).Code)
	require.Equal(t, http.StatusOK, callEnterpriseAPI(t, DeleteEnterprise, http.MethodDelete, "/", endUserTestOwner, orgParams(orgID), map[string]any{"confirm": "Lab One"}).Code)

	var actions []string
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ? AND target_id = ?", enterpriseAuditModule, orgID).Order("created_at").Pluck("action", &actions).Error)
	require.ElementsMatch(t, []string{"create", "update", "disable", "enable", "disable", "delete"}, actions)

	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", "end-user-line").Update("enterprise_enabled", false).Error)
	require.Equal(t, http.StatusConflict, create(endUserTestOwner, map[string]any{"app_id": "end-user-line", "name": "Late"}).Code)
}

func TestEnterpriseAPIMakesSharedCredentialsAndManagesTheList(t *testing.T) {
	db := setupEnterpriseAPITest(t)
	org, err := services.NewOrganizationService(db).Create("end-user-line", services.OrganizationInput{Name: "Lab", SeatCap: 1}, time.Now())
	require.NoError(t, err)
	params := orgParams(org.OrganizationID)

	response := callEnterpriseAPI(t, CreateEnterpriseAccount, http.MethodPost, "/", endUserTestOwner, params, map[string]any{"user_name": "lab_shared"})
	require.Equal(t, http.StatusCreated, response.Code, response.Body.String())
	account := decodeJSONBody(t, response)
	require.Len(t, account["password"], 12, "the generated password comes back this once")
	accountID := account["end_user_id"].(string)
	require.Equal(t, http.StatusConflict, callEnterpriseAPI(t, CreateEnterpriseAccount, http.MethodPost, "/", endUserTestOwner, params, map[string]any{"user_name": "lab_shared"}).Code)

	response = callEnterpriseAPI(t, CreateEnterpriseCard, http.MethodPost, "/", endUserTestOwner, params, nil)
	require.Equal(t, http.StatusCreated, response.Code)
	card := decodeJSONBody(t, response)
	require.NotEmpty(t, card["card_code"])

	dog, err := termtest.NewSoftDog(termcrypto.DogKeyEd25519)
	require.NoError(t, err)
	response = callEnterpriseAPI(t, EnrollEnterpriseDogs, http.MethodPost, "/", endUserTestOwner, params, map[string]any{"dogs": []map[string]any{
		{"serial": "hk-lab", "key_ver": "ed25519", "public_key": dog.PublicKey},
		{"serial": "hk-bad", "key_ver": "ed25519", "public_key": "zz"},
	}})
	require.Equal(t, http.StatusOK, response.Code)
	enrolled := decodeJSONBody(t, response)
	require.Len(t, enrolled["created"], 1)
	require.Len(t, enrolled["failed"], 1)

	response = callEnterpriseAPI(t, GetEnterpriseCredentials, http.MethodGet, "/", endUserTestOwner, params, nil)
	require.Equal(t, http.StatusOK, response.Code)
	require.Len(t, decodeJSONBody(t, response)["items"], 3)

	response = callEnterpriseAPI(t, ResetEnterprisePassword, http.MethodPost, "/", endUserTestOwner, orgParams(org.OrganizationID, "end_user_id", accountID), nil)
	require.Equal(t, http.StatusOK, response.Code)
	require.Len(t, decodeJSONBody(t, response)["password"], 12)
	cardParams := orgParams(org.OrganizationID, "end_user_id", card["end_user_id"].(string))
	require.Equal(t, http.StatusConflict, callEnterpriseAPI(t, ResetEnterprisePassword, http.MethodPost, "/", endUserTestOwner, cardParams, nil).Code)
	require.Equal(t, http.StatusNotFound, callEnterpriseAPI(t, ResetEnterprisePassword, http.MethodPost, "/", endUserTestOwner, orgParams(org.OrganizationID, "end_user_id", "missing"), nil).Code)

	// A machine signs in once, waits on the list, and is let in.
	app, err := services.LoadTerminalApp(db, "end-user-line")
	require.NoError(t, err)
	issued, err := services.NewDeviceChainService(db).OpenChain(services.OpenChainInput{App: app, EndUserID: accountID, DeviceID: "pc-1", Now: time.Now(), Organization: org})
	require.NoError(t, err)
	chainParams := orgParams(org.OrganizationID, "chain_id", issued.Chain.ChainID)
	devices := decodeJSONBody(t, callEnterpriseAPI(t, GetEnterpriseDevices, http.MethodGet, "/", endUserTestOwner, params, nil))
	require.Equal(t, false, devices["items"].([]any)[0].(map[string]any)["listed"])
	require.Equal(t, http.StatusOK, callEnterpriseAPI(t, GrantEnterpriseDevice, http.MethodPost, "/", endUserTestOwner, chainParams, nil).Code)
	devices = decodeJSONBody(t, callEnterpriseAPI(t, GetEnterpriseDevices, http.MethodGet, "/", endUserTestOwner, params, nil))
	require.Equal(t, true, devices["items"].([]any)[0].(map[string]any)["listed"])
	require.EqualValues(t, 1, devices["summary"].(map[string]any)["listed"])
	require.Equal(t, http.StatusOK, callEnterpriseAPI(t, UngrantEnterpriseDevice, http.MethodPost, "/", endUserTestOwner, chainParams, nil).Code)
	require.Equal(t, http.StatusOK, callEnterpriseAPI(t, DropEnterpriseDevice, http.MethodDelete, "/", endUserTestOwner, chainParams, nil).Code)
	require.Equal(t, http.StatusNotFound, callEnterpriseAPI(t, DropEnterpriseDevice, http.MethodDelete, "/", endUserTestOwner, chainParams, nil).Code)
	require.Equal(t, http.StatusNotFound, callEnterpriseAPI(t, GrantEnterpriseDevice, http.MethodPost, "/", endUserTestOwner, chainParams, nil).Code)
	require.Equal(t, http.StatusForbidden, callEnterpriseAPI(t, GrantEnterpriseDevice, http.MethodPost, "/", "someone-else", chainParams, nil).Code)

	require.NoError(t, services.NewOrganizationService(db).RecordGate(org, issued.Chain.ChainID, models.SeatUnassigned, time.Now()))
	response = callEnterpriseAPI(t, GetEnterpriseSeatLogs, http.MethodGet, "/?outcome=unassigned", endUserTestOwner, params, nil)
	require.Equal(t, http.StatusOK, response.Code)
	require.EqualValues(t, 1, decodeJSONBody(t, response)["total"])
	require.Equal(t, http.StatusBadRequest, callEnterpriseAPI(t, GetEnterpriseSeatLogs, http.MethodGet, "/?outcome=maybe", endUserTestOwner, params, nil).Code)

	// One credential goes on its own once its name is typed back.
	accountParams := orgParams(org.OrganizationID, "end_user_id", accountID)
	require.Equal(t, http.StatusBadRequest, callEnterpriseAPI(t, EraseEnterpriseCredential, http.MethodDelete, "/", endUserTestOwner, accountParams, map[string]any{"confirm": "lab"}).Code)
	require.Equal(t, http.StatusOK, callEnterpriseAPI(t, EraseEnterpriseCredential, http.MethodDelete, "/", endUserTestOwner, accountParams, map[string]any{"confirm": "lab_shared"}).Code)
	require.Equal(t, http.StatusOK, callEnterpriseAPI(t, EraseEnterpriseCredential, http.MethodDelete, "/", endUserTestOwner, cardParams, map[string]any{"confirm": card["end_user_id"].(string)[:8]}).Code)
	require.Len(t, decodeJSONBody(t, callEnterpriseAPI(t, GetEnterpriseCredentials, http.MethodGet, "/", endUserTestOwner, params, nil))["items"], 1)

	var actions []string
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ? AND target_id = ?", enterpriseAuditModule, org.OrganizationID).Order("created_at").Pluck("action", &actions).Error)
	require.ElementsMatch(t, []string{"create_account", "create_card", "enroll_dog", "reset_password", "grant", "ungrant", "drop_device", "erase_credential", "erase_credential"}, actions)
}

func TestEnterpriseAPIManagesAdminAccounts(t *testing.T) {
	db := setupEnterpriseAPITest(t)
	org, err := services.NewOrganizationService(db).Create("end-user-line", services.OrganizationInput{Name: "Lab", SeatCap: 1}, time.Now())
	require.NoError(t, err)
	params := orgParams(org.OrganizationID)

	response := callEnterpriseAPI(t, CreateEnterpriseAdmin, http.MethodPost, "/", endUserTestOwner, params, map[string]any{"username": "lab_admin"})
	require.Equal(t, http.StatusCreated, response.Code, response.Body.String())
	created := decodeJSONBody(t, response)
	require.Len(t, created["password"], 12, "the generated password comes back this once")
	adminID := created["admin"].(map[string]any)["id"].(string)
	require.Equal(t, http.StatusConflict, callEnterpriseAPI(t, CreateEnterpriseAdmin, http.MethodPost, "/", endUserTestOwner, params, map[string]any{"username": "lab_admin"}).Code)
	require.Equal(t, http.StatusBadRequest, callEnterpriseAPI(t, CreateEnterpriseAdmin, http.MethodPost, "/", endUserTestOwner, params, map[string]any{"username": "a b"}).Code)
	require.Equal(t, http.StatusForbidden, callEnterpriseAPI(t, CreateEnterpriseAdmin, http.MethodPost, "/", "someone-else", params, map[string]any{"username": "theirs"}).Code)

	list := decodeJSONBody(t, callEnterpriseAPI(t, GetEnterpriseAdmins, http.MethodGet, "/", endUserTestOwner, params, nil))
	require.Len(t, list["items"], 1)

	adminParams := orgParams(org.OrganizationID, "admin_id", adminID)
	response = callEnterpriseAPI(t, ResetEnterpriseAdminPassword, http.MethodPost, "/", endUserTestOwner, adminParams, nil)
	require.Equal(t, http.StatusOK, response.Code)
	require.NotEqual(t, created["password"], decodeJSONBody(t, response)["password"])
	require.Equal(t, http.StatusOK, callEnterpriseAPI(t, DisableEnterpriseAdmin, http.MethodPost, "/", endUserTestOwner, adminParams, nil).Code)
	require.Equal(t, http.StatusOK, callEnterpriseAPI(t, EnableEnterpriseAdmin, http.MethodPost, "/", endUserTestOwner, adminParams, nil).Code)
	require.Equal(t, http.StatusOK, callEnterpriseAPI(t, DeleteEnterpriseAdmin, http.MethodDelete, "/", endUserTestOwner, adminParams, nil).Code)
	require.Equal(t, http.StatusNotFound, callEnterpriseAPI(t, DeleteEnterpriseAdmin, http.MethodDelete, "/", endUserTestOwner, adminParams, nil).Code)

	var actions []string
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ? AND target_id = ?", enterpriseAuditModule, org.OrganizationID).Pluck("action", &actions).Error)
	require.ElementsMatch(t, []string{"create_admin", "reset_admin_password", "disable_admin", "enable_admin", "delete_admin"}, actions)
}
