package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"
	"hexlm/internal/termsession"
	"hexlm/internal/termtest"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const endUserTestOwner = "end-user-owner"

func setupEndUserAPITest(t *testing.T) *gorm.DB {
	t.Helper()
	gin.SetMode(gin.TestMode)
	oldDB, oldCache, oldConfig := core.DB, core.Cache, config.ConfigData
	cfg := config.DefaultConfig()
	cfg.Password.KdfMemory, cfg.Password.KdfTime = 8, 1
	config.ConfigData, core.Cache = cfg, nil
	require.NoError(t, kit.InitLogger("", "error", false))
	db, err := gorm.Open(sqlite.Open("file:"+strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{}, &models.EndUser{}, &models.Credential{}, &models.OAuthBinding{}, &models.Entitlement{}, &models.EnforcementRecord{}, &models.WebhookConfig{}, &models.WebhookDelivery{}, &models.LevelPolicy{}, &models.LevelCredit{}, &models.LevelTrial{}, &models.LevelLedger{}, &models.ActiveDay{}, &models.InviteReward{}, &models.Appeal{},
		&models.RedeemCode{}, &models.CoinSpend{}, &models.TimeSpend{}, &models.Purchase{}, &models.Session{}, &models.LoginLog{}, &models.OperationLog{},
		&models.Device{}, &models.ReissueCredential{}, &models.EditionBase{}, &models.Edition{}, &models.TierFeatureMap{}, &models.Pricing{}, &models.Coupon{}, &models.PriceSale{},
		&models.PushMessage{}, &models.PushSend{}, &models.RiskSignal{}, &models.ReachSceneText{},
		&models.Organization{}, &models.SeatGrant{}, &models.OrgProvider{}, &models.SeatLog{},
		&models.CloudVarEntry{}, &models.CredHostEntry{}, &models.DataHostObject{}, &models.AppFileCleanupTask{}, &models.TelemetryEvent{},
	))
	core.DB = db
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB, core.Cache, config.ConfigData = oldDB, oldCache, oldConfig
	})
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&[]models.App{
		{AppID: "end-user-line", UserID: endUserTestOwner, Name: "Line"},
		{AppID: "end-user-other-line", UserID: "someone-else", Name: "Other"},
	}).Error)
	return db
}

func callEndUserAPI(t *testing.T, handler gin.HandlerFunc, method, path, id, owner string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return invokeJSONHandler(t, handler, method, path, body, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", owner)
		if id != "" {
			c.Params = gin.Params{{Key: "id", Value: id}}
		}
	})
}

func createEndUserThroughAPI(t *testing.T, body map[string]any) string {
	t.Helper()
	response := callEndUserAPI(t, CreateEndUser, http.MethodPost, "/license/users", "", endUserTestOwner, body)
	require.Equal(t, http.StatusCreated, response.Code, response.Body.String())
	return decodeJSONBody(t, response)["id"].(string)
}

