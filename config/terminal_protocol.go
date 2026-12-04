package config

import (
	"fmt"
	"time"
)

// TerminalProtocolConfig holds the limits of the terminal frame pipeline.
type TerminalProtocolConfig struct {
	// SourcePerMinute and SourceBurst size the token bucket each source address draws on before
	// any signature is checked. 0 uses the default.
	SourcePerMinute int `yaml:"source_per_minute"`
	SourceBurst     int `yaml:"source_burst"`
	// SessionPerMinute and SessionBurst size the bucket of each session's daily requests on lines
	// that set no rate of their own. SessionPerMinuteMax caps what a line may set; a global
	// default above it stops the server from starting.
	SessionPerMinute    int `yaml:"session_per_minute"`
	SessionBurst        int `yaml:"session_burst"`
	SessionPerMinuteMax int `yaml:"session_per_minute_max"`
	// TimeWindowSeconds is how far the timestamp of a daily request or heartbeat may be from the
	// server clock, either way.
	TimeWindowSeconds int `yaml:"time_window_seconds"`
	// DedupeTTLSeconds is how long a (session, sequence) entry is kept for replay checks. It must
	// not be shorter than the time window; shorter than two windows draws a warning.
	DedupeTTLSeconds int `yaml:"dedupe_ttl_seconds"`
	// SizeCapBytes is the largest request frame; UnzipCapBytes the largest inflated plaintext.
	SizeCapBytes  int `yaml:"size_cap_bytes"`
	UnzipCapBytes int `yaml:"unzip_cap_bytes"`
	// BootTimeWindowHours is how far a first authentication timestamp may be from the server
	// clock, either way; it is also how long a passed inner nonce is remembered.
	BootTimeWindowHours int `yaml:"boot_time_window_hours"`
	// OpIDTTLHours is how long a daily action is remembered by its OpID, so a retry gets the
	// first result instead of running twice.
	OpIDTTLHours int `yaml:"op_id_ttl_hours"`
}

// RiskConfig holds the thresholds of risk handling.
type RiskConfig struct {
	// AnomalyStreak is how many protocol failures in a row count as an anomaly. 0 or less uses the
	// default: a zero threshold would accuse on the first failure.
	AnomalyStreak int `yaml:"anomaly_streak"`
	// SrcGateFactor multiplies AnomalyStreak into how many failures one source address may cause
	// in a minute before it is dropped for a while; addresses shared by many clients need the
	// headroom.
	SrcGateFactor int `yaml:"src_gate_factor"`
	// ThrottleFactor multiplies a session's rate and burst while a Throttle enforcement runs.
	// Outside (0, 1] it uses the default; at least one request a minute always stays.
	ThrottleFactor float64 `yaml:"throttle_factor"`
	// NotifyHours, ThrottleHours, RestrictHours and DropHours are how long each enforcement runs
	// before it steps down or ends. 0 or less uses the default.
	NotifyHours   int `yaml:"notify_hours"`
	ThrottleHours int `yaml:"throttle_hours"`
	RestrictHours int `yaml:"restrict_hours"`
	DropHours     int `yaml:"drop_hours"`
	// SignalRetentionDays is how long risk signals are kept. 0 or less uses the default; anything
	// shorter than the seven-day prior-offence window stops the server from starting.
	SignalRetentionDays int `yaml:"signal_retention_days"`
	// TSkewCapSeconds is how far a client-reported event time may stray from the server's clock;
	// further off, the event is recorded at the server's time. 0 or less uses the default.
	TSkewCapSeconds int `yaml:"tskew_cap_seconds"`
	// DeviceCap, PatternWindowSeconds and TrustDecayDays feed the trust score; Score and Signals
	// hold its table and its signal thresholds. 0 or less uses the default.
	DeviceCap            int              `yaml:"device_cap"`
	PatternWindowSeconds int              `yaml:"pattern_window_seconds"`
	TrustDecayDays       int              `yaml:"trust_decay_days"`
	Score                RiskScoreConfig  `yaml:"score"`
	Signals              RiskSignalConfig `yaml:"signals"`
}

