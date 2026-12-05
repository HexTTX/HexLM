package services

import (
	"errors"
	"slices"
	"strings"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// LinePolicyValidationError carries a message that is safe to show to the administrator.
type LinePolicyValidationError struct {
	Message string
}

func (e *LinePolicyValidationError) Error() string {
	return e.Message
}

func linePolicyInvalid(message string) error {
	return &LinePolicyValidationError{Message: message}
}

// Choices and bounds of the per-line sign-up and storefront settings. The refund window cap is
// provisional until the platform refund guard period is wired in from the parameter registry.
var (
	signupModes         = []string{models.SignupModeScan, models.SignupModeAccount, models.SignupModeMixed}
	signupScanIssuers   = OAuthIssuers
	signupAccountKinds  = []string{"email", "phone"}
	signupIdlePurgeDays = []int{0, 90, 365, 730}
	oauthSignupModes    = []string{models.OAuthSignupOff, models.OAuthSignupBindOnly, models.OAuthSignupFull}
)

const (
	signupAgreementURLMaxLen = 500
	signupGiftDateLayout     = "2006-01-02"
	storeRefundWindowMin     = 1
	storeRefundWindowMax     = 720
)

// LinePolicyService reads and saves the per-line policy rows that sit next to apps.
type LinePolicyService struct {
	db *gorm.DB
}

// LineSignupSettings is what the sign-up card edits: the line's OAuthSignup switch and its
// SignupPolicy row, sent and saved together.
type LineSignupSettings struct {
	models.SignupPolicy
	OAuthSignup string `json:"oauth_signup"`
}

// NewLinePolicyService creates a line policy service. A DB may be injected for tests.
func NewLinePolicyService(db ...*gorm.DB) *LinePolicyService {
	return &LinePolicyService{db: selectServiceDB(db...)}
}

// DefaultSignupPolicy returns the settings a line has before its first save.
func DefaultSignupPolicy(appID string) models.SignupPolicy {
	return models.SignupPolicy{
		AppID:            appID,
		SignupMode:       models.SignupModeScan,
		ScanIssuers:      "wechat,qq",
		AccountKinds:     "email,phone",
		InviteMonthlyCap: models.InviteMonthlyCapDefault,
	}
}

// DefaultStorePolicy returns the settings a line has before its first save.
func DefaultStorePolicy(appID string) models.StorePolicy {
	return models.StorePolicy{AppID: appID, RefundWindowHours: 24}
}

// GetSignupPolicy returns the stored row, or the defaults when the line has none yet.
func (s *LinePolicyService) GetSignupPolicy(appID string) (models.SignupPolicy, error) {
	var policy models.SignupPolicy
	err := s.db.Where("app_id = ?", appID).First(&policy).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return DefaultSignupPolicy(appID), nil
	}
	return policy, err
}

// GetStorePolicy returns the stored row, or the defaults when the line has none yet.
func (s *LinePolicyService) GetStorePolicy(appID string) (models.StorePolicy, error) {
	var policy models.StorePolicy
	err := s.db.Where("app_id = ?", appID).First(&policy).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return DefaultStorePolicy(appID), nil
	}
	return policy, err
}

// SaveSignupSettings validates the switch and the whole policy row, then saves both in one transaction.
func (s *LinePolicyService) SaveSignupSettings(settings LineSignupSettings) (LineSignupSettings, error) {
	if !slices.Contains(oauthSignupModes, settings.OAuthSignup) {
		return LineSignupSettings{}, linePolicyInvalid("注册开关只能是关闭、只许绑定或开放注册")
	}
	normalized, err := normalizeSignupPolicy(settings.SignupPolicy)
	if err != nil {
		return LineSignupSettings{}, err
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		// A map update on the table skips the App hooks, which re-encrypt keys on save.
		if err := tx.Table((models.App{}).TableName()).Where("app_id = ?", normalized.AppID).
			Updates(map[string]any{"oauth_signup": settings.OAuthSignup, "updated_at": time.Now()}).Error; err != nil {
			return err
		}
		return (&LinePolicyService{db: tx}).upsert(&normalized, "signup_mode", "scan_issuers", "account_kinds",
			"idle_purge_days", "agreement_url", "gift_enabled", "gift_minutes", "gift_coin", "gift_start", "gift_end",
			"invite_enabled", "invite_minutes", "invite_coin", "invite_monthly_cap")
	})
	if err != nil {
		return LineSignupSettings{}, err
	}
	stored, err := s.GetSignupPolicy(normalized.AppID)
	if err != nil {
		return LineSignupSettings{}, err
	}
	return LineSignupSettings{SignupPolicy: stored, OAuthSignup: settings.OAuthSignup}, nil
}

