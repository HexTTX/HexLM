package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const validLineSignupBody = `{"oauth_signup":"full","signup_mode":"mixed","scan_issuers":"douyin,wechat","account_kinds":"phone",` +
	`"idle_purge_days":365,"agreement_url":" https://example.com/terms ","gift_enabled":true,"gift_minutes":60,"gift_coin":5,` +
	`"gift_start":"2026-10-01","gift_end":"2026-10-31","invite_enabled":true,"invite_minutes":1440,"invite_coin":0,"invite_monthly_cap":3}`

// lineSignupBody is a complete, valid sign-up request with some fields replaced.
func lineSignupBody(t *testing.T, overrides map[string]any) string {
	t.Helper()
	body := map[string]any{
		"oauth_signup": "bind_only", "signup_mode": "scan", "scan_issuers": "qq", "account_kinds": "email",
		"idle_purge_days": 0, "agreement_url": "", "gift_enabled": false, "gift_minutes": 0, "gift_coin": 0,
		"gift_start": "", "gift_end": "", "invite_enabled": false, "invite_minutes": 0, "invite_coin": 0, "invite_monthly_cap": 5,
	}
	for key, value := range overrides {
		if value == nil {
			delete(body, key)
			continue
		}
		body[key] = value
	}
	encoded, err := json.Marshal(body)
	require.NoError(t, err)
	return string(encoded)
}

func setupLinePolicyTest(t *testing.T) *gorm.DB {
	t.Helper()
	db := setupLineDeviceSessionTest(t, "account,card")
	require.NoError(t, db.AutoMigrate(&models.SignupPolicy{}, &models.StorePolicy{}, &models.LevelPolicy{},
		&models.EditionBase{}, &models.Edition{}))
	return db
}

func decodeLineSignup(t *testing.T, body []byte) services.LineSignupSettings {
	t.Helper()
	var settings services.LineSignupSettings
	require.NoError(t, json.Unmarshal(body, &settings))
	return settings
}

func TestGetLineSignupPolicyReturnsDefaultsBeforeFirstSave(t *testing.T) {
	setupLinePolicyTest(t)

	recorder := invokeLineHandler(t, GetLineSignupPolicy, http.MethodGet, lineTestOwnerID, lineTestAppID, "")
	require.Equal(t, http.StatusOK, recorder.Code)
	settings := decodeLineSignup(t, recorder.Body.Bytes())
	require.Equal(t, models.OAuthSignupBindOnly, settings.OAuthSignup, "a new line does not open sign-up")
	require.Equal(t, models.SignupModeScan, settings.SignupMode)
	require.Equal(t, "wechat,qq", settings.ScanIssuers)
	require.Equal(t, "email,phone", settings.AccountKinds)
	require.Zero(t, settings.IdlePurgeDays)
	require.Empty(t, settings.AgreementURL)
	require.False(t, settings.GiftEnabled)
	require.Zero(t, settings.GiftMinutes)
	require.Zero(t, settings.GiftCoin)
	require.False(t, settings.InviteEnabled)
	require.Equal(t, models.InviteMonthlyCapDefault, settings.InviteMonthlyCap)
}

