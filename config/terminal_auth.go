package config

import (
	"fmt"
	"time"
)

// AdmissionConfig holds the concurrency caps of the two bootstrap paths. Each cap counts
// bootstraps in flight, not bootstraps per second. 0 or a value out of bounds uses the default.
type AdmissionConfig struct {
	// AdmitCapAccount caps account first authentications, which run the slow password hash;
	// AdmitCapLookup caps the paths that only look a credential up.
	AdmitCapAccount int `yaml:"admit_cap_account"`
	AdmitCapLookup  int `yaml:"admit_cap_lookup"`
	// TrialAdmit caps trial identities on top of their mode's cap, so a trial flood cannot use
	// the slots of paying users.
	TrialAdmit int `yaml:"trial_admit"`
	// Argon2Pool caps password checks running at once; it must not exceed AdmitCapAccount.
	Argon2Pool int `yaml:"argon2_pool"`
	// PoolCap caps bootstraps before decryption, so the costly open is never reached by a flood
	// the admission caps would only turn away afterwards; PerLine caps one line's share of it.
	PoolCap int `yaml:"pool_cap"`
	PerLine int `yaml:"per_line"`
	// A rejected bootstrap is told to retry RetryBaseSeconds later plus a random 0 to
	// JitterCapSeconds, so those turned away in the same second do not return together.
	JitterCapSeconds int `yaml:"jitter_cap_seconds"`
	RetryBaseSeconds int `yaml:"retry_base_seconds"`
}

// TerminalAuthConfig holds terminal authentication settings such as first-auth password backoff
// and protocol migration flags.
type TerminalAuthConfig struct {
	// Wrong passwords are counted per account and source and per account within
	// BackoffWindowSeconds. Past a threshold every further failure doubles a delay that starts at
	// BackoffBaseSeconds and stops at BackoffMaxSeconds.
	BackoffWindowSeconds    int `yaml:"backoff_window_seconds"`
	BackoffSourceThreshold  int `yaml:"backoff_source_threshold"`
	BackoffAccountThreshold int `yaml:"backoff_account_threshold"`
	BackoffBaseSeconds      int `yaml:"backoff_base_seconds"`
	BackoffMaxSeconds       int `yaml:"backoff_max_seconds"`
	// MissFloorMS is how long after the request an unknown user name is answered, so the answer
	// takes about as long as a password check and does not tell which names exist.
	MissFloorMS int `yaml:"miss_floor_ms"`
	// AuthWindowSeconds is how long a third-party sign-in ticket lives: long enough to take out a
	// phone and scan, short enough that a code left on screen is not photographed and used.
	AuthWindowSeconds int `yaml:"auth_window_seconds"`
	// AllowLegacyZeroIVReissue controls whether session rebuilds still accept legacy 32-byte
	// zero-IV nonce ciphertexts. Left nil (omitted in YAML), it defaults to true during the
	// telemetry migration window; set explicitly to false to sunset legacy clients.
	AllowLegacyZeroIVReissue *bool `yaml:"allow_legacy_zero_iv_reissue"`
}

// Bootstrap defaults and bounds. A configured value outside its bounds uses the default.
const (
	DefaultAdmitCapAccount         = 16
	DefaultAdmitCapLookup          = 64
	DefaultTrialAdmit              = 8
	DefaultArgon2Pool              = 8
	DefaultAdmissionPoolCap        = 128
	DefaultAdmissionPerLine        = 32
	DefaultAdmissionJitterSeconds  = 3
	DefaultAdmissionRetryBase      = 2
	maxAdmissionCap                = 100_000
	maxAdmissionSeconds            = 3600
	DefaultBackoffWindowSeconds    = 900
	DefaultBackoffSourceThreshold  = 5
	DefaultBackoffAccountThreshold = 20
	DefaultBackoffBaseSeconds      = 30
	DefaultBackoffMaxSeconds       = 900
	maxBackoffSeconds              = 24 * 3600
	maxBackoffThreshold            = 10_000
	DefaultMissFloorMS             = 300
	maxMissFloorMS                 = 10_000
	DefaultAuthWindowSeconds       = 300
	minAuthWindowSeconds           = 60
	maxAuthWindowSeconds           = 1800
	DefaultTerminalBootWindowHours = 48
	maxTerminalBootWindowHours     = 30 * 24
)

// TrialAdmissionRetryBase replaces the retry base for rejected trial bootstraps: a trial user
// deciding whether to keep the product is lost if kept waiting.
const TrialAdmissionRetryBase = time.Second

func admission() AdmissionConfig {
	cfg := Current()
	if cfg == nil {
		return AdmissionConfig{}
	}
	return cfg.Admission
}

func terminalAuth() TerminalAuthConfig {
	cfg := Current()
	if cfg == nil {
		return TerminalAuthConfig{}
	}
	return cfg.TerminalAuth
}

// AdmissionLimits are the bootstrap concurrency caps and retry spread.
type AdmissionLimits struct {
	AdmitCapAccount int
	AdmitCapLookup  int
	TrialAdmit      int
	Argon2Pool      int
	PoolCap         int
	PerLine         int
	RetryBase       time.Duration
	JitterCap       time.Duration
}