// SaveStorePolicy validates the whole row and replaces the stored one.
func (s *LinePolicyService) SaveStorePolicy(policy models.StorePolicy) (models.StorePolicy, error) {
	if policy.RefundWindowHours < storeRefundWindowMin || policy.RefundWindowHours > storeRefundWindowMax {
		return models.StorePolicy{}, linePolicyInvalid("退款时限必须是 1 到 720 小时之间的整数")
	}
	if err := s.upsert(&policy, "refund_window_hours"); err != nil {
		return models.StorePolicy{}, err
	}
	return s.GetStorePolicy(policy.AppID)
}

// Bounds of the user level settings. They are provisional form limits, not tuning parameters.
const (
	levelCountMin       = 3
	levelCountMax       = 10
	levelPointsMax      = 100000
	levelPointsCapMax   = 10000000
	levelSeniorityMax   = 120
	levelDaysMax        = 3650
	levelDiscountMinPct = 50
)

var levelStrategies = []string{models.LevelStrategyStep, models.LevelStrategyGentle, models.LevelStrategyAccelerate}

// DefaultLevelPolicy returns the settings a line has before its first save: the gentle preset.
func DefaultLevelPolicy(appID string) models.LevelPolicy {
	return models.LevelPolicy{
		AppID: appID, LevelCount: 5, Strategy: models.LevelStrategyGentle, TelemetryScoring: true,
		NormalPoints: 2, NormalMonthlyCap: 100, AdvancedPoints: 5, AdvancedMonthlyCap: 100,
		YuanPerPoint: 1, RenewalPoints: 80, SeniorityMonths: 3, SeniorityPoints: 100, PointsCap: 3000,
		DailyActivePoints: 2, WeeklyActivePoints: 10, ActiveMonthlyCap: 100,
		LapseResetDays: 7, HoldDays: 30, IdleDecayDays: 30, IdleDecayPercent: 10,
		MainDiscountLevel: 3, MainDiscountRate: 95,
	}
}

// GetLevelPolicy returns the stored row, or the defaults when the line has none yet.
func (s *LinePolicyService) GetLevelPolicy(appID string) (models.LevelPolicy, error) {
	var policy models.LevelPolicy
	err := s.db.Where("app_id = ?", appID).First(&policy).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return DefaultLevelPolicy(appID), nil
	}
	return policy, err
}

// SaveLevelPolicy validates the whole row and replaces the stored one.
func (s *LinePolicyService) SaveLevelPolicy(policy models.LevelPolicy) (models.LevelPolicy, error) {
	if err := validateLevelPolicy(policy); err != nil {
		return models.LevelPolicy{}, err
	}
	if err := s.upsert(&policy, "level_count", "strategy", "telemetry_scoring",
		"normal_points", "normal_monthly_cap", "advanced_points", "advanced_monthly_cap",
		"yuan_per_point", "renewal_points", "seniority_months", "seniority_points", "points_cap",
		"daily_active_points", "weekly_active_points", "active_monthly_cap",
		"lapse_reset_days", "hold_days", "idle_decay_days", "idle_decay_percent",
		"main_discount_level", "main_discount_rate"); err != nil {
		return models.LevelPolicy{}, err
	}
	InvalidateLineRightsCache(policy.AppID)
	return s.GetLevelPolicy(policy.AppID)
}

func validateLevelPolicy(policy models.LevelPolicy) error {
	if policy.LevelCount < levelCountMin || policy.LevelCount > levelCountMax {
		return linePolicyInvalid("等级数量必须是 3 到 10 之间的整数")
	}
	if !slices.Contains(levelStrategies, policy.Strategy) {
		return linePolicyInvalid("分级策略只能是步进、平缓或加速")
	}
	bounded := []struct {
		value, max int
		message    string
	}{
		{policy.NormalPoints, levelPointsMax, "普通加分超出范围"},
		{policy.NormalMonthlyCap, levelPointsMax, "普通加分月上限超出范围"},
		{policy.AdvancedPoints, levelPointsMax, "高级加分超出范围"},
		{policy.AdvancedMonthlyCap, levelPointsMax, "高级加分月上限超出范围"},
		{policy.YuanPerPoint, levelPointsMax, "金额加分超出范围"},
		{policy.RenewalPoints, levelPointsMax, "续费加分超出范围"},
		{policy.SeniorityMonths, levelSeniorityMax, "资历加分的月数必须是 0 到 120 之间的整数"},
		{policy.SeniorityPoints, levelPointsMax, "资历加分超出范围"},
		{policy.PointsCap, levelPointsCapMax, "总上限超出范围"},
		{policy.DailyActivePoints, levelPointsMax, "活跃加分超出范围"},
		{policy.WeeklyActivePoints, levelPointsMax, "活跃周加分超出范围"},
		{policy.ActiveMonthlyCap, levelPointsMax, "活跃加分月上限超出范围"},
		{policy.LapseResetDays, levelDaysMax, "断档清零天数超出范围"},
		{policy.HoldDays, levelDaysMax, "保级周期天数超出范围"},
		{policy.IdleDecayDays, levelDaysMax, "闲置衰减天数超出范围"},
		{policy.IdleDecayPercent, 100, "闲置衰减比例必须是 0 到 100 之间的整数"},
	}
	for _, field := range bounded {
		if field.value < 0 || field.value > field.max {
			return linePolicyInvalid(field.message)
		}
	}
	if policy.PointsCap < 1 {
		return linePolicyInvalid("总上限至少为 1 分")
	}
	if policy.MainDiscountLevel != 0 && (policy.MainDiscountLevel < 2 || policy.MainDiscountLevel > policy.LevelCount) {
		return linePolicyInvalid("主线等级折扣的起始等级必须在 V2 到最高等级之间")
	}
	if policy.MainDiscountRate < levelDiscountMinPct || policy.MainDiscountRate > 100 {
		return linePolicyInvalid("主线等级折扣必须在 50% 到 100% 之间")
	}
	return nil
}