func TestUpdateLineSignupPolicySavesNormalizedRowAndAudits(t *testing.T) {
	db := setupLinePolicyTest(t)

	recorder := invokeLineHandler(t, UpdateLineSignupPolicy, http.MethodPut, lineTestOwnerID, lineTestAppID, validLineSignupBody)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	saved := decodeLineSignup(t, recorder.Body.Bytes())
	require.Equal(t, models.OAuthSignupFull, saved.OAuthSignup)
	require.Equal(t, models.SignupModeMixed, saved.SignupMode)
	require.Equal(t, "wechat,douyin", saved.ScanIssuers, "issuers keep the fixed order")
	require.Equal(t, "https://example.com/terms", saved.AgreementURL)
	require.Equal(t, 365, saved.IdlePurgeDays)
	require.True(t, saved.GiftEnabled)
	require.Equal(t, 60, saved.GiftMinutes)
	require.EqualValues(t, 5, saved.GiftCoin)
	require.True(t, saved.InviteEnabled)
	require.Equal(t, 1440, saved.InviteMinutes)
	require.Equal(t, 3, saved.InviteMonthlyCap)

	recorder = invokeLineHandler(t, GetLineSignupPolicy, http.MethodGet, lineTestOwnerID, lineTestAppID, "")
	reread := decodeLineSignup(t, recorder.Body.Bytes())
	require.Equal(t, saved.ScanIssuers, reread.ScanIssuers)
	require.Equal(t, models.OAuthSignupFull, reread.OAuthSignup)

	var row models.SignupPolicy
	require.NoError(t, db.Where("app_id = ?", lineTestAppID).First(&row).Error)
	require.Equal(t, lineTestOwnerID, row.UpdatedBy)
	var app models.App
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Select("oauth_signup").Where("app_id = ?", lineTestAppID).First(&app).Error)
	require.Equal(t, models.OAuthSignupFull, app.OAuthSignup)
	require.Equal(t, int64(1), countLineAuditLogs(t, db))

	// Saving again replaces the same row instead of adding one, and turning the switch off keeps binding open.
	recorder = invokeLineHandler(t, UpdateLineSignupPolicy, http.MethodPut, lineTestOwnerID, lineTestAppID, lineSignupBody(t, nil))
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Equal(t, models.OAuthSignupBindOnly, decodeLineSignup(t, recorder.Body.Bytes()).OAuthSignup)
	var count int64
	require.NoError(t, db.Model(&models.SignupPolicy{}).Count(&count).Error)
	require.Equal(t, int64(1), count)
}

func TestUpdateLineSignupPolicyRejectsInvalidRows(t *testing.T) {
	db := setupLinePolicyTest(t)

	cases := map[string]string{
		"missing field":  `{"signup_mode":"scan"}`,
		"missing switch": lineSignupBody(t, map[string]any{"oauth_signup": nil}),
		"missing gift":   lineSignupBody(t, map[string]any{"gift_coin": nil}),
		"unknown field":  lineSignupBody(t, map[string]any{"extra": 1}),
		"old switch":     lineSignupBody(t, map[string]any{"allow_register": true}),
		"bad switch":     lineSignupBody(t, map[string]any{"oauth_signup": "open"}),
		"bad mode":       lineSignupBody(t, map[string]any{"signup_mode": "open"}),
		"no issuer":      lineSignupBody(t, map[string]any{"scan_issuers": ""}),
		"bad issuer":     lineSignupBody(t, map[string]any{"scan_issuers": "github"}),
		"bad idle days":  lineSignupBody(t, map[string]any{"idle_purge_days": 30}),
		"script link":    lineSignupBody(t, map[string]any{"agreement_url": "javascript:alert(1)"}),
		"negative gift":  lineSignupBody(t, map[string]any{"gift_minutes": -1}),
		"negative coin":  lineSignupBody(t, map[string]any{"gift_coin": -1}),
		"bad date":       lineSignupBody(t, map[string]any{"gift_start": "2026-02-30"}),
		"end before":     lineSignupBody(t, map[string]any{"gift_start": "2026-10-02", "gift_end": "2026-10-01"}),
		"no invite cap":  lineSignupBody(t, map[string]any{"invite_monthly_cap": 0}),
		"invite over":    lineSignupBody(t, map[string]any{"invite_monthly_cap": 101}),
		"invite minus":   lineSignupBody(t, map[string]any{"invite_minutes": -1}),
	}
	for name, body := range cases {
		recorder := invokeLineHandler(t, UpdateLineSignupPolicy, http.MethodPut, lineTestOwnerID, lineTestAppID, body)
		require.Equal(t, http.StatusBadRequest, recorder.Code, name)
	}

	var count int64
	require.NoError(t, db.Model(&models.SignupPolicy{}).Count(&count).Error)
	require.Zero(t, count)
	require.Zero(t, countLineAuditLogs(t, db))
	var app models.App
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Select("oauth_signup").Where("app_id = ?", lineTestAppID).First(&app).Error)
	require.Equal(t, models.OAuthSignupBindOnly, app.OAuthSignup, "a rejected save leaves the switch alone")
}

