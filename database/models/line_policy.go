package models

import "time"

// Sign-up modes of a software line. Mixed offers both and the client shows scan sign-up first.
const (
	SignupModeScan    = "scan"
	SignupModeAccount = "account"
	SignupModeMixed   = "mixed"
)

// SignupPolicy holds the sign-up settings of one software line (at most one row per app).
//
// The sign-up switch is the line's OAuthSignup (apps.oauth_signup); this row carries the rest.
// Idle purging is stored only; nothing reads IdlePurgeDays yet.
type SignupPolicy struct {
	AppID     string    `gorm:"primaryKey;size:36;column:app_id" json:"-"`
	CreatedAt time.Time `gorm:"column:created_at" json:"-"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`

	SignupMode string `gorm:"size:16;not null;default:'scan';column:signup_mode" json:"signup_mode"`
	// Comma-separated issuers the line offers for scanning, e.g. "wechat,qq": third-party sign-in,
	// binding inside a session and scan sign-up all take only these.
	ScanIssuers string `gorm:"size:64;not null;default:'wechat,qq';column:scan_issuers" json:"scan_issuers"`
	// Comma-separated account kinds offered for account sign-up, e.g. "email,phone".
	AccountKinds string `gorm:"size:32;not null;default:'email,phone';column:account_kinds" json:"account_kinds"`
	// Never-paid identities idle this many days are purged; 0 turns the purge off.
	IdlePurgeDays int    `gorm:"not null;default:0;column:idle_purge_days" json:"idle_purge_days"`
	AgreementURL  string `gorm:"size:500;not null;default:'';column:agreement_url" json:"agreement_url"`
	// Sign-up gift, granted once when someone signs up by scan or by account: minutes on
	// time-billed lines, coins on coin-billed lines. The other amount is kept but not granted.
	GiftEnabled bool  `gorm:"not null;default:false;column:gift_enabled" json:"gift_enabled"`
	GiftMinutes int   `gorm:"not null;default:0;column:gift_minutes" json:"gift_minutes"`
	GiftCoin    int64 `gorm:"not null;default:0;column:gift_coin" json:"gift_coin"`
	// Sign-up gift window as business dates (YYYY-MM-DD); empty leaves that side open.
	GiftStart string `gorm:"size:10;not null;default:'';column:gift_start" json:"gift_start"`
	GiftEnd   string `gorm:"size:10;not null;default:'';column:gift_end" json:"gift_end"`
	// Invite reward: once an invited identity first pays, its inviter gets one trial card of
	// InviteMinutes on a time line or InviteCoin on a coin line, at most InviteMonthlyCap a month.
	InviteEnabled    bool  `gorm:"not null;default:false;column:invite_enabled" json:"invite_enabled"`
	InviteMinutes    int   `gorm:"not null;default:0;column:invite_minutes" json:"invite_minutes"`
	InviteCoin       int64 `gorm:"not null;default:0;column:invite_coin" json:"invite_coin"`
	InviteMonthlyCap int   `gorm:"not null;default:5;column:invite_monthly_cap" json:"invite_monthly_cap"`

	UpdatedBy string `gorm:"size:36;not null;default:'';column:updated_by" json:"-"`
}

// TableName returns the table of per-line sign-up settings.
func (SignupPolicy) TableName() string {
	return "signup_policies"
}

// StorePolicy holds the storefront settings of one software line (at most one row per app).
//
// Whether buyers may ask for refunds still lives on apps (market_allow_refund); this row
// carries how long after payment they may ask on the store order page.
type StorePolicy struct {
	AppID     string    `gorm:"primaryKey;size:36;column:app_id" json:"-"`
	CreatedAt time.Time `gorm:"column:created_at" json:"-"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`

	RefundWindowHours int `gorm:"not null;default:24;column:refund_window_hours" json:"refund_window_hours"`

	UpdatedBy string `gorm:"size:36;not null;default:'';column:updated_by" json:"-"`
}

// TableName returns the table of per-line storefront settings.
func (StorePolicy) TableName() string {
	return "store_policies"
}

// Threshold curves of the user levels: equal steps, gently growing steps, or steps that grow fast.
const (
	LevelStrategyStep       = "step"
	LevelStrategyGentle     = "gentle"
	LevelStrategyAccelerate = "accelerate"
)

