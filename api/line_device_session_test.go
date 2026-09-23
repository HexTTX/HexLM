package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const (
	lineTestOwnerID = "line-owner"
	lineTestAppID   = "line-app"
)

func setupLineDeviceSessionTest(t *testing.T, loginMode string) *gorm.DB {
	t.Helper()
	db := setupCreateAppSecurityTest(t)
	createLineTestApp(t, db, lineTestAppID, lineTestOwnerID, loginMode, "line-1234")
	return db
}

func createLineTestApp(t *testing.T, db *gorm.DB, appID, ownerID, loginMode, shopCode string) {
	t.Helper()
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: appID, UserID: ownerID, Name: "Line " + appID, LoginMode: loginMode, ShopKey: &shopCode,
	}).Error)
	require.NoError(t, db.Create(&models.ShopLink{
		AppID: appID, OwnerType: models.ShopLinkOwnerAdmin, OwnerID: ownerID, Sequence: 1,
		RawKey: "raw-" + appID, PublicCode: shopCode, Status: models.ShopLinkStatusActive,
	}).Error)
}

func invokeLineHandler(t *testing.T, handler gin.HandlerFunc, method, ownerID, appID, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "/api/v1/lines/"+appID, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = req
	c.Set("user_id", ownerID)
	c.Params = gin.Params{{Key: "sid", Value: appID}}
	handler(c)
	return recorder
}

func patchLine(t *testing.T, body string) *httptest.ResponseRecorder {
	t.Helper()
	return invokeLineHandler(t, UpdateLineDeviceSession, http.MethodPatch, lineTestOwnerID, lineTestAppID, body)
}

func decodeLineResponse(t *testing.T, recorder *httptest.ResponseRecorder) lineDeviceSessionResponse {
	t.Helper()
	var response lineDeviceSessionResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	return response
}

func countLineAuditLogs(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	var count int64
	require.NoError(t, db.Model(&models.OperationLog{}).
		Where("module = ? AND action = ? AND target_id = ?", "app", "update", lineTestAppID).
		Count(&count).Error)
	return count
}

func reloadLineApp(t *testing.T, db *gorm.DB) models.App {
	t.Helper()
	var app models.App
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Where("app_id = ?", lineTestAppID).First(&app).Error)
	return app
}

func TestGetLineDeviceSessionReturnsDefaultsAndLimits(t *testing.T) {
	setupLineDeviceSessionTest(t, "account,card")

	recorder := invokeLineHandler(t, GetLineDeviceSession, http.MethodGet, lineTestOwnerID, lineTestAppID, "")
	require.Equal(t, http.StatusOK, recorder.Code)

	var raw map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &raw))
	require.JSONEq(t, `{
		"software_id": "line-app",
		"name": "Line line-app",
		"login_mode": "account,card",
		"device_quota": 1,
		"session_quota": null,
		"reissue_ttl_seconds": null,
		"rate_limit_rate": null,
		"grace_window_seconds": 0,
		"pin_policy": "strict",
		"free_rebind_quota": 2,
		"rebind_reset_count": 1,
		"rebind_reset_unit": "month",
		"rebind_overflow": "purchase",
		"rebind_cost_points": 0,
		"rebind_cost_seconds": 86400,
		"device_overflow": "reject",
		"device_switch_count": 10,
		"device_switch_unit": "day",
		"rebind_strategy": "mixed"
	}`, string(raw["line"]))
	require.JSONEq(t, `{
		"rate_limit_rate_default": 60,
		"rate_limit_rate_max": 600,
		"grace_window_max_seconds": 2592000,
		"reissue_ttl_min_seconds": 3600,
		"reissue_ttl_max_seconds": 31536000
	}`, string(raw["limits"]))
	require.JSONEq(t, `false`, string(raw["enforced"]))
}

func TestGetLineDeviceSessionRejectsForeignAndMissingUser(t *testing.T) {
	db := setupLineDeviceSessionTest(t, "account")
	createLineTestApp(t, db, "foreign-app", "other-owner", "account", "frgn-5678")

	recorder := invokeLineHandler(t, GetLineDeviceSession, http.MethodGet, lineTestOwnerID, "foreign-app", "")
	require.Equal(t, http.StatusNotFound, recorder.Code)
	require.Equal(t, appNotFoundOrUnauthorized, decodeJSONBody(t, recorder)["error"])

	recorder = invokeLineHandler(t, GetLineDeviceSession, http.MethodGet, "", lineTestAppID, "")
	require.Equal(t, http.StatusUnauthorized, recorder.Code)
}