func TestLineStorePolicyDefaultsSavesAndBoundsRefundWindow(t *testing.T) {
	db := setupLinePolicyTest(t)

	recorder := invokeLineHandler(t, GetLineStorePolicy, http.MethodGet, lineTestOwnerID, lineTestAppID, "")
	require.Equal(t, http.StatusOK, recorder.Code)
	require.JSONEq(t, `24`, string(mustField(t, recorder.Body.Bytes(), "refund_window_hours")))

	for _, body := range []string{`{"refund_window_hours":0}`, `{"refund_window_hours":721}`, `{}`, `{"refund_window_hours":"24"}`} {
		recorder = invokeLineHandler(t, UpdateLineStorePolicy, http.MethodPut, lineTestOwnerID, lineTestAppID, body)
		require.Equal(t, http.StatusBadRequest, recorder.Code, body)
	}

	recorder = invokeLineHandler(t, UpdateLineStorePolicy, http.MethodPut, lineTestOwnerID, lineTestAppID, `{"refund_window_hours":48}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var row models.StorePolicy
	require.NoError(t, db.Where("app_id = ?", lineTestAppID).First(&row).Error)
	require.Equal(t, 48, row.RefundWindowHours)
	require.Equal(t, int64(1), countLineAuditLogs(t, db))
}

func TestLinePolicyEndpointsHideOtherOwnersLines(t *testing.T) {
	setupLinePolicyTest(t)

	for _, handler := range []struct {
		name   string
		method string
		call   func(method, body string) int
	}{
		{"signup get", http.MethodGet, func(method, body string) int {
			return invokeLineHandler(t, GetLineSignupPolicy, method, "someone-else", lineTestAppID, body).Code
		}},
		{"signup put", http.MethodPut, func(method, body string) int {
			return invokeLineHandler(t, UpdateLineSignupPolicy, method, "someone-else", lineTestAppID, validLineSignupBody).Code
		}},
		{"store put", http.MethodPut, func(method, body string) int {
			return invokeLineHandler(t, UpdateLineStorePolicy, method, "someone-else", lineTestAppID, `{"refund_window_hours":48}`).Code
		}},
	} {
		require.Equal(t, http.StatusNotFound, handler.call(handler.method, ""), handler.name)
	}
}

func mustField(t *testing.T, body []byte, key string) json.RawMessage {
	t.Helper()
	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(body, &fields))
	value, ok := fields[key]
	require.True(t, ok, key)
	return value
}

const validLineLevelBody = `{"level_count":5,"strategy":"gentle","telemetry_scoring":false,"normal_points":2,` +
	`"normal_monthly_cap":100,"advanced_points":5,"advanced_monthly_cap":100,"yuan_per_point":0,"renewal_points":80,` +
	`"seniority_months":0,"seniority_points":100,"points_cap":3000,"daily_active_points":2,"weekly_active_points":10,` +
	`"active_monthly_cap":100,"lapse_reset_days":7,"hold_days":30,"idle_decay_days":0,"idle_decay_percent":0,` +
	`"main_discount_level":0,"main_discount_rate":95}`

func TestGetLineLevelPolicyReturnsGentleDefaults(t *testing.T) {
	setupLinePolicyTest(t)

	recorder := invokeLineHandler(t, GetLineLevelPolicy, http.MethodGet, lineTestOwnerID, lineTestAppID, "")
	require.Equal(t, http.StatusOK, recorder.Code)
	var policy models.LevelPolicy
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &policy))
	require.Equal(t, 5, policy.LevelCount)
	require.Equal(t, models.LevelStrategyGentle, policy.Strategy)
	require.True(t, policy.TelemetryScoring)
	require.Equal(t, 3000, policy.PointsCap)
	require.Equal(t, 3, policy.MainDiscountLevel)
}

// False and 0 must be stored as sent, not replaced by the column defaults (true, 1, 3 ...).
func TestUpdateLineLevelPolicyKeepsFalseAndZeroValues(t *testing.T) {
	db := setupLinePolicyTest(t)

	recorder := invokeLineHandler(t, UpdateLineLevelPolicy, http.MethodPut, lineTestOwnerID, lineTestAppID, validLineLevelBody)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())

	var row models.LevelPolicy
	require.NoError(t, db.Where("app_id = ?", lineTestAppID).First(&row).Error)
	require.False(t, row.TelemetryScoring)
	require.Zero(t, row.YuanPerPoint)
	require.Zero(t, row.SeniorityMonths)
	require.Zero(t, row.IdleDecayDays)
	require.Zero(t, row.MainDiscountLevel)
	require.Equal(t, int64(1), countLineAuditLogs(t, db))
}

func TestUpdateLineLevelPolicyRejectsOutOfRangeValues(t *testing.T) {
	db := setupLinePolicyTest(t)

	replace := func(key, value string) string {
		var fields map[string]json.RawMessage
		require.NoError(t, json.Unmarshal([]byte(validLineLevelBody), &fields))
		fields[key] = json.RawMessage(value)
		body, err := json.Marshal(fields)
		require.NoError(t, err)
		return string(body)
	}
	for _, body := range []string{
		replace("level_count", "2"),
		replace("level_count", "11"),
		replace("strategy", `"steep"`),
		replace("points_cap", "0"),
		replace("idle_decay_percent", "101"),
		replace("normal_points", "-1"),
		replace("main_discount_level", "1"),
		replace("main_discount_level", "6"),
		replace("main_discount_rate", "49"),
		replace("telemetry_scoring", "null"),
		`{"level_count":5}`,
	} {
		recorder := invokeLineHandler(t, UpdateLineLevelPolicy, http.MethodPut, lineTestOwnerID, lineTestAppID, body)
		require.Equal(t, http.StatusBadRequest, recorder.Code, body)
	}
	var count int64
	require.NoError(t, db.Model(&models.LevelPolicy{}).Count(&count).Error)
	require.Zero(t, count)
}
func lineEditionJSON(id, code, name, kind string, features ...string) string {
	view := services.EditionView{
		EditionID: id, Code: code, Name: name, Kind: kind, DeviceBonus: 1, FeatCodes: features,
		DiscountRate: 95, UpgradeLevel: 2, UpgradeRate: 90, TrialDays: 3,
	}
	if features == nil {
		view.FeatCodes = []string{}
	}
	body, _ := json.Marshal(view)
	return string(body)
}

func putLineEditions(t *testing.T, base string, editions ...string) *httptest.ResponseRecorder {
	t.Helper()
	body := `{"base_feat_codes":` + base + `,"editions":[` + strings.Join(editions, ",") + `]}`
	return invokeLineHandler(t, UpdateLineEditions, http.MethodPut, lineTestOwnerID, lineTestAppID, body)
}

func decodeLineEditions(t *testing.T, recorder *httptest.ResponseRecorder) services.EditionSet {
	t.Helper()
	var set services.EditionSet
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &set))
	return set
}

func TestGetLineEditionsStartsWithOnlyTheMainLine(t *testing.T) {
	setupLinePolicyTest(t)

	recorder := invokeLineHandler(t, GetLineEditions, http.MethodGet, lineTestOwnerID, lineTestAppID, "")
	require.Equal(t, http.StatusOK, recorder.Code)
	require.JSONEq(t, `{"base_feat_codes":[],"editions":[]}`, recorder.Body.String())
}

func TestUpdateLineEditionsKeepsIdsAcrossReorderAndDropsRemovedOnes(t *testing.T) {
	db := setupLinePolicyTest(t)

	recorder := putLineEditions(t, `["export"]`,
		lineEditionJSON("", "pro", "专业版", "sale", "batch"),
		lineEditionJSON("", "ultra", "旗舰版", "sale"),
		lineEditionJSON("", "insider", "内测版", "beta"))
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	first := decodeLineEditions(t, recorder)
	require.Equal(t, []string{"export"}, first.BaseFeatCodes)
	require.Len(t, first.Editions, 3)
	require.Equal(t, []string{"batch"}, first.Editions[0].FeatCodes)
	for _, edition := range first.Editions {
		require.NotEmpty(t, edition.EditionID)
	}

	// Swap the first two, drop the beta line, and send a foreign id that must not be kept.
	recorder = putLineEditions(t, `[]`,
		lineEditionJSON(first.Editions[1].EditionID, "ultra", "旗舰版", "sale"),
		lineEditionJSON(first.Editions[0].EditionID, "pro", "专业版", "sale", "batch"),
		lineEditionJSON("not-a-known-id", "team", "团队版", "sale"))
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	second := decodeLineEditions(t, recorder)
	require.Empty(t, second.BaseFeatCodes)
	require.Equal(t, []string{"ultra", "pro", "team"}, []string{second.Editions[0].Code, second.Editions[1].Code, second.Editions[2].Code})
	require.Equal(t, first.Editions[1].EditionID, second.Editions[0].EditionID)
	require.Equal(t, first.Editions[0].EditionID, second.Editions[1].EditionID)
	require.NotEqual(t, "not-a-known-id", second.Editions[2].EditionID)

	var rows []models.Edition
	require.NoError(t, db.Order("edition_rank").Find(&rows).Error)
	require.Len(t, rows, 3)
	require.Equal(t, []int{1, 2, 3}, []int{rows[0].Rank, rows[1].Rank, rows[2].Rank})
	require.Zero(t, rows[0].DiscountLevel, "0 means off and must be stored as 0")
	require.Equal(t, int64(2), countLineAuditLogs(t, db))
}

func TestUpdateLineEditionsRejectsInvalidLists(t *testing.T) {
	db := setupLinePolicyTest(t)

	tooMany := make([]string, 8)
	for i := range tooMany {
		tooMany[i] = lineEditionJSON("", "line-"+string(rune('a'+i)), "线路", "sale")
	}
	cases := map[string]*httptest.ResponseRecorder{
		"bad code":        putLineEditions(t, `[]`, lineEditionJSON("", "Pro", "专业版", "sale")),
		"main code":       putLineEditions(t, `[]`, lineEditionJSON("", "main", "主线", "sale")),
		"duplicate code":  putLineEditions(t, `[]`, lineEditionJSON("", "pro", "A", "sale"), lineEditionJSON("", "pro", "B", "sale")),
		"too many":        putLineEditions(t, `[]`, tooMany...),
		"bad kind":        putLineEditions(t, `[]`, lineEditionJSON("", "pro", "专业版", "free")),
		"empty name":      putLineEditions(t, `[]`, lineEditionJSON("", "pro", " ", "sale")),
		"bad feature":     putLineEditions(t, `["Export"]`),
		"dup feature":     putLineEditions(t, `[]`, lineEditionJSON("", "pro", "专业版", "sale", "batch", "batch")),
		"missing list":    invokeLineHandler(t, UpdateLineEditions, http.MethodPut, lineTestOwnerID, lineTestAppID, `{"base_feat_codes":[]}`),
		"null list":       invokeLineHandler(t, UpdateLineEditions, http.MethodPut, lineTestOwnerID, lineTestAppID, `{"base_feat_codes":[],"editions":null}`),
		"unknown nested":  putLineEditions(t, `[]`, `{"code":"pro","name":"专业版","kind":"sale","discount_rate":95,"upgrade_rate":90,"trial_days":3,"price":1}`),
		"level one":       putLineEditions(t, `[]`, strings.Replace(lineEditionJSON("", "pro", "专业版", "sale"), `"upgrade_level":2`, `"upgrade_level":1`, 1)),
		"low rate":        putLineEditions(t, `[]`, strings.Replace(lineEditionJSON("", "pro", "专业版", "sale"), `"discount_rate":95`, `"discount_rate":49`, 1)),
		"zero trial days": putLineEditions(t, `[]`, strings.Replace(lineEditionJSON("", "pro", "专业版", "sale"), `"trial_days":3`, `"trial_days":0`, 1)),
	}
	for name, recorder := range cases {
		require.Equal(t, http.StatusBadRequest, recorder.Code, name)
	}
	var count int64
	require.NoError(t, db.Model(&models.Edition{}).Count(&count).Error)
	require.Zero(t, count)
	require.Zero(t, countLineAuditLogs(t, db))
}
