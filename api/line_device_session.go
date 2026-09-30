package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"

	"hexlm/config"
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
	lineDeviceQuotaMin        = 1
	lineDeviceQuotaMax        = 1000
	lineSessionQuotaMin       = 1
	lineSessionQuotaMax       = 1000
	lineReissueTTLMinSeconds  = 3600
	lineReissueTTLMaxSeconds  = 31536000
	lineRateLimitRateMin      = 1
	lineGraceWindowMaxSeconds = 2592000
	// Offline grace given to a line when hardware-key login is first turned on.
	lineGraceWindowDefaultSeconds = 3 * 24 * 3600
	linePinPolicyStrict           = "strict"
	linePinPolicyPermit           = "permit"
	lineHardkeyLoginMode          = "hardkey"
	lineDeviceSessionBodyLimit    = 16 << 10
	lineDeviceSessionInvalidMsg   = "请求体必须是 JSON 对象"
)

// Rebind (device switch) limits for a software line. The values are stored
// only; client unbind still uses the legacy unbind columns.
const (
	lineFreeRebindQuotaMax     = 1000
	lineRebindResetCountMin    = 1
	lineRebindResetCountMax    = 120
	lineRebindCostPointsMax    = 1000000
	lineRebindCostSecondsMax   = 31536000
	lineRebindResetUnitMonth   = "month"
	lineRebindResetUnitQuarter = "quarter"
	lineRebindResetUnitYear    = "year"
	lineRebindOverflowDeduct   = "deduct"
	lineRebindOverflowPurchase = "purchase"
)

// What a new device login does once a multi-device line is at its cap. The
// value is stored only; the client protocol does not read it yet.
const (
	lineDeviceOverflowReject = "reject"
	lineDeviceOverflowEvict  = "evict"
)

// Minimum gap between device swaps on a full multi-device line; a count of 0
// means no limit. Stored only, like the overflow policy above.
const (
	lineDeviceSwitchCountMax  = 365
	lineDeviceSwitchUnitDay   = "day"
	lineDeviceSwitchUnitWeek  = "week"
	lineDeviceSwitchUnitMonth = "month"
)

// How a full line lets a user bring in a new device: free switches only (then
// reject), paid switches only, or free switches first and paid ones after.
const (
	lineRebindStrategyFree  = "free"
	lineRebindStrategyPaid  = "paid"
	lineRebindStrategyMixed = "mixed"
)

const (
	lineFieldDeviceQuota        = "device_quota"
	lineFieldSessionQuota       = "session_quota"
	lineFieldReissueTTLSeconds  = "reissue_ttl_seconds"
	lineFieldRateLimitRate      = "rate_limit_rate"
	lineFieldGraceWindowSeconds = "grace_window_seconds"
	lineFieldPinPolicy          = "pin_policy"
	lineFieldFreeRebindQuota    = "free_rebind_quota"
	lineFieldRebindResetCount   = "rebind_reset_count"
	lineFieldRebindResetUnit    = "rebind_reset_unit"
	lineFieldRebindOverflow     = "rebind_overflow"
	lineFieldRebindCostPoints   = "rebind_cost_points"
	lineFieldRebindCostSeconds  = "rebind_cost_seconds"
	lineFieldDeviceOverflow     = "device_overflow"
	lineFieldDeviceSwitchCount  = "device_switch_count"
	lineFieldDeviceSwitchUnit   = "device_switch_unit"
	lineFieldRebindStrategy     = "rebind_strategy"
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
	FreeRebindQuota    int    `json:"free_rebind_quota"`
	RebindResetCount   int    `json:"rebind_reset_count"`
	RebindResetUnit    string `json:"rebind_reset_unit"`
	RebindOverflow     string `json:"rebind_overflow"`
	RebindCostPoints   int    `json:"rebind_cost_points"`
	RebindCostSeconds  int    `json:"rebind_cost_seconds"`
	DeviceOverflow     string `json:"device_overflow"`
	DeviceSwitchCount  int    `json:"device_switch_count"`
	DeviceSwitchUnit   string `json:"device_switch_unit"`
	RebindStrategy     string `json:"rebind_strategy"`
}