func TestEndUserAPICreatesListsAndShowsAccounts(t *testing.T) {
	db := setupEndUserAPITest(t)
	id := createEndUserThroughAPI(t, map[string]any{"app_id": "end-user-line", "user_name": "alice", "email": "alice@example.com", "password": "Correct-Horse-9"})

	for _, tc := range []struct {
		body map[string]any
		code int
	}{
		{map[string]any{"app_id": "end-user-line", "user_name": "alice", "password": "Correct-Horse-9"}, http.StatusConflict},
		{map[string]any{"app_id": "end-user-line", "email": "ALICE@example.com", "password": "Correct-Horse-9"}, http.StatusConflict},
		{map[string]any{"app_id": "end-user-line", "user_name": "bob", "password": "weak"}, http.StatusBadRequest},
		{map[string]any{"app_id": "end-user-line", "password": "Correct-Horse-9"}, http.StatusBadRequest},
		{map[string]any{"app_id": "end-user-line", "email": "not-an-email", "password": "Correct-Horse-9"}, http.StatusBadRequest},
		{map[string]any{"app_id": "end-user-other-line", "user_name": "carol", "password": "Correct-Horse-9"}, http.StatusForbidden},
	} {
		response := callEndUserAPI(t, CreateEndUser, http.MethodPost, "/license/users", "", endUserTestOwner, tc.body)
		require.Equal(t, tc.code, response.Code, "%v: %s", tc.body, response.Body.String())
	}

	response := callEndUserAPI(t, GetEndUsers, http.MethodGet, "/license/users?app_id=end-user-line&field=email&keyword=ALICE@example.com", "", endUserTestOwner, nil)
	require.Equal(t, http.StatusOK, response.Code)
	list := decodeJSONBody(t, response)
	require.EqualValues(t, 1, list["total"])
	item := list["items"].([]any)[0].(map[string]any)
	require.Equal(t, id, item["id"])
	require.NotContains(t, response.Body.String(), "alice@example.com", "lists only show masked contacts")

	require.Equal(t, http.StatusBadRequest, callEndUserAPI(t, GetEndUsers, http.MethodGet, "/license/users?status=banned", "", endUserTestOwner, nil).Code)
	require.Equal(t, http.StatusForbidden, callEndUserAPI(t, GetEndUsers, http.MethodGet, "/license/users?app_id=end-user-other-line", "", endUserTestOwner, nil).Code)
	all := decodeJSONBody(t, callEndUserAPI(t, GetEndUsers, http.MethodGet, "/license/users", "", endUserTestOwner, nil))
	require.EqualValues(t, 1, all["total"], "without a line, every owned line counts")

	response = callEndUserAPI(t, GetEndUser, http.MethodGet, "/license/users/"+id, id, endUserTestOwner, nil)
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, "alice", decodeJSONBody(t, response)["user_name"])
	require.Equal(t, http.StatusForbidden, callEndUserAPI(t, GetEndUser, http.MethodGet, "/license/users/"+id, id, "someone-else", nil).Code)
	require.Equal(t, http.StatusNotFound, callEndUserAPI(t, GetEndUser, http.MethodGet, "/license/users/missing", "missing", endUserTestOwner, nil).Code)
	for _, handler := range []gin.HandlerFunc{GetEndUserRedemptions, GetEndUserEnforcements, GetEndUserDevices} {
		response := callEndUserAPI(t, handler, http.MethodGet, "/license/users/"+id, id, endUserTestOwner, nil)
		require.Equal(t, http.StatusOK, response.Code)
		require.Empty(t, decodeJSONBody(t, response)["items"])
	}

	var audit models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ? AND target_id = ?", endUserAuditModule, "create", id).First(&audit).Error)
}

func TestEndUserAPIHoldsReleasesAndResetsPasswords(t *testing.T) {
	db := setupEndUserAPITest(t)
	id := createEndUserThroughAPI(t, map[string]any{"app_id": "end-user-line", "user_name": "dave", "password": "Correct-Horse-9"})
	sessionStore := seedTerminalSessions(t, models.Session{SessionID: "dave-session", AppID: "end-user-line", UserID: id, LastHeartbeatAt: time.Now()})

	require.Equal(t, http.StatusOK, callEndUserAPI(t, HoldEndUser, http.MethodPost, "/hold", id, endUserTestOwner, nil).Code)
	requireSessionEnded(t, sessionStore, "dave-session", termsession.EndHeld) // a hold ends the sessions on the spot
	listed := decodeJSONBody(t, callEndUserAPI(t, GetEndUsers, http.MethodGet, "/license/users?app_id=end-user-line&status=held", "", endUserTestOwner, nil))
	require.EqualValues(t, 1, listed["total"])

	require.Equal(t, http.StatusOK, callEndUserAPI(t, ReleaseEndUser, http.MethodPost, "/release", id, endUserTestOwner, nil).Code)
	require.Equal(t, http.StatusConflict, callEndUserAPI(t, ReleaseEndUser, http.MethodPost, "/release", id, endUserTestOwner, nil).Code)

	require.Equal(t, http.StatusOK, callEndUserAPI(t, ResetEndUserPassword, http.MethodPost, "/reset-password", id, endUserTestOwner, map[string]any{"new_password": "Fresh-Horse-7"}).Code)
	require.Equal(t, http.StatusBadRequest, callEndUserAPI(t, ResetEndUserPassword, http.MethodPost, "/reset-password", id, endUserTestOwner, map[string]any{"new_password": "weak"}).Code)
	require.Equal(t, http.StatusForbidden, callEndUserAPI(t, HoldEndUser, http.MethodPost, "/hold", id, "someone-else", nil).Code)

	var actions []string
	require.NoError(t, db.Model(&models.OperationLog{}).Where("target_id = ?", id).Order("created_at").Pluck("action", &actions).Error)
	require.Subset(t, actions, []string{"create", "hold", "release", "reset_password"})
}

