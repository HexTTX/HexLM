package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sort"
	"strings"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// Device and session limits for a software line. These values are provisional
// until the platform parameter registry is wired; keep them in sync with the
// admin console until then.
const (
	lineDeviceQuotaMin          = 1
	lineDeviceQuotaMax          = 1000
	lineSessionQuotaMin         = 1
	lineSessionQuotaMax         = 1000
	lineReissueTTLMinSeconds    = 3600
	lineReissueTTLMaxSeconds    = 31536000
	lineRateLimitRateMin        = 1
	lineRateLimitRateDefault    = 60
	lineRateLimitRateMax        = 600
	lineGraceWindowMaxSeconds   = 2592000
	linePinPolicyStrict         = "strict"
	linePinPolicyPermit         = "permit"
	lineHardkeyLoginMode        = "hardkey"
	lineDeviceSessionBodyLimit  = 16 << 10
	lineDeviceSessionInvalidMsg = "请求体必须是 JSON 对象"
)

const (
	lineFieldDeviceQuota        = "device_quota"
	lineFieldSessionQuota       = "session_quota"
	lineFieldReissueTTLSeconds  = "reissue_ttl_seconds"
	lineFieldRateLimitRate      = "rate_limit_rate"
	lineFieldGraceWindowSeconds = "grace_window_seconds"
	lineFieldPinPolicy          = "pin_policy"
)

type lineDeviceSessionSettings struct {
	SoftwareID         string `json:"software_id"`
	Name               string `json:"name"`
	LoginMode          string `json:"login_mode"`
	DeviceQuota        int    `json:"device_quota"`
	SessionQuota       *int   `json:"session_quota"`
	ReissueTTLSeconds  *int   `json:"reissue_ttl_seconds"`
	RateLimitRate      *int   `json:"rate_limit_rate"`
	GraceWindowSeconds int    `json:"grace_window_seconds"`
	PinPolicy          string `json:"pin_policy"`
}

type lineDeviceSessionLimits struct {
	RateLimitRateDefault  int `json:"rate_limit_rate_default"`
	RateLimitRateMax      int `json:"rate_limit_rate_max"`
	GraceWindowMaxSeconds int `json:"grace_window_max_seconds"`
	ReissueTTLMinSeconds  int `json:"reissue_ttl_min_seconds"`
	ReissueTTLMaxSeconds  int `json:"reissue_ttl_max_seconds"`
}

// lineDeviceSessionResponse always reports enforced=false because the client
// protocol does not read these settings yet.
type lineDeviceSessionResponse struct {
	Line     lineDeviceSessionSettings `json:"line"`
	Limits   lineDeviceSessionLimits   `json:"limits"`
	Enforced bool                      `json:"enforced"`
}

func newLineDeviceSessionResponse(app *models.App) lineDeviceSessionResponse {
	return lineDeviceSessionResponse{
		Line: lineDeviceSessionSettings{
			SoftwareID:         app.AppID,
			Name:               app.Name,
			LoginMode:          app.LoginMode,
			DeviceQuota:        app.DeviceQuota,
			SessionQuota:       app.SessionQuota,
			ReissueTTLSeconds:  app.ReissueTTLSeconds,
			RateLimitRate:      app.RateLimitRate,
			GraceWindowSeconds: app.GraceWindowSeconds,
			PinPolicy:          app.PinPolicy,
		},
		Limits: lineDeviceSessionLimits{
			RateLimitRateDefault:  lineRateLimitRateDefault,
			RateLimitRateMax:      lineRateLimitRateMax,
			GraceWindowMaxSeconds: lineGraceWindowMaxSeconds,
			ReissueTTLMinSeconds:  lineReissueTTLMinSeconds,
			ReissueTTLMaxSeconds:  lineReissueTTLMaxSeconds,
		},
		Enforced: false,
	}
}