type lineDeviceSessionLimits struct {
	RateLimitRateDefault  int `json:"rate_limit_rate_default"`
	RateLimitRateMax      int `json:"rate_limit_rate_max"`
	GraceWindowMaxSeconds int `json:"grace_window_max_seconds"`
	ReissueTTLMinSeconds  int `json:"reissue_ttl_min_seconds"`
	ReissueTTLMaxSeconds  int `json:"reissue_ttl_max_seconds"`
}

// lineDeviceSessionResponse reports enforced=true: the terminal protocol reads
// every setting on the card. Sign-in applies the device and session quotas,
// the session rate, the pin policy and the switch settings, and every
// bootstrap hands hardware-key identities the grace window.
type lineDeviceSessionResponse struct {
	Line     lineDeviceSessionSettings `json:"line"`
	Limits   lineDeviceSessionLimits   `json:"limits"`
	Enforced bool                      `json:"enforced"`
}

func newLineDeviceSessionResponse(app *models.App) lineDeviceSessionResponse {
	rateDefault, _ := config.GetTerminalSessionRate()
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
			FreeRebindQuota:    app.FreeRebindQuota,
			RebindResetCount:   app.RebindResetCount,
			RebindResetUnit:    app.RebindResetUnit,
			RebindOverflow:     app.RebindOverflow,
			RebindCostPoints:   app.RebindCostPoints,
			RebindCostSeconds:  app.RebindCostSeconds,
			DeviceOverflow:     app.DeviceOverflow,
			DeviceSwitchCount:  app.DeviceSwitchCount,
			DeviceSwitchUnit:   app.DeviceSwitchUnit,
			RebindStrategy:     app.RebindStrategy,
		},
		Limits: lineDeviceSessionLimits{
			RateLimitRateDefault:  rateDefault,
			RateLimitRateMax:      config.GetTerminalSessionRateMax(),
			GraceWindowMaxSeconds: lineGraceWindowMaxSeconds,
			ReissueTTLMinSeconds:  lineReissueTTLMinSeconds,
			ReissueTTLMaxSeconds:  lineReissueTTLMaxSeconds,
		},
		Enforced: true,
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
		lineFieldRateLimitRate, lineFieldGraceWindowSeconds, lineFieldPinPolicy,
		lineFieldFreeRebindQuota, lineFieldRebindResetCount, lineFieldRebindResetUnit,
		lineFieldRebindOverflow, lineFieldRebindCostPoints, lineFieldRebindCostSeconds,
		lineFieldDeviceOverflow, lineFieldDeviceSwitchCount, lineFieldDeviceSwitchUnit,
		lineFieldRebindStrategy:
		return true
	default:
		return false
	}
}

// buildLineDeviceSessionUpdates validates every provided field and returns only
// the columns whose value differs from the stored app.
func buildLineDeviceSessionUpdates(fields map[string]json.RawMessage, app *models.App) (map[string]interface{}, string) {
	updates := make(map[string]interface{})
	rateMax := config.GetTerminalSessionRateMax()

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
		{lineFieldReissueTTLSeconds, lineReissueTTLMinSeconds, lineReissueTTLMaxSeconds, app.ReissueTTLSeconds, "绝对超时必须留空或在 1 小时到 365 天之间"},
		{lineFieldRateLimitRate, lineRateLimitRateMin, rateMax, app.RateLimitRate, fmt.Sprintf("会话限速必须留空或为 1 到 %d 之间的整数", rateMax)},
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
			return nil, "硬件-离线宽限必须在 0 到 30 天之间"
		}
		if value > 0 && !loginModeIncludes(app.LoginMode, lineHardkeyLoginMode) {
			return nil, "硬件-离线宽限仅适用于开启了硬件授权的软件线"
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

	if message := collectLineRebindUpdates(fields, app, updates); message != "" {
		return nil, message
	}

	return updates, ""
}