func TestEndUserAPIReleasesRiskEnforcementsButNotHolds(t *testing.T) {
	db := setupEndUserAPITest(t)
	id := createEndUserThroughAPI(t, map[string]any{"app_id": "end-user-line", "user_name": "hank", "password": "Correct-Horse-9"})
	restriction, err := services.NewRiskService(db).ApplyFailStreak("end-user-line", id, time.Now())
	require.NoError(t, err)
	held := decodeJSONBody(t, callEndUserAPI(t, HoldEndUser, http.MethodPost, "/hold", id, endUserTestOwner, nil))
	release := func(owner, recordID string) *httptest.ResponseRecorder {
		return invokeJSONHandler(t, ReleaseEndUserEnforcement, http.MethodPost, "/release", nil, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", owner)
			c.Params = gin.Params{{Key: "id", Value: id}, {Key: "record_id", Value: recordID}}
		})
	}

	require.Equal(t, http.StatusForbidden, release("someone-else", restriction.RecordID).Code)
	require.Equal(t, http.StatusNotFound, release(endUserTestOwner, "missing").Code)
	require.Equal(t, http.StatusConflict, release(endUserTestOwner, held["record_id"].(string)).Code, "a hold is thawed, not released here")
	response := release(endUserTestOwner, restriction.RecordID)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Equal(t, models.EnforceStatusReleased, decodeJSONBody(t, response)["status"])
	require.Equal(t, http.StatusConflict, release(endUserTestOwner, restriction.RecordID).Code)

	var audit models.OperationLog
	require.NoError(t, db.Where("action = ? AND target_id = ?", "release_enforcement", id).First(&audit).Error)
	require.Contains(t, audit.Detail, restriction.RecordID)
}

func TestEndUserAPIReportsLostDogsOnlyForHardkeys(t *testing.T) {
	db := setupEndUserAPITest(t)
	now := time.Now()
	dog := "dog-api"
	require.NoError(t, db.Create(&models.EndUser{EndUserID: "hardkey-user", AppID: "end-user-line", Mode: models.EndUserModeHardKey, CreatedAt: now}).Error)
	require.NoError(t, db.Create(&models.Credential{CredentialID: "hardkey-credential", AppID: "end-user-line", EndUserID: "hardkey-user", DogID: &dog, CreatedAt: now, UpdatedAt: now}).Error)
	require.NoError(t, db.Create(&models.Entitlement{EntitlementID: "hardkey-entitlement", AppID: "end-user-line", EndUserID: "hardkey-user", CreatedAt: now, UpdatedAt: now}).Error)
	account := createEndUserThroughAPI(t, map[string]any{"app_id": "end-user-line", "user_name": "erin", "password": "Correct-Horse-9"})

	require.Equal(t, http.StatusOK, callEndUserAPI(t, ReportEndUserLostDog, http.MethodPost, "/report-lost-dog", "hardkey-user", endUserTestOwner, nil).Code)
	require.Equal(t, http.StatusConflict, callEndUserAPI(t, ReportEndUserLostDog, http.MethodPost, "/report-lost-dog", "hardkey-user", endUserTestOwner, nil).Code)
	require.Equal(t, http.StatusConflict, callEndUserAPI(t, ReportEndUserLostDog, http.MethodPost, "/report-lost-dog", account, endUserTestOwner, nil).Code)
	require.Equal(t, http.StatusConflict, callEndUserAPI(t, ResetEndUserPassword, http.MethodPost, "/reset-password", "hardkey-user", endUserTestOwner, map[string]any{"new_password": "Fresh-Horse-7"}).Code)
}