// LevelPolicy holds the user level settings of one software line (at most one row per app).
//
// Levels only bring commercial perks; points are never money. The main line's level discount
// lives here because the main line is the app itself and has no Edition row.
// Columns where 0 or false is a real choice carry no default tag, so GORM always writes them;
// the defaults come from DefaultLevelPolicy. A line keeps user levels once this row exists; the
// daily settlement turns these rules into points.
type LevelPolicy struct {
	AppID     string    `gorm:"primaryKey;size:36;column:app_id" json:"-"`
	CreatedAt time.Time `gorm:"column:created_at" json:"-"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`

	LevelCount int    `gorm:"not null;column:level_count" json:"level_count"`
	Strategy   string `gorm:"size:16;not null;default:'gentle';column:strategy" json:"strategy"`
	// Feature monitoring: without it the normal and advanced use rewards are not counted.
	TelemetryScoring   bool `gorm:"not null;column:telemetry_scoring" json:"telemetry_scoring"`
	NormalPoints       int  `gorm:"not null;column:normal_points" json:"normal_points"`
	NormalMonthlyCap   int  `gorm:"not null;column:normal_monthly_cap" json:"normal_monthly_cap"`
	AdvancedPoints     int  `gorm:"not null;column:advanced_points" json:"advanced_points"`
	AdvancedMonthlyCap int  `gorm:"not null;column:advanced_monthly_cap" json:"advanced_monthly_cap"`
	// One point per this many yuan paid; 0 turns the payment reward off.
	YuanPerPoint  int `gorm:"not null;column:yuan_per_point" json:"yuan_per_point"`
	RenewalPoints int `gorm:"not null;column:renewal_points" json:"renewal_points"`
	// Every SeniorityMonths of continuous subscription earns SeniorityPoints; 0 months turns it off.
	SeniorityMonths    int `gorm:"not null;column:seniority_months" json:"seniority_months"`
	SeniorityPoints    int `gorm:"not null;column:seniority_points" json:"seniority_points"`
	PointsCap          int `gorm:"not null;column:points_cap" json:"points_cap"`
	DailyActivePoints  int `gorm:"not null;column:daily_active_points" json:"daily_active_points"`
	WeeklyActivePoints int `gorm:"not null;column:weekly_active_points" json:"weekly_active_points"`
	ActiveMonthlyCap   int `gorm:"not null;column:active_monthly_cap" json:"active_monthly_cap"`
	LapseResetDays     int `gorm:"not null;column:lapse_reset_days" json:"lapse_reset_days"`
	HoldDays           int `gorm:"not null;column:hold_days" json:"hold_days"`
	IdleDecayDays      int `gorm:"not null;column:idle_decay_days" json:"idle_decay_days"`
	IdleDecayPercent   int `gorm:"not null;column:idle_decay_percent" json:"idle_decay_percent"`
	// Main line discount: lowest level that gets it (0 = off) and the price share paid, in percent.
	MainDiscountLevel int `gorm:"not null;column:main_discount_level" json:"main_discount_level"`
	MainDiscountRate  int `gorm:"not null;column:main_discount_rate" json:"main_discount_rate"`
	// SettledThrough is the last business day the daily settlement finished on this line.
	SettledThrough *time.Time `gorm:"column:settled_through" json:"-"`

	UpdatedBy string `gorm:"size:36;not null;default:'';column:updated_by" json:"-"`
}

// TableName returns the table of per-line user level settings.
func (LevelPolicy) TableName() string {
	return "level_policies"
}

// Edition kinds: sale editions can be bought by anyone; beta editions are granted, or let in by user level.
const (
	EditionKindSale = "sale"
	EditionKindBeta = "beta"
)

// EditionBase holds what the main line itself unlocks (at most one row per app). The main line is the
// app itself, so it has no Edition row; higher editions inherit these feature codes.
type EditionBase struct {
	AppID     string    `gorm:"primaryKey;size:36;column:app_id" json:"-"`
	CreatedAt time.Time `gorm:"column:created_at" json:"-"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"-"`

	// Comma-separated feature codes.
	FeatCodes string `gorm:"size:700;not null;column:feat_codes" json:"-"`

	UpdatedBy string `gorm:"size:36;not null;default:'';column:updated_by" json:"-"`
}

// TableName returns the table of per-line main line feature codes.
func (EditionBase) TableName() string {
	return "edition_bases"
}

// Edition is one ranked product line above the main line. A user holding several gets only the highest.
//
// Level perks use 0 for off. Columns where 0 is a real choice carry no default tag so GORM always
// writes them. Stored only for now: purchases do not pick an edition yet.
type Edition struct {
	EditionID string    `gorm:"primaryKey;size:36;column:edition_id" json:"edition_id"`
	AppID     string    `gorm:"size:36;not null;uniqueIndex:idx_editions_app_code;uniqueIndex:idx_editions_app_rank;column:app_id" json:"-"`
	CreatedAt time.Time `gorm:"column:created_at" json:"-"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"-"`

	// 1 is the lowest edition above the main line. Not named rank: that is a reserved word in MySQL 8.
	Rank int    `gorm:"not null;uniqueIndex:idx_editions_app_rank;column:edition_rank" json:"-"`
	Code string `gorm:"size:32;not null;uniqueIndex:idx_editions_app_code;column:code" json:"code"`
	Name string `gorm:"size:50;not null;column:name" json:"name"`
	Kind string `gorm:"size:16;not null;column:kind" json:"kind"`

	// Added on top of the line's own quotas.
	DeviceBonus  int `gorm:"not null;column:device_bonus" json:"device_bonus"`
	SessionBonus int `gorm:"not null;column:session_bonus" json:"session_bonus"`
	RebindBonus  int `gorm:"not null;column:rebind_bonus" json:"rebind_bonus"`
	// Comma-separated own feature codes; lower editions' codes are inherited.
	FeatCodes string `gorm:"size:700;not null;column:feat_codes" json:"-"`

	// Sale editions: a level discount on the price, a discount on the upgrade difference, and a trial.
	DiscountLevel int `gorm:"not null;column:discount_level" json:"discount_level"`
	DiscountRate  int `gorm:"not null;column:discount_rate" json:"discount_rate"`
	UpgradeLevel  int `gorm:"not null;column:upgrade_level" json:"upgrade_level"`
	UpgradeRate   int `gorm:"not null;column:upgrade_rate" json:"upgrade_rate"`
	TrialLevel    int `gorm:"not null;column:trial_level" json:"trial_level"`
	TrialDays     int `gorm:"not null;column:trial_days" json:"trial_days"`
	// Beta editions: the lowest level let in; 0 means granted by the owner only.
	BetaMinLevel int `gorm:"not null;column:beta_min_level" json:"beta_min_level"`
}

// TableName returns the table of ranked product lines.
func (Edition) TableName() string {
	return "editions"
}