// Terminal pipeline defaults and bounds. A configured value outside its bounds uses the default.
const (
	DefaultTerminalRatePerMinute     = 60
	DefaultTerminalRateBurst         = 60
	DefaultTerminalSessionRateMax    = 600
	maxTerminalRate                  = 100000
	DefaultTerminalTimeWindowSeconds = 300
	minTerminalTimeWindowSeconds     = 30
	maxTerminalTimeWindowSeconds     = 3600
	DefaultTerminalDedupeTTLSeconds  = 600
	minTerminalDedupeTTLSeconds      = 60
	maxTerminalDedupeTTLSeconds      = 24 * 3600
	DefaultTerminalSizeCapBytes      = 256 << 10
	DefaultTerminalUnzipCapBytes     = 1 << 20
	minTerminalCapBytes              = 1 << 10
	maxTerminalSizeCapBytes          = 16 << 20
	maxTerminalUnzipCapBytes         = 64 << 20
	DefaultRiskAnomalyStreak         = 5
	DefaultRiskSrcGateFactor         = 4
	maxRiskThreshold                 = 1000
	DefaultRiskThrottleFactor        = 0.5
	DefaultRiskNotifyHours           = 24
	DefaultRiskThrottleHours         = 6
	DefaultRiskRestrictHours         = 24
	DefaultRiskDropHours             = 6
	maxRiskEnforceHours              = 30 * 24
	DefaultRiskSignalRetentionDays   = 90
	// MinRiskSignalRetentionDays is the prior-offence window: a repeat within it escalates.
	MinRiskSignalRetentionDays = 7
	maxRiskSignalRetentionDays = 3650
	DefaultRiskTSkewCapSeconds = 300
	maxRiskTSkewCapSeconds     = 24 * 3600
)

func boundedInt(configured, fallback, lowest, highest int) int {
	if configured >= lowest && configured <= highest {
		return configured
	}
	return fallback
}

func terminalProtocol() TerminalProtocolConfig {
	cfg := Current()
	if cfg == nil {
		return TerminalProtocolConfig{}
	}
	return cfg.TerminalProtocol
}

// GetTerminalSourceRate returns the per-minute refill and the burst of the per-source bucket.
func GetTerminalSourceRate() (perMinute, burst int) {
	c := terminalProtocol()
	return boundedInt(c.SourcePerMinute, DefaultTerminalRatePerMinute, 1, maxTerminalRate),
		boundedInt(c.SourceBurst, DefaultTerminalRateBurst, 1, maxTerminalRate)
}

// GetTerminalSessionRate returns the platform default per-minute refill and burst of the
// per-session bucket.
func GetTerminalSessionRate() (perMinute, burst int) {
	c := terminalProtocol()
	return boundedInt(c.SessionPerMinute, DefaultTerminalRatePerMinute, 1, maxTerminalRate),
		boundedInt(c.SessionBurst, DefaultTerminalRateBurst, 1, maxTerminalRate)
}

// GetTerminalSessionRateMax returns the highest per-minute session rate a line may set.
func GetTerminalSessionRateMax() int {
	return boundedInt(terminalProtocol().SessionPerMinuteMax, DefaultTerminalSessionRateMax, 1, maxTerminalRate)
}

// GetTerminalTimeWindow returns how far a request timestamp may be from the server clock.
func GetTerminalTimeWindow() time.Duration {
	seconds := boundedInt(terminalProtocol().TimeWindowSeconds, DefaultTerminalTimeWindowSeconds, minTerminalTimeWindowSeconds, maxTerminalTimeWindowSeconds)
	return time.Duration(seconds) * time.Second
}

// GetTerminalDedupeTTL returns how long a replay check entry is kept.
func GetTerminalDedupeTTL() time.Duration {
	seconds := boundedInt(terminalProtocol().DedupeTTLSeconds, DefaultTerminalDedupeTTLSeconds, minTerminalDedupeTTLSeconds, maxTerminalDedupeTTLSeconds)
	return time.Duration(seconds) * time.Second
}

// GetTerminalSizeCap returns the largest request frame in bytes.
func GetTerminalSizeCap() int {
	return boundedInt(terminalProtocol().SizeCapBytes, DefaultTerminalSizeCapBytes, minTerminalCapBytes, maxTerminalSizeCapBytes)
}

// GetTerminalUnzipCap returns the largest inflated daily plaintext in bytes.
func GetTerminalUnzipCap() int {
	return boundedInt(terminalProtocol().UnzipCapBytes, DefaultTerminalUnzipCapBytes, minTerminalCapBytes, maxTerminalUnzipCapBytes)
}

// OpID retention bounds, in hours.
const (
	DefaultTerminalOpIDTTLHours = 24
	maxTerminalOpIDTTLHours     = 30 * 24
)