func TestEndUserAPIExportsAndErases(t *testing.T) {
	db := setupEndUserAPITest(t)
	id := createEndUserThroughAPI(t, map[string]any{"app_id": "end-user-line", "email": "frank@example.com", "password": "Correct-Horse-9"})

	response := callEndUserAPI(t, ExportEndUser, http.MethodGet, "/export", id, endUserTestOwner, nil)
	require.Equal(t, http.StatusOK, response.Code)
	require.Contains(t, response.Header().Get("Content-Disposition"), "hexlm-user-"+id+".json")
	require.Equal(t, "no-store", response.Header().Get("Cache-Control"))
	export := decodeJSONBody(t, response)
	require.Equal(t, "frank@example.com", export["credential"].(map[string]any)["email"])
	require.NotContains(t, response.Body.String(), "argon2", "no password hash leaves the server")
	var exportAudit int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("action = ? AND target_id = ?", "data_export", id).Count(&exportAudit).Error)
	require.EqualValues(t, 1, exportAudit)

	require.Equal(t, http.StatusBadRequest, callEndUserAPI(t, EraseEndUser, http.MethodDelete, "/license/users/"+id, id, endUserTestOwner, map[string]any{"confirm": "wrong"}).Code)
	require.Equal(t, http.StatusOK, callEndUserAPI(t, HoldEndUser, http.MethodPost, "/hold", id, endUserTestOwner, nil).Code)
	require.Equal(t, http.StatusConflict, callEndUserAPI(t, EraseEndUser, http.MethodDelete, "/license/users/"+id, id, endUserTestOwner, map[string]any{"confirm": id}).Code)
	require.Equal(t, http.StatusOK, callEndUserAPI(t, ReleaseEndUser, http.MethodPost, "/release", id, endUserTestOwner, nil).Code)
	require.Equal(t, http.StatusForbidden, callEndUserAPI(t, EraseEndUser, http.MethodDelete, "/license/users/"+id, id, "someone-else", map[string]any{"confirm": id}).Code)
	require.Equal(t, http.StatusOK, callEndUserAPI(t, EraseEndUser, http.MethodDelete, "/license/users/"+id, id, endUserTestOwner, map[string]any{"confirm": id}).Code)
	require.Equal(t, http.StatusNotFound, callEndUserAPI(t, GetEndUser, http.MethodGet, "/license/users/"+id, id, endUserTestOwner, nil).Code)
	var eraseAudit int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("action = ? AND target_id = ?", "erase", id).Count(&eraseAudit).Error)
	require.EqualValues(t, 1, eraseAudit)
}