// GetLineDeviceSession returns the stored device and session settings of one
// software line owned by the current administrator.
func GetLineDeviceSession(c *gin.Context) {
	app, ok := loadOwnedLineApp(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, newLineDeviceSessionResponse(app))
}

// UpdateLineDeviceSession applies a partial update to the device and session
// settings of one software line.
//
// Absent keys stay unchanged and explicit null clears a nullable field. Any
// validation failure returns 400 before the database is touched.
func UpdateLineDeviceSession(c *gin.Context) {
	fields, ok := decodeLineDeviceSessionPatch(c)
	if !ok {
		return
	}
	app, ok := loadOwnedLineApp(c)
	if !ok {
		return
	}

	updates, validationMessage := buildLineDeviceSessionUpdates(fields, app)
	if validationMessage != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": validationMessage})
		return
	}
	if len(updates) == 0 {
		c.JSON(http.StatusOK, newLineDeviceSessionResponse(app))
		return
	}

	userID, _ := getUserID(c)
	appService := serviceProvider().AdminApp()
	if err := appService.UpdateApp(app, updates); err != nil {
		kit.Logger.Error("更新设备会话配置失败",
			zap.String("user_id", userID),
			zap.String("app_id", app.AppID),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新设备会话配置失败，请稍后再试"})
		return
	}

	reloadedApp, err := appService.GetAppForUser(app.AppID, userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询更新后的应用失败，请稍后再试"})
		return
	}

	kit.Logger.Info("更新设备会话配置成功",
		zap.String("user_id", userID),
		zap.String("app_id", reloadedApp.AppID),
		zap.Strings("fields", sortedUpdateKeys(updates)))
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    reloadedApp.AppID,
		Module:   "app",
		Action:   "update",
		TargetID: reloadedApp.AppID,
		Detail:   "更新设备会话配置: " + reloadedApp.Name,
	})

	invalidateAppListCache(userID)
	core.InvalidateAppConfig(reloadedApp.AppID)
	core.InvalidateClientConfig(reloadedApp.AppID)

	c.JSON(http.StatusOK, newLineDeviceSessionResponse(reloadedApp))
}

func loadOwnedLineApp(c *gin.Context) (*models.App, bool) {
	userID, err := getUserID(c)
	if err != nil || userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "未登录，请先登录"})
		return nil, false
	}
	appID := c.Param("sid")
	app, err := serviceProvider().AdminApp().GetAppForUser(appID, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": appNotFoundOrUnauthorized})
			return nil, false
		}
		kit.Logger.Error("查询软件线失败",
			zap.String("user_id", userID),
			zap.String("app_id", appID),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询应用失败，请稍后再试"})
		return nil, false
	}
	return app, true
}

func decodeLineDeviceSessionPatch(c *gin.Context) (map[string]json.RawMessage, bool) {
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, lineDeviceSessionBodyLimit+1))
	if err != nil || len(body) > lineDeviceSessionBodyLimit {
		c.JSON(http.StatusBadRequest, gin.H{"error": lineDeviceSessionInvalidMsg})
		return nil, false
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil || fields == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": lineDeviceSessionInvalidMsg})
		return nil, false
	}
	for _, key := range sortedRawKeys(fields) {
		if !isLineDeviceSessionField(key) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "不支持的字段: " + key})
			return nil, false
		}
	}
	return fields, true
}

func isLineDeviceSessionField(key string) bool {
	switch key {
	case lineFieldDeviceQuota, lineFieldSessionQuota, lineFieldReissueTTLSeconds,
		lineFieldRateLimitRate, lineFieldGraceWindowSeconds, lineFieldPinPolicy:
		return true
	default:
		return false
	}
}