// upsert writes the whole row keyed by app_id. GORM leaves zero values of columns with a default tag out of the
// INSERT, so policy columns where 0 or false is a real choice must not carry one.
func (s *LinePolicyService) upsert(row any, columns ...string) error {
	updates := append([]string{"updated_at", "updated_by"}, columns...)
	return s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "app_id"}},
		DoUpdates: clause.AssignmentColumns(updates),
	}).Create(row).Error
}

func normalizeSignupPolicy(policy models.SignupPolicy) (models.SignupPolicy, error) {
	if !slices.Contains(signupModes, policy.SignupMode) {
		return policy, linePolicyInvalid("注册方式只能是扫码注册、账号注册或混合注册")
	}
	issuers, ok := normalizeChoiceList(policy.ScanIssuers, signupScanIssuers)
	if !ok {
		return policy, linePolicyInvalid("扫码平台只能从微信、QQ、抖音中选，至少选一个")
	}
	kinds, ok := normalizeChoiceList(policy.AccountKinds, signupAccountKinds)
	if !ok {
		return policy, linePolicyInvalid("账号类型只能从邮箱、手机中选，至少选一个")
	}
	if !slices.Contains(signupIdlePurgeDays, policy.IdlePurgeDays) {
		return policy, linePolicyInvalid("闲号清理只能是关闭、一季、一年或两年")
	}
	policy.ScanIssuers, policy.AccountKinds = issuers, kinds

	if policy.GiftMinutes < 0 || policy.GiftCoin < 0 {
		return policy, linePolicyInvalid("注册福利的时长和点数不能是负数")
	}
	if policy.InviteMinutes < 0 || policy.InviteCoin < 0 {
		return policy, linePolicyInvalid("邀请奖励的时长和点数不能是负数")
	}
	if policy.InviteMonthlyCap < 1 || policy.InviteMonthlyCap > models.InviteMonthlyCapMax {
		return policy, linePolicyInvalid("每人每月的邀请奖励只能是 1 到 100 份")
	}

	policy.AgreementURL = strings.TrimSpace(policy.AgreementURL)
	if len([]rune(policy.AgreementURL)) > signupAgreementURLMaxLen ||
		(policy.AgreementURL != "" && !isHTTPURL(policy.AgreementURL)) {
		return policy, linePolicyInvalid("用户协议必须是 500 字以内的 http 或 https 链接")
	}

	start, startOK := parseGiftDate(policy.GiftStart)
	end, endOK := parseGiftDate(policy.GiftEnd)
	if !startOK || !endOK {
		return policy, linePolicyInvalid("福利日期格式必须是 YYYY-MM-DD")
	}
	if !start.IsZero() && !end.IsZero() && end.Before(start) {
		return policy, linePolicyInvalid("结束时间不能早于起始时间")
	}
	return policy, nil
}

// normalizeChoiceList keeps the allowed order, drops duplicates and requires at least one choice.
func normalizeChoiceList(raw string, allowed []string) (string, bool) {
	picked := make(map[string]bool)
	for item := range strings.SplitSeq(raw, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if !slices.Contains(allowed, item) {
			return "", false
		}
		picked[item] = true
	}
	ordered := make([]string, 0, len(picked))
	for _, item := range allowed {
		if picked[item] {
			ordered = append(ordered, item)
		}
	}
	return strings.Join(ordered, ","), len(ordered) > 0
}

// parseGiftDate accepts an empty string (open side) or a calendar date.
func parseGiftDate(value string) (time.Time, bool) {
	if value == "" {
		return time.Time{}, true
	}
	parsed, err := time.Parse(signupGiftDateLayout, value)
	if err != nil || parsed.Format(signupGiftDateLayout) != value {
		return time.Time{}, false
	}
	return parsed, true
}