// collectLineRebindUpdates validates the rebind and multi-device limit fields
// and adds changed values to updates. None of them accept null.
func collectLineRebindUpdates(fields map[string]json.RawMessage, app *models.App, updates map[string]interface{}) string {
	intFields := []struct {
		key     string
		min     int
		max     int
		current int
		message string
	}{
		{lineFieldFreeRebindQuota, 0, lineFreeRebindQuotaMax, app.FreeRebindQuota, "免费换绑必须是 0 到 1000 之间的整数"},
		{lineFieldRebindResetCount, lineRebindResetCountMin, lineRebindResetCountMax, app.RebindResetCount, "重置周期必须是 1 到 120 之间的整数"},
		{lineFieldRebindCostPoints, 0, lineRebindCostPointsMax, app.RebindCostPoints, "扣除点数必须是 0 到 1000000 之间的整数"},
		{lineFieldRebindCostSeconds, 0, lineRebindCostSecondsMax, app.RebindCostSeconds, "扣除时长必须在 0 到 365 天之间"},
		{lineFieldDeviceSwitchCount, 0, lineDeviceSwitchCountMax, app.DeviceSwitchCount, "换机间隔必须是 0 到 365 之间的整数"},
	}
	for _, field := range intFields {
		raw, ok := fields[field.key]
		if !ok {
			continue
		}
		value, valid := parseLineRequiredInt(raw, field.min, field.max)
		if !valid {
			return field.message
		}
		if value != field.current {
			updates[field.key] = value
		}
	}

	enumFields := []struct {
		key     string
		allowed []string
		current string
		message string
	}{
		{lineFieldRebindResetUnit, []string{lineRebindResetUnitMonth, lineRebindResetUnitQuarter, lineRebindResetUnitYear}, app.RebindResetUnit, "重置周期单位只能是月、季或年"},
		{lineFieldRebindOverflow, []string{lineRebindOverflowDeduct, lineRebindOverflowPurchase}, app.RebindOverflow, "超额转绑只能是扣费转绑或买卡转绑"},
		{lineFieldDeviceOverflow, []string{lineDeviceOverflowReject, lineDeviceOverflowEvict}, app.DeviceOverflow, "超出机制只能是拒绝新机或踢旧迎新"},
		{lineFieldDeviceSwitchUnit, []string{lineDeviceSwitchUnitDay, lineDeviceSwitchUnitWeek, lineDeviceSwitchUnitMonth}, app.DeviceSwitchUnit, "换机间隔单位只能是天、周或月"},
		{lineFieldRebindStrategy, []string{lineRebindStrategyFree, lineRebindStrategyPaid, lineRebindStrategyMixed}, app.RebindStrategy, "换机策略只能是免费、付费或混合"},
	}
	for _, field := range enumFields {
		raw, ok := fields[field.key]
		if !ok {
			continue
		}
		value, valid := parseLineEnum(raw, field.allowed)
		if !valid {
			return field.message
		}
		if value != field.current {
			updates[field.key] = value
		}
	}
	if message := checkLineRebindStrategy(fields, app, updates); message != "" {
		return message
	}
	return checkLineSwitchInterval(fields, app, updates)
}

// touchesLineFields reports whether the patch names any of keys.
func touchesLineFields(fields map[string]json.RawMessage, keys ...string) bool {
	for _, key := range keys {
		if _, ok := fields[key]; ok {
			return true
		}
	}
	return false
}