func TestEndUserAPIListsAndUnbindsDevices(t *testing.T) {
	db := setupEndUserAPITest(t)
	id := createEndUserThroughAPI(t, map[string]any{"app_id": "end-user-line", "user_name": "gina", "password": "Correct-Horse-9"})
	var app models.App
	require.NoError(t, db.Take(&app, "app_id = ?", "end-user-line").Error)
	now := time.Now()
	chains := services.NewDeviceChainService(db)
	first, err := chains.OpenChain(services.OpenChainInput{App: &app, EndUserID: id, DeviceID: "pc-1", Now: now.Add(-time.Hour)})
	require.NoError(t, err)
	second, err := chains.OpenChain(services.OpenChainInput{App: &app, EndUserID: id, DeviceID: "pc-2", Now: now})
	require.NoError(t, err)
	store := seedTerminalSessions(t)
	_, err = store.Create(termsession.Session{
		SessionID: "gina-session", AppID: "end-user-line", EndUserID: id, ChainID: second.Chain.ChainID, IP: "203.0.113.7",
		CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(time.Hour), HardExpiresAt: now.Add(24 * time.Hour),
	}, 0, now)
	require.NoError(t, err)

	response := callEndUserAPI(t, GetEndUserDevices, http.MethodGet, "/devices", id, endUserTestOwner, nil)
	require.Equal(t, http.StatusOK, response.Code)
	body := decodeJSONBody(t, response)
	items := body["items"].([]any)
	require.Len(t, items, 2)
	require.Equal(t, first.Chain.ChainID, items[0].(map[string]any)["chain_id"], "earliest bound first")
	require.Equal(t, "offline", items[0].(map[string]any)["status"])
	require.Equal(t, "online", items[1].(map[string]any)["status"])
	require.Equal(t, "203.0.113.7", items[1].(map[string]any)["ip"])
	summary := body["summary"].(map[string]any)
	require.EqualValues(t, 2, summary["bound"])
	require.EqualValues(t, 1, summary["quota"], "the line keeps its default of one device")
	require.EqualValues(t, 0, summary["free_used"])
	require.EqualValues(t, 2, summary["free_quota"])

	unbind := func(owner, chainID string) *httptest.ResponseRecorder {
		return invokeJSONHandler(t, UnbindEndUserDevice, http.MethodPost, "/unbind", nil, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", owner)
			c.Params = gin.Params{{Key: "id", Value: id}, {Key: "chain_id", Value: chainID}}
		})
	}
	require.Equal(t, http.StatusForbidden, unbind("someone-else", second.Chain.ChainID).Code)
	require.Equal(t, http.StatusOK, unbind(endUserTestOwner, second.Chain.ChainID).Code)
	requireSessionEnded(t, store, "gina-session", termsession.EndDisconnected)
	require.Equal(t, http.StatusNotFound, unbind(endUserTestOwner, second.Chain.ChainID).Code, "a device is unbound once")

	body = decodeJSONBody(t, callEndUserAPI(t, GetEndUserDevices, http.MethodGet, "/devices", id, endUserTestOwner, nil))
	require.Len(t, body["items"].([]any), 1)
	require.EqualValues(t, 0, body["summary"].(map[string]any)["free_used"], "an unbind on the owner's side takes no free switch")
	var audits int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("action = ? AND target_id = ?", "unbind_device", id).Count(&audits).Error)
	require.EqualValues(t, 1, audits)
}

func TestEndUserAPIEnrollsDogsOneByOne(t *testing.T) {
	db := setupEndUserAPITest(t)
	first, err := termtest.NewSoftDog(termcrypto.DogKeyEd25519)
	require.NoError(t, err)
	second, err := termtest.NewSoftDog(termcrypto.DogKeySM2)
	require.NoError(t, err)
	enroll := func(owner string, body map[string]any) *httptest.ResponseRecorder {
		return callEndUserAPI(t, EnrollEndUserDogs, http.MethodPost, "/license/users/dogs", "", owner, body)
	}
	body := map[string]any{"app_id": "end-user-line", "dogs": []map[string]any{
		{"serial": "hk-1", "key_ver": "ed25519", "public_key": first.PublicKey},
		{"serial": "HK-1", "key_ver": "sm2", "public_key": second.PublicKey},
		{"serial": "HK-2", "key_ver": "p256", "public_key": first.PublicKey},
		{"serial": "HK-3", "key_ver": "sm2", "public_key": second.PublicKey},
		{"serial": "HK-4", "key_ver": "ed25519", "public_key": first.PublicKey},
		{"serial": "", "key_ver": "ed25519", "public_key": first.PublicKey},
	}}
	require.Equal(t, http.StatusForbidden, enroll("someone-else", body).Code)

	response := enroll(endUserTestOwner, body)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	result := decodeJSONBody(t, response)
	created := result["created"].([]any)
	require.Len(t, created, 2)
	require.Equal(t, "HK-1", created[0].(map[string]any)["serial"])
	require.Equal(t, "HK-3", created[1].(map[string]any)["serial"])
	reasons := map[float64]string{}
	for _, item := range result["failed"].([]any) {
		failed := item.(map[string]any)
		reasons[failed["index"].(float64)] = failed["reason"].(string)
	}
	require.Equal(t, map[float64]string{1: "序列号已登记", 2: "公钥与算法对不上", 4: "这把狗已登记", 5: "序列号、算法、公钥都要填"}, reasons)

	list := decodeJSONBody(t, callEndUserAPI(t, GetEndUsers, http.MethodGet, "/license/users?app_id=end-user-line&field=dog&keyword=hk-3", "", endUserTestOwner, nil))
	require.EqualValues(t, 1, list["total"], "the list finds a dog by its serial")
	require.Equal(t, "HK-3", list["items"].([]any)[0].(map[string]any)["dog_serial"])
	var audits int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("action = ?", "enroll_dog").Count(&audits).Error)
	require.EqualValues(t, 2, audits)

	tooMany := make([]map[string]any, 201)
	require.Equal(t, http.StatusBadRequest, enroll(endUserTestOwner, map[string]any{"app_id": "end-user-line", "dogs": tooMany}).Code)
	require.Equal(t, http.StatusBadRequest, enroll(endUserTestOwner, map[string]any{"app_id": "end-user-line", "dogs": []map[string]any{}}).Code)
}