// GetTerminalOpIDTTL returns how long a daily action is remembered by its OpID.
func GetTerminalOpIDTTL() time.Duration {
	hours := boundedInt(terminalProtocol().OpIDTTLHours, DefaultTerminalOpIDTTLHours, 1, maxTerminalOpIDTTLHours)
	return time.Duration(hours) * time.Hour
}

// GetRiskAnomalyStreak returns how many protocol failures in a row count as an anomaly.
func GetRiskAnomalyStreak() int {
	cfg := Current()
	if cfg == nil {
		return DefaultRiskAnomalyStreak
	}
	return boundedInt(cfg.Risk.AnomalyStreak, DefaultRiskAnomalyStreak, 1, maxRiskThreshold)
}

// GetRiskSrcGateFactor returns the multiplier from AnomalyStreak to the per-source threshold.
func GetRiskSrcGateFactor() int {
	cfg := Current()
	if cfg == nil {
		return DefaultRiskSrcGateFactor
	}
	return boundedInt(cfg.Risk.SrcGateFactor, DefaultRiskSrcGateFactor, 1, maxRiskThreshold)
}

func risk() RiskConfig {
	cfg := Current()
	if cfg == nil {
		return RiskConfig{}
	}
	return cfg.Risk
}

// GetRiskThrottleFactor returns what a Throttle enforcement multiplies a session's rate by.
func GetRiskThrottleFactor() float64 {
	if factor := risk().ThrottleFactor; factor > 0 && factor <= 1 {
		return factor
	}
	return DefaultRiskThrottleFactor
}

// GetRiskEnforceTTL returns how long an enforcement with the given action runs before it steps
// down or ends; zero for actions that never run out on their own.
func GetRiskEnforceTTL(action string) time.Duration {
	c := risk()
	var configured, fallback int
	switch action {
	case "notify":
		configured, fallback = c.NotifyHours, DefaultRiskNotifyHours
	case "throttle":
		configured, fallback = c.ThrottleHours, DefaultRiskThrottleHours
	case "restrict_device":
		configured, fallback = c.RestrictHours, DefaultRiskRestrictHours
	case "drop":
		configured, fallback = c.DropHours, DefaultRiskDropHours
	default:
		return 0
	}
	return time.Duration(boundedInt(configured, fallback, 1, maxRiskEnforceHours)) * time.Hour
}

// GetRiskSignalRetention returns how long risk signals are kept.
func GetRiskSignalRetention() time.Duration {
	days := risk().SignalRetentionDays
	if days <= 0 || days > maxRiskSignalRetentionDays {
		days = DefaultRiskSignalRetentionDays
	}
	return time.Duration(days) * 24 * time.Hour
}

// GetRiskTSkewCap returns how far a client-reported time may stray from the server's clock before
// the server's time is recorded instead.
func GetRiskTSkewCap() time.Duration {
	return time.Duration(boundedInt(risk().TSkewCapSeconds, DefaultRiskTSkewCapSeconds, 1, maxRiskTSkewCapSeconds)) * time.Second
}

// CheckTerminalProtocol refuses a global session rate above the per-line cap, a replay entry
// that outlives the time window by less than the window itself, and risk signals kept for less
// than the prior-offence window. A frame is accepted anywhere in a span of two windows around its
// timestamp, so an entry shorter than two windows lets a late replay through; that is a warning.
func CheckTerminalProtocol() (warning string, err error) {
	perMinute, _ := GetTerminalSessionRate()
	if highest := GetTerminalSessionRateMax(); perMinute > highest {
		return "", fmt.Errorf("terminal_protocol.session_per_minute (%d) must not exceed session_per_minute_max (%d)", perMinute, highest)
	}
	if days := risk().SignalRetentionDays; days > 0 && days < MinRiskSignalRetentionDays {
		return "", fmt.Errorf("risk.signal_retention_days (%d) must not be shorter than the %d-day prior-offence window", days, MinRiskSignalRetentionDays)
	}
	window, dedupe := GetTerminalTimeWindow(), GetTerminalDedupeTTL()
	switch {
	case dedupe < window:
		return "", fmt.Errorf("terminal_protocol.dedupe_ttl_seconds (%s) must not be shorter than time_window_seconds (%s)", dedupe, window)
	case dedupe < 2*window:
		return fmt.Sprintf("terminal_protocol.dedupe_ttl_seconds (%s) is shorter than two time windows (%s); a replay late in the window escapes the check", dedupe, 2*window), nil
	}
	return "", nil
}