// checkLineRebindStrategy keeps the strategy consistent with the fields it
// relies on, judged on the values the line would end up with: strategies with
// free switches need at least one, and evicting the oldest device on a
// multi-device line is automatic, so it cannot be charged for.
func checkLineRebindStrategy(fields map[string]json.RawMessage, app *models.App, updates map[string]interface{}) string {
	strategy := mergedLineString(updates, lineFieldRebindStrategy, app.RebindStrategy)
	if touchesLineFields(fields, lineFieldRebindStrategy, lineFieldFreeRebindQuota) &&
		strategy != lineRebindStrategyPaid &&
		mergedLineInt(updates, lineFieldFreeRebindQuota, app.FreeRebindQuota) == 0 {
		return "免费或混合策略的免费次数至少为 1"
	}
	if touchesLineFields(fields, lineFieldRebindStrategy, lineFieldDeviceQuota, lineFieldDeviceOverflow) &&
		strategy != lineRebindStrategyFree &&
		mergedLineInt(updates, lineFieldDeviceQuota, app.DeviceQuota) > 1 &&
		mergedLineString(updates, lineFieldDeviceOverflow, app.DeviceOverflow) == lineDeviceOverflowEvict {
		return "踢旧迎新只能搭配免费换机策略"
	}
	return ""
}

// Approximate day counts used to compare the free-switch period with the
// switch interval. Periods are calendar based, so a month counts as 30 days.
var (
	lineRebindPeriodDays     = map[string]int{lineRebindResetUnitMonth: 30, lineRebindResetUnitQuarter: 90, lineRebindResetUnitYear: 365}
	lineDeviceSwitchUnitDays = map[string]int{lineDeviceSwitchUnitDay: 1, lineDeviceSwitchUnitWeek: 7, lineDeviceSwitchUnitMonth: 30}
)

// checkLineSwitchInterval rejects a switch interval so long that the free
// switches of one period can never all be used. It runs only when the patch
// touches one of the related fields, on the values the line would end up with.
func checkLineSwitchInterval(fields map[string]json.RawMessage, app *models.App, updates map[string]interface{}) string {
	if !touchesLineFields(fields, lineFieldFreeRebindQuota, lineFieldRebindResetCount, lineFieldRebindResetUnit,
		lineFieldDeviceSwitchCount, lineFieldDeviceSwitchUnit, lineFieldRebindStrategy) {
		return ""
	}
	// Paid-only lines have no free switches for the interval to spread out.
	if mergedLineString(updates, lineFieldRebindStrategy, app.RebindStrategy) == lineRebindStrategyPaid {
		return ""
	}

	quota := mergedLineInt(updates, lineFieldFreeRebindQuota, app.FreeRebindQuota)
	switchCount := mergedLineInt(updates, lineFieldDeviceSwitchCount, app.DeviceSwitchCount)
	if quota == 0 || switchCount == 0 {
		return ""
	}
	resetCount := mergedLineInt(updates, lineFieldRebindResetCount, app.RebindResetCount)
	resetUnit := mergedLineString(updates, lineFieldRebindResetUnit, app.RebindResetUnit)
	switchUnit := mergedLineString(updates, lineFieldDeviceSwitchUnit, app.DeviceSwitchUnit)

	maxDays := resetCount * lineRebindPeriodDays[resetUnit] / quota
	if switchCount*lineDeviceSwitchUnitDays[switchUnit] <= maxDays {
		return ""
	}
	if maxDays == 0 {
		return "免费次数多于周期天数时，换机间隔只能填 0"
	}
	return fmt.Sprintf("换机间隔不能超过 %d 天，否则周期内的免费换绑用不完", maxDays)
}

func mergedLineInt(updates map[string]interface{}, key string, current int) int {
	if value, ok := updates[key].(int); ok {
		return value
	}
	return current
}

func mergedLineString(updates map[string]interface{}, key, current string) string {
	if value, ok := updates[key].(string); ok {
		return value
	}
	return current
}

// parseLineEnum accepts only a JSON string that exactly matches one of allowed.
func parseLineEnum(raw json.RawMessage, allowed []string) (string, bool) {
	if isJSONNull(raw) {
		return "", false
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", false
	}
	for _, candidate := range allowed {
		if value == candidate {
			return value, true
		}
	}
	return "", false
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