// GetAdmissionLimits returns the bootstrap concurrency caps and retry spread.
func GetAdmissionLimits() AdmissionLimits {
	c := admission()
	return AdmissionLimits{
		AdmitCapAccount: boundedInt(c.AdmitCapAccount, DefaultAdmitCapAccount, 1, maxAdmissionCap),
		AdmitCapLookup:  boundedInt(c.AdmitCapLookup, DefaultAdmitCapLookup, 1, maxAdmissionCap),
		TrialAdmit:      boundedInt(c.TrialAdmit, DefaultTrialAdmit, 1, maxAdmissionCap),
		Argon2Pool:      boundedInt(c.Argon2Pool, DefaultArgon2Pool, 1, maxAdmissionCap),
		PoolCap:         boundedInt(c.PoolCap, DefaultAdmissionPoolCap, 1, maxAdmissionCap),
		PerLine:         boundedInt(c.PerLine, DefaultAdmissionPerLine, 1, maxAdmissionCap),
		RetryBase:       time.Duration(boundedInt(c.RetryBaseSeconds, DefaultAdmissionRetryBase, 1, maxAdmissionSeconds)) * time.Second,
		JitterCap:       time.Duration(boundedInt(c.JitterCapSeconds, DefaultAdmissionJitterSeconds, 1, maxAdmissionSeconds)) * time.Second,
	}
}

// PasswordBackoff is the account gate of first authentication.
type PasswordBackoff struct {
	Window           time.Duration
	SourceThreshold  int
	AccountThreshold int
	Base             time.Duration
	Max              time.Duration
	MissFloor        time.Duration
}

// GetPasswordBackoff returns the account gate of first authentication.
func GetPasswordBackoff() PasswordBackoff {
	c := terminalAuth()
	backoff := PasswordBackoff{
		Window:           time.Duration(boundedInt(c.BackoffWindowSeconds, DefaultBackoffWindowSeconds, 1, maxBackoffSeconds)) * time.Second,
		SourceThreshold:  boundedInt(c.BackoffSourceThreshold, DefaultBackoffSourceThreshold, 1, maxBackoffThreshold),
		AccountThreshold: boundedInt(c.BackoffAccountThreshold, DefaultBackoffAccountThreshold, 1, maxBackoffThreshold),
		Base:             time.Duration(boundedInt(c.BackoffBaseSeconds, DefaultBackoffBaseSeconds, 1, maxBackoffSeconds)) * time.Second,
		Max:              time.Duration(boundedInt(c.BackoffMaxSeconds, DefaultBackoffMaxSeconds, 1, maxBackoffSeconds)) * time.Second,
		MissFloor:        time.Duration(boundedInt(c.MissFloorMS, DefaultMissFloorMS, 1, maxMissFloorMS)) * time.Millisecond,
	}
	if backoff.Max < backoff.Base {
		backoff.Max = backoff.Base
	}
	return backoff
}

// GetAuthWindow returns how long a third-party sign-in ticket lives.
func GetAuthWindow() time.Duration {
	return time.Duration(boundedInt(terminalAuth().AuthWindowSeconds, DefaultAuthWindowSeconds, minAuthWindowSeconds, maxAuthWindowSeconds)) * time.Second
}

// GetTerminalAllowLegacyZeroIVReissue reports whether session rebuilds still accept legacy
// 32-byte zero-IV nonce ciphertexts. Omitting the field defaults to true so operators can monitor
// legacy hits before turning fallback support off.
func GetTerminalAllowLegacyZeroIVReissue() bool {
	if allow := terminalAuth().AllowLegacyZeroIVReissue; allow != nil {
		return *allow
	}
	return true
}

// Session rebuild replay window bounds, in seconds.
const (
	DefaultTerminalReissueReplaySeconds = 600
	minTerminalReissueReplaySeconds     = 5
	maxTerminalReissueReplaySeconds     = 3600
)

// GetTerminalReissueReplayWindow returns how long a resent session rebuild is answered with its
// first response. Past it, the reused key counts as stolen.
func GetTerminalReissueReplayWindow() time.Duration {
	cfg := Current()
	seconds := DefaultTerminalReissueReplaySeconds
	if cfg != nil {
		seconds = boundedInt(cfg.TerminalSession.ReissueReplaySeconds, DefaultTerminalReissueReplaySeconds, minTerminalReissueReplaySeconds, maxTerminalReissueReplaySeconds)
	}
	return time.Duration(seconds) * time.Second
}

// GetTerminalBootWindow returns how far a first authentication timestamp may be from the server
// clock, either way. It is also how long a passed inner nonce is remembered.
func GetTerminalBootWindow() time.Duration {
	hours := boundedInt(terminalProtocol().BootTimeWindowHours, DefaultTerminalBootWindowHours, 1, maxTerminalBootWindowHours)
	return time.Duration(hours) * time.Hour
}

// CheckAdmission refuses a password pool looser than the account cap it is a part of, and warns
// when the cap before decryption is not above both admission caps together.
func CheckAdmission() (warning string, err error) {
	limits := GetAdmissionLimits()
	if limits.Argon2Pool > limits.AdmitCapAccount {
		return "", fmt.Errorf("admission.argon2_pool (%d) must not exceed admit_cap_account (%d)", limits.Argon2Pool, limits.AdmitCapAccount)
	}
	if sum := limits.AdmitCapAccount + limits.AdmitCapLookup; limits.PoolCap <= sum {
		return fmt.Sprintf("admission.pool_cap (%d) is not above admit_cap_account plus admit_cap_lookup (%d); decryption is reached before admission turns bootstraps away", limits.PoolCap, sum), nil
	}
	return "", nil
}
