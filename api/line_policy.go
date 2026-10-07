package api

import (
	"errors"
	"net/http"
	"reflect"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const linePolicyBadRequest = "参数错误"

// Per-line policies are saved as whole rows: every field is required and unknown fields are rejected.
type updateLineSignupRequest struct {
	OAuthSignup   *string `json:"oauth_signup"`
	SignupMode    *string `json:"signup_mode"`
	ScanIssuers   *string `json:"scan_issuers"`
	AccountKinds  *string `json:"account_kinds"`
	IdlePurgeDays *int    `json:"idle_purge_days"`
	AgreementURL  *string `json:"agreement_url"`
	GiftEnabled   *bool   `json:"gift_enabled"`
	GiftMinutes   *int    `json:"gift_minutes"`
	GiftCoin      *int64  `json:"gift_coin"`
	GiftStart     *string `json:"gift_start"`
	GiftEnd       *string `json:"gift_end"`
	// Invite reward.
	InviteEnabled    *bool  `json:"invite_enabled"`
	InviteMinutes    *int   `json:"invite_minutes"`
	InviteCoin       *int64 `json:"invite_coin"`
	InviteMonthlyCap *int   `json:"invite_monthly_cap"`
}

type updateLineStoreRequest struct {
	RefundWindowHours *int `json:"refund_window_hours"`
}

type updateLineLevelRequest struct {
	LevelCount         *int    `json:"level_count"`
	Strategy           *string `json:"strategy"`
	TelemetryScoring   *bool   `json:"telemetry_scoring"`
	NormalPoints       *int    `json:"normal_points"`
	NormalMonthlyCap   *int    `json:"normal_monthly_cap"`
	AdvancedPoints     *int    `json:"advanced_points"`
	AdvancedMonthlyCap *int    `json:"advanced_monthly_cap"`
	YuanPerPoint       *int    `json:"yuan_per_point"`
	RenewalPoints      *int    `json:"renewal_points"`
	SeniorityMonths    *int    `json:"seniority_months"`
	SeniorityPoints    *int    `json:"seniority_points"`
	PointsCap          *int    `json:"points_cap"`
	DailyActivePoints  *int    `json:"daily_active_points"`
	WeeklyActivePoints *int    `json:"weekly_active_points"`
	ActiveMonthlyCap   *int    `json:"active_monthly_cap"`
	LapseResetDays     *int    `json:"lapse_reset_days"`
	HoldDays           *int    `json:"hold_days"`
	IdleDecayDays      *int    `json:"idle_decay_days"`
	IdleDecayPercent   *int    `json:"idle_decay_percent"`
	MainDiscountLevel  *int    `json:"main_discount_level"`
	MainDiscountRate   *int    `json:"main_discount_rate"`
}

// GetLineSignupPolicy returns the sign-up switch and settings of one owned line; the policy row
// takes its defaults before the first save.
func GetLineSignupPolicy(c *gin.Context) {
	app, ok := loadOwnedLineApp(c)
	if !ok {
		return
	}
	policy, err := serviceProvider().LinePolicy().GetSignupPolicy(app.AppID)
	if err != nil {
		respondLinePolicyReadError(c, app.AppID, "注册配置", err)
		return
	}
	c.JSON(http.StatusOK, services.LineSignupSettings{SignupPolicy: policy, OAuthSignup: app.OAuthSignup})
}

// UpdateLineSignupPolicy replaces the sign-up settings of one owned line.
func UpdateLineSignupPolicy(c *gin.Context) {
	var req updateLineSignupRequest
	if err := bindStrictJSON(c, &req); err != nil || !allLineFieldsSet(req) {
		c.JSON(http.StatusBadRequest, gin.H{"error": linePolicyBadRequest})
		return
	}
	app, ok := loadOwnedLineApp(c)
	if !ok {
		return
	}
	userID, _ := getUserID(c)
	saved, err := serviceProvider().LinePolicy().SaveSignupSettings(services.LineSignupSettings{
		OAuthSignup: *req.OAuthSignup,
		SignupPolicy: models.SignupPolicy{
			AppID:            app.AppID,
			SignupMode:       *req.SignupMode,
			ScanIssuers:      *req.ScanIssuers,
			AccountKinds:     *req.AccountKinds,
			IdlePurgeDays:    *req.IdlePurgeDays,
			AgreementURL:     *req.AgreementURL,
			GiftEnabled:      *req.GiftEnabled,
			GiftMinutes:      *req.GiftMinutes,
			GiftCoin:         *req.GiftCoin,
			GiftStart:        *req.GiftStart,
			GiftEnd:          *req.GiftEnd,
			InviteEnabled:    *req.InviteEnabled,
			InviteMinutes:    *req.InviteMinutes,
			InviteCoin:       *req.InviteCoin,
			InviteMonthlyCap: *req.InviteMonthlyCap,
			UpdatedBy:        userID,
		},
	})
	if !finishLinePolicySave(c, app, "注册配置", err) {
		return
	}
	invalidateAppListCache(userID)
	c.JSON(http.StatusOK, saved)
}

// GetLineStorePolicy returns the storefront settings of one owned line, or the defaults before the first save.
func GetLineStorePolicy(c *gin.Context) {
	app, ok := loadOwnedLineApp(c)
	if !ok {
		return
	}
	policy, err := serviceProvider().LinePolicy().GetStorePolicy(app.AppID)
	if err != nil {
		respondLinePolicyReadError(c, app.AppID, "商城配置", err)
		return
	}
	c.JSON(http.StatusOK, policy)
}

// UpdateLineStorePolicy replaces the storefront settings of one owned line.
func UpdateLineStorePolicy(c *gin.Context) {
	var req updateLineStoreRequest
	if err := bindStrictJSON(c, &req); err != nil || !allLineFieldsSet(req) {
		c.JSON(http.StatusBadRequest, gin.H{"error": linePolicyBadRequest})
		return
	}
	app, ok := loadOwnedLineApp(c)
	if !ok {
		return
	}
	userID, _ := getUserID(c)
	saved, err := serviceProvider().LinePolicy().SaveStorePolicy(models.StorePolicy{
		AppID:             app.AppID,
		RefundWindowHours: *req.RefundWindowHours,
		UpdatedBy:         userID,
	})
	if !finishLinePolicySave(c, app, "商城配置", err) {
		return
	}
	c.JSON(http.StatusOK, saved)
}

// allLineFieldsSet reports whether every pointer field of a whole-row request was present.
func allLineFieldsSet(req any) bool {
	value := reflect.ValueOf(req)
	for i := 0; i < value.NumField(); i++ {
		if field := value.Field(i); field.Kind() == reflect.Pointer && field.IsNil() {
			return false
		}
	}
	return true
}

func respondLinePolicyReadError(c *gin.Context, appID, label string, err error) {
	kit.Logger.Error("读取"+label+"失败", zap.String("app_id", appID), zap.Error(err))
	c.JSON(http.StatusInternalServerError, gin.H{"error": "读取" + label + "失败，请稍后再试"})
}

// finishLinePolicySave maps a save error to a response, or records the audit entry on success.
func finishLinePolicySave(c *gin.Context, app *models.App, label string, err error) bool {
	var invalid *services.LinePolicyValidationError
	if errors.As(err, &invalid) {
		c.JSON(http.StatusBadRequest, gin.H{"error": invalid.Message})
		return false
	}
	if err != nil {
		kit.Logger.Error("保存"+label+"失败", zap.String("app_id", app.AppID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存" + label + "失败，请稍后再试"})
		return false
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    app.AppID,
		Module:   "app",
		Action:   "update",
		TargetID: app.AppID,
		Detail:   "更新" + label + ": " + app.Name,
	})
	return true
}

// GetLineLevelPolicy returns the user level settings of one owned line, or the defaults before the first save.
func GetLineLevelPolicy(c *gin.Context) {
	app, ok := loadOwnedLineApp(c)
	if !ok {
		return
	}
	policy, err := serviceProvider().LinePolicy().GetLevelPolicy(app.AppID)
	if err != nil {
		respondLinePolicyReadError(c, app.AppID, "用户分级", err)
		return
	}
	c.JSON(http.StatusOK, policy)
}

// UpdateLineLevelPolicy replaces the user level settings of one owned line.
func UpdateLineLevelPolicy(c *gin.Context) {
	var req updateLineLevelRequest
	if err := bindStrictJSON(c, &req); err != nil || !allLineFieldsSet(req) {
		c.JSON(http.StatusBadRequest, gin.H{"error": linePolicyBadRequest})
		return
	}
	app, ok := loadOwnedLineApp(c)
	if !ok {
		return
	}
	userID, _ := getUserID(c)
	saved, err := serviceProvider().LinePolicy().SaveLevelPolicy(models.LevelPolicy{
		AppID:              app.AppID,
		LevelCount:         *req.LevelCount,
		Strategy:           *req.Strategy,
		TelemetryScoring:   *req.TelemetryScoring,
		NormalPoints:       *req.NormalPoints,
		NormalMonthlyCap:   *req.NormalMonthlyCap,
		AdvancedPoints:     *req.AdvancedPoints,
		AdvancedMonthlyCap: *req.AdvancedMonthlyCap,
		YuanPerPoint:       *req.YuanPerPoint,
		RenewalPoints:      *req.RenewalPoints,
		SeniorityMonths:    *req.SeniorityMonths,
		SeniorityPoints:    *req.SeniorityPoints,
		PointsCap:          *req.PointsCap,
		DailyActivePoints:  *req.DailyActivePoints,
		WeeklyActivePoints: *req.WeeklyActivePoints,
		ActiveMonthlyCap:   *req.ActiveMonthlyCap,
		LapseResetDays:     *req.LapseResetDays,
		HoldDays:           *req.HoldDays,
		IdleDecayDays:      *req.IdleDecayDays,
		IdleDecayPercent:   *req.IdleDecayPercent,
		MainDiscountLevel:  *req.MainDiscountLevel,
		MainDiscountRate:   *req.MainDiscountRate,
		UpdatedBy:          userID,
	})
	if !finishLinePolicySave(c, app, "用户分级", err) {
		return
	}
	c.JSON(http.StatusOK, saved)
}

// updateLineEditionsRequest replaces the whole product line list; both lists must be present,
// so a truncated body cannot silently delete every edition.
type updateLineEditionsRequest struct {
	BaseFeatCodes *[]string               `json:"base_feat_codes"`
	Editions      *[]services.EditionView `json:"editions"`
}

// GetLineEditions returns the main line's feature codes and the ranked editions of one owned line.
func GetLineEditions(c *gin.Context) {
	app, ok := loadOwnedLineApp(c)
	if !ok {
		return
	}
	set, err := serviceProvider().LinePolicy().GetEditions(app.AppID)
	if err != nil {
		respondLinePolicyReadError(c, app.AppID, "产品分线", err)
		return
	}
	c.JSON(http.StatusOK, set)
}

// UpdateLineEditions replaces the product line list of one owned line.
func UpdateLineEditions(c *gin.Context) {
	var req updateLineEditionsRequest
	if err := bindStrictJSON(c, &req); err != nil || !allLineFieldsSet(req) {
		c.JSON(http.StatusBadRequest, gin.H{"error": linePolicyBadRequest})
		return
	}
	app, ok := loadOwnedLineApp(c)
	if !ok {
		return
	}
	userID, _ := getUserID(c)
	saved, err := serviceProvider().LinePolicy().SaveEditions(app.AppID, userID, services.EditionSet{
		BaseFeatCodes: *req.BaseFeatCodes,
		Editions:      *req.Editions,
	})
	if !finishLinePolicySave(c, app, "产品分线", err) {
		return
	}
	c.JSON(http.StatusOK, saved)
}