// buildLineDeviceSessionUpdates validates every provided field and returns only
// the columns whose value differs from the stored app.
func buildLineDeviceSessionUpdates(fields map[string]json.RawMessage, app *models.App) (map[string]interface{}, string) {
	updates := make(map[string]interface{})

	if raw, ok := fields[lineFieldDeviceQuota]; ok {
		value, valid := parseLineRequiredInt(raw, lineDeviceQuotaMin, lineDeviceQuotaMax)
		if !valid {
			return nil, "可绑设备数必须是 1 到 1000 之间的整数"
		}
		if value != app.DeviceQuota {
			updates[lineFieldDeviceQuota] = value
		}
	}

	nullableFields := []struct {
		key     string
		min     int
		max     int
		current *int
		message string
	}{
		{lineFieldSessionQuota, lineSessionQuotaMin, lineSessionQuotaMax, app.SessionQuota, "同时在线数必须留空或为 1 到 1000 之间的整数"},
		{lineFieldReissueTTLSeconds, lineReissueTTLMinSeconds, lineReissueTTLMaxSeconds, app.ReissueTTLSeconds, "重输口令间隔必须留空或在 1 小时到 365 天之间"},
		{lineFieldRateLimitRate, lineRateLimitRateMin, lineRateLimitRateMax, app.RateLimitRate, "会话限速必须留空或为 1 到 600 之间的整数"},
	}
	for _, field := range nullableFields {
		raw, ok := fields[field.key]
		if !ok {
			continue
		}
		value, valid := parseLineNullableInt(raw, field.min, field.max)
		if !valid {
			return nil, field.message
		}
		if !equalOptionalInt(value, field.current) {
			if value == nil {
				updates[field.key] = nil
			} else {
				updates[field.key] = *value
			}
		}
	}

	if raw, ok := fields[lineFieldGraceWindowSeconds]; ok {
		value, valid := parseLineRequiredInt(raw, 0, lineGraceWindowMaxSeconds)
		if !valid {
			return nil, "离线宽限必须在 0 到 30 天之间"
		}
		if value > 0 && !loginModeIncludes(app.LoginMode, lineHardkeyLoginMode) {
			return nil, "离线宽限仅适用于开启了硬件狗登录的软件线"
		}
		if value != app.GraceWindowSeconds {
			updates[lineFieldGraceWindowSeconds] = value
		}
	}

	if raw, ok := fields[lineFieldPinPolicy]; ok {
		var policy string
		if err := json.Unmarshal(raw, &policy); err != nil || isJSONNull(raw) ||
			(policy != linePinPolicyStrict && policy != linePinPolicyPermit) {
			return nil, "证书锁定只能是严格（strict）或宽松（permit）"
		}
		if policy != app.PinPolicy {
			updates[lineFieldPinPolicy] = policy
		}
	}

	return updates, ""
}

// parseLineRequiredInt accepts only a JSON integer inside [minValue, maxValue].
// Null, strings, booleans and fractional numbers are rejected.
func parseLineRequiredInt(raw json.RawMessage, minValue, maxValue int) (int, bool) {
	if isJSONNull(raw) {
		return 0, false
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var decoded interface{}
	if err := decoder.Decode(&decoded); err != nil {
		return 0, false
	}
	number, ok := decoded.(json.Number)
	if !ok {
		return 0, false
	}
	value, err := number.Int64()
	if err != nil || value < int64(minValue) || value > int64(maxValue) {
		return 0, false
	}
	return int(value), true
}

func parseLineNullableInt(raw json.RawMessage, minValue, maxValue int) (*int, bool) {
	if isJSONNull(raw) {
		return nil, true
	}
	value, ok := parseLineRequiredInt(raw, minValue, maxValue)
	if !ok {
		return nil, false
	}
	return &value, true
}

func isJSONNull(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

func equalOptionalInt(left, right *int) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

func loginModeIncludes(loginMode, mode string) bool {
	for _, item := range strings.Split(loginMode, ",") {
		if strings.EqualFold(strings.TrimSpace(item), mode) {
			return true
		}
	}
	return false
}

func sortedRawKeys(fields map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func sortedUpdateKeys(updates map[string]interface{}) []string {
	keys := make([]string, 0, len(updates))
	for key := range updates {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