func TestEndUserAPISwapsTheDogOfAHardwareKey(t *testing.T) {
	db := setupEndUserAPITest(t)
	old, err := termtest.NewSoftDog(termcrypto.DogKeyEd25519)
	require.NoError(t, err)
	replacement, err := termtest.NewSoftDog(termcrypto.DogKeySM2)
	require.NoError(t, err)
	enrolled := decodeJSONBody(t, callEndUserAPI(t, EnrollEndUserDogs, http.MethodPost, "/license/users/dogs", "", endUserTestOwner, map[string]any{
		"app_id": "end-user-line", "dogs": []map[string]any{{"serial": "HK-OLD", "key_ver": "ed25519", "public_key": old.PublicKey}},
	}))
	id := enrolled["created"].([]any)[0].(map[string]any)["id"].(string)
	account := createEndUserThroughAPI(t, map[string]any{"app_id": "end-user-line", "user_name": "ivan", "password": "Correct-Horse-9"})
	swap := func(target string, body map[string]any) *httptest.ResponseRecorder {
		return callEndUserAPI(t, SwapEndUserDog, http.MethodPost, "/swap-dog", target, endUserTestOwner, body)
	}
	valid := map[string]any{"serial": "hk-new", "key_ver": "sm2", "public_key": replacement.PublicKey}

	require.Equal(t, http.StatusForbidden, callEndUserAPI(t, SwapEndUserDog, http.MethodPost, "/swap-dog", id, "someone-else", valid).Code)
	require.Equal(t, http.StatusConflict, swap(account, valid).Code, "an account holds no dog")
	bad := swap(id, map[string]any{"serial": "HK-NEW", "key_ver": "p256", "public_key": old.PublicKey})
	require.Equal(t, http.StatusBadRequest, bad.Code)
	require.Equal(t, "公钥与算法对不上", decodeJSONBody(t, bad)["error"])
	store := seedTerminalSessions(t, models.Session{SessionID: "dog-session", AppID: "end-user-line", UserID: id, LastHeartbeatAt: time.Now()})

	response := swap(id, valid)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Equal(t, "HK-NEW", decodeJSONBody(t, response)["serial"])
	requireSessionEnded(t, store, "dog-session", termsession.EndDisconnected)
	profile := decodeJSONBody(t, callEndUserAPI(t, GetEndUser, http.MethodGet, "/license/users/"+id, id, endUserTestOwner, nil))
	require.Equal(t, "HK-NEW", profile["dog_serial"])
	require.Equal(t, replacement.PublicKey, profile["dog_id"])
	require.Equal(t, "sm2", profile["dog_key_ver"])
	var audits int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("action = ? AND target_id = ?", "swap_dog", id).Count(&audits).Error)
	require.EqualValues(t, 1, audits)
}