func TestUpdateLineDeviceSessionAppliesPartialChangesAndAudits(t *testing.T) {
	db := setupLineDeviceSessionTest(t, "account,hardkey")

	recorder := patchLine(t, `{"device_quota": 5, "session_quota": 3, "reissue_ttl_seconds": 86400, "rate_limit_rate": 120, "grace_window_seconds": 3600, "pin_policy": "permit"}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	response := decodeLineResponse(t, recorder)
	require.Equal(t, 5, response.Line.DeviceQuota)
	require.NotNil(t, response.Line.SessionQuota)
	require.Equal(t, 3, *response.Line.SessionQuota)
	require.NotNil(t, response.Line.ReissueTTLSeconds)
	require.Equal(t, 86400, *response.Line.ReissueTTLSeconds)
	require.NotNil(t, response.Line.RateLimitRate)
	require.Equal(t, 120, *response.Line.RateLimitRate)
	require.Equal(t, 3600, response.Line.GraceWindowSeconds)
	require.Equal(t, "permit", response.Line.PinPolicy)
	require.False(t, response.Enforced)

	stored := reloadLineApp(t, db)
	require.Equal(t, 5, stored.DeviceQuota)
	require.Equal(t, "permit", stored.PinPolicy)
	require.Equal(t, int64(1), countLineAuditLogs(t, db))

	var log models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ?", "app", "update").First(&log).Error)
	require.Equal(t, "更新设备会话配置: Line line-app", log.Detail)
	require.Equal(t, lineTestOwnerID, log.UserID)
}

func TestUpdateLineDeviceSessionDistinguishesAbsentFromNull(t *testing.T) {
	db := setupLineDeviceSessionTest(t, "account")

	recorder := patchLine(t, `{"session_quota": 4, "rate_limit_rate": 30, "reissue_ttl_seconds": 7200}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())

	// Absent keys keep their values while explicit null clears only session_quota.
	recorder = patchLine(t, `{"session_quota": null}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	response := decodeLineResponse(t, recorder)
	require.Nil(t, response.Line.SessionQuota)
	require.NotNil(t, response.Line.RateLimitRate)
	require.Equal(t, 30, *response.Line.RateLimitRate)
	require.NotNil(t, response.Line.ReissueTTLSeconds)
	require.Equal(t, 7200, *response.Line.ReissueTTLSeconds)

	stored := reloadLineApp(t, db)
	require.Nil(t, stored.SessionQuota)
	require.NotNil(t, stored.RateLimitRate)
	require.Equal(t, 30, *stored.RateLimitRate)

	recorder = patchLine(t, `{"rate_limit_rate": null, "reissue_ttl_seconds": null}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	stored = reloadLineApp(t, db)
	require.Nil(t, stored.RateLimitRate)
	require.Nil(t, stored.ReissueTTLSeconds)
	require.Equal(t, int64(3), countLineAuditLogs(t, db))
}

func TestUpdateLineDeviceSessionNoOpSkipsAudit(t *testing.T) {
	db := setupLineDeviceSessionTest(t, "account")

	for _, body := range []string{`{}`, `{"device_quota": 1, "session_quota": null, "pin_policy": "strict", "grace_window_seconds": 0}`} {
		recorder := patchLine(t, body)
		require.Equal(t, http.StatusOK, recorder.Code, body)
		require.Equal(t, 1, decodeLineResponse(t, recorder).Line.DeviceQuota)
	}
	require.Zero(t, countLineAuditLogs(t, db))
}

func TestUpdateLineDeviceSessionRejectsMalformedBodies(t *testing.T) {
	db := setupLineDeviceSessionTest(t, "account")

	for name, body := range map[string]string{
		"unknown key":          `{"device_quota": 2, "max_devices": 3}`,
		"not an object":        `[1, 2]`,
		"null body":            `null`,
		"invalid json":         `{"device_quota":`,
		"empty body":           ``,
		"string integer":       `{"device_quota": "2"}`,
		"fractional integer":   `{"device_quota": 2.5}`,
		"boolean integer":      `{"rate_limit_rate": true}`,
		"null required int":    `{"device_quota": null}`,
		"null grace":           `{"grace_window_seconds": null}`,
		"null pin policy":      `{"pin_policy": null}`,
		"invalid pin policy":   `{"pin_policy": "loose"}`,
		"uppercase pin policy": `{"pin_policy": "STRICT"}`,
		"numeric pin policy":   `{"pin_policy": 1}`,
	} {
		t.Run(name, func(t *testing.T) {
			recorder := patchLine(t, body)
			require.Equal(t, http.StatusBadRequest, recorder.Code, recorder.Body.String())
			require.NotEmpty(t, decodeJSONBody(t, recorder)["error"])
		})
	}

	stored := reloadLineApp(t, db)
	require.Equal(t, 1, stored.DeviceQuota)
	require.Equal(t, "strict", stored.PinPolicy)
	require.Zero(t, countLineAuditLogs(t, db))
}

func TestUpdateLineDeviceSessionValidatesBoundaries(t *testing.T) {
	setupLineDeviceSessionTest(t, "account")

	tests := []struct {
		field string
		value string
		want  int
	}{
		{"device_quota", "0", http.StatusBadRequest},
		{"device_quota", "1", http.StatusOK},
		{"device_quota", "1000", http.StatusOK},
		{"device_quota", "1001", http.StatusBadRequest},
		{"rate_limit_rate", "0", http.StatusBadRequest},
		{"rate_limit_rate", "1", http.StatusOK},
		{"rate_limit_rate", "600", http.StatusOK},
		{"rate_limit_rate", "601", http.StatusBadRequest},
		{"session_quota", "0", http.StatusBadRequest},
		{"session_quota", "1", http.StatusOK},
		{"session_quota", "1000", http.StatusOK},
		{"session_quota", "1001", http.StatusBadRequest},
		{"reissue_ttl_seconds", "3599", http.StatusBadRequest},
		{"reissue_ttl_seconds", "3600", http.StatusOK},
		{"reissue_ttl_seconds", "31536000", http.StatusOK},
		{"reissue_ttl_seconds", "31536001", http.StatusBadRequest},
		{"grace_window_seconds", "-1", http.StatusBadRequest},
		{"grace_window_seconds", "0", http.StatusOK},
		{"device_quota", "99999999999999999999", http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.field+"="+tt.value, func(t *testing.T) {
			recorder := patchLine(t, `{"`+tt.field+`": `+tt.value+`}`)
			require.Equal(t, tt.want, recorder.Code, recorder.Body.String())
		})
	}
}

func TestUpdateLineDeviceSessionGraceWindowRequiresHardkey(t *testing.T) {
	setupLineDeviceSessionTest(t, "account,card")

	recorder := patchLine(t, `{"grace_window_seconds": 60}`)
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Contains(t, decodeJSONBody(t, recorder)["error"], "硬件授权")
}

func TestUpdateLineDeviceSessionGraceWindowBoundariesWithHardkey(t *testing.T) {
	setupLineDeviceSessionTest(t, "account, hardkey")

	for value, want := range map[string]int{
		"1":       http.StatusOK,
		"2592000": http.StatusOK,
		"2592001": http.StatusBadRequest,
	} {
		recorder := patchLine(t, `{"grace_window_seconds": `+value+`}`)
		require.Equal(t, want, recorder.Code, "grace_window_seconds=%s: %s", value, recorder.Body.String())
	}
}

func TestUpdateLineDeviceSessionRejectsForeignApp(t *testing.T) {
	db := setupLineDeviceSessionTest(t, "account")
	createLineTestApp(t, db, "foreign-app", "other-owner", "account", "frgn-5678")

	recorder := invokeLineHandler(t, UpdateLineDeviceSession, http.MethodPatch, lineTestOwnerID, "foreign-app", `{"device_quota": 7}`)
	require.Equal(t, http.StatusNotFound, recorder.Code)
	require.Equal(t, appNotFoundOrUnauthorized, decodeJSONBody(t, recorder)["error"])

	var foreign models.App
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Where("app_id = ?", "foreign-app").First(&foreign).Error)
	require.Equal(t, 1, foreign.DeviceQuota)
}
