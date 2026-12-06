package config

import "time"

// RiskScoreConfig is the trust score table (PR RiskScore): where each kind of identity starts,
// what each signal takes off, the score below which each enforcement tier starts, and how often
// the scores are worked out again. A value outside its bounds uses the default.
type RiskScoreConfig struct {
	StartAccount int `yaml:"start_account"`
	StartHardKey int `yaml:"start_hardkey"`
	StartOneCard int `yaml:"start_onecard"`
	StartTrial   int `yaml:"start_trial"`

	ConcurrentDevice int `yaml:"concurrent_device"`
	ReqPattern       int `yaml:"req_pattern"`
	GeoJump          int `yaml:"geo_jump"`
	LinkDensity      int `yaml:"link_density"`
	PaymentRisk      int `yaml:"payment_risk"`

	NotifyBelow   int `yaml:"notify_below"`
	RestrictBelow int `yaml:"restrict_below"`
	DropBelow     int `yaml:"drop_below"`
	// LevelShift moves all three tiers down for a relaxed line and up for a strict one.
	LevelShift   int `yaml:"level_shift"`
	CycleSeconds int `yaml:"cycle_seconds"`
}

// RiskSignalConfig is when each scored signal is recorded (PR SignalBar).
type RiskSignalConfig struct {
	PatternMinRequests   int     `yaml:"pattern_min_requests"`
	PatternMaxCV         float64 `yaml:"pattern_max_cv"`
	GeoWindowMinutes     int     `yaml:"geo_window_minutes"`
	LinkDeviceIdentities int     `yaml:"link_device_identities"`
	LinkIPIdentities     int     `yaml:"link_ip_identities"`
	PaymentRefunds       int     `yaml:"payment_refunds"`
	PaymentWindowDays    int     `yaml:"payment_window_days"`
}

// Risk scoring defaults and bounds.
const (
	DefaultRiskDeviceCap            = 4
	DefaultRiskPatternWindowSeconds = 600
	DefaultRiskTrustDecayDays       = 7
	DefaultRiskScoreCycleSeconds    = 300
	maxRiskScore                    = 100
	maxRiskCount                    = 10000
)

// DefaultRiskScore is the score table before any configuration.
var DefaultRiskScore = RiskScoreConfig{
	StartAccount: 100, StartHardKey: 90, StartOneCard: 80, StartTrial: 60,
	ConcurrentDevice: 10, ReqPattern: 15, GeoJump: 5, LinkDensity: 15, PaymentRisk: 15,
	NotifyBelow: 60, RestrictBelow: 40, DropBelow: 20, LevelShift: 10, CycleSeconds: DefaultRiskScoreCycleSeconds,
}

// DefaultRiskSignals is when each signal is recorded before any configuration.
var DefaultRiskSignals = RiskSignalConfig{
	PatternMinRequests: 20, PatternMaxCV: 0.1, GeoWindowMinutes: 60, LinkDeviceIdentities: 5,
	LinkIPIdentities: 20, PaymentRefunds: 2, PaymentWindowDays: 30,
}

// GetRiskScore returns the score table with every value out of bounds replaced by its default.
func GetRiskScore() RiskScoreConfig {
	configured, fallback := risk().Score, DefaultRiskScore
	score := func(value, def int) int { return boundedInt(value, def, 1, maxRiskScore) }
	return RiskScoreConfig{
		StartAccount: score(configured.StartAccount, fallback.StartAccount), StartHardKey: score(configured.StartHardKey, fallback.StartHardKey),
		StartOneCard: score(configured.StartOneCard, fallback.StartOneCard), StartTrial: score(configured.StartTrial, fallback.StartTrial),
		ConcurrentDevice: score(configured.ConcurrentDevice, fallback.ConcurrentDevice), ReqPattern: score(configured.ReqPattern, fallback.ReqPattern),
		GeoJump: score(configured.GeoJump, fallback.GeoJump), LinkDensity: score(configured.LinkDensity, fallback.LinkDensity),
		PaymentRisk: score(configured.PaymentRisk, fallback.PaymentRisk),
		NotifyBelow: score(configured.NotifyBelow, fallback.NotifyBelow), RestrictBelow: score(configured.RestrictBelow, fallback.RestrictBelow),
		DropBelow: score(configured.DropBelow, fallback.DropBelow), LevelShift: score(configured.LevelShift, fallback.LevelShift),
		CycleSeconds: boundedInt(configured.CycleSeconds, fallback.CycleSeconds, 30, 3600),
	}
}

// GetRiskSignals returns when each signal is recorded, with defaults for values out of bounds.
func GetRiskSignals() RiskSignalConfig {
	configured, fallback := risk().Signals, DefaultRiskSignals
	cv := configured.PatternMaxCV
	if cv <= 0 || cv >= 1 {
		cv = fallback.PatternMaxCV
	}
	return RiskSignalConfig{
		PatternMinRequests: boundedInt(configured.PatternMinRequests, fallback.PatternMinRequests, 3, maxRiskCount), PatternMaxCV: cv,
		GeoWindowMinutes:     boundedInt(configured.GeoWindowMinutes, fallback.GeoWindowMinutes, 1, 24*60),
		LinkDeviceIdentities: boundedInt(configured.LinkDeviceIdentities, fallback.LinkDeviceIdentities, 1, maxRiskCount),
		LinkIPIdentities:     boundedInt(configured.LinkIPIdentities, fallback.LinkIPIdentities, 1, maxRiskCount),
		PaymentRefunds:       boundedInt(configured.PaymentRefunds, fallback.PaymentRefunds, 1, maxRiskCount),
		PaymentWindowDays:    boundedInt(configured.PaymentWindowDays, fallback.PaymentWindowDays, 1, 365),
	}
}

// GetRiskDeviceCap is how many sessions an identity may have online at once before the concurrent
// device signal is recorded (PR DeviceCap).
func GetRiskDeviceCap() int {
	return boundedInt(risk().DeviceCap, DefaultRiskDeviceCap, 1, maxRiskCount)
}

// GetRiskPatternWindow is the window request timing is judged over (PR PatternWindow).
func GetRiskPatternWindow() time.Duration {
	return time.Duration(boundedInt(risk().PatternWindowSeconds, DefaultRiskPatternWindowSeconds, 60, 24*3600)) * time.Second
}

// GetRiskTrustDecay is how long a signal's deduction takes to wear off (PR TrustDecayRate).
func GetRiskTrustDecay() time.Duration {
	return time.Duration(boundedInt(risk().TrustDecayDays, DefaultRiskTrustDecayDays, 1, 90)) * 24 * time.Hour
}
