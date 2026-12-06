package config

import (
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

func TestAdmissionAndBackoffGettersFallBackOutsideTheirBounds(t *testing.T) {
	preserveConfigGlobals(t)
	ConfigData = nil
	want := AdmissionLimits{
		AdmitCapAccount: 16, AdmitCapLookup: 64, TrialAdmit: 8, Argon2Pool: 8, PoolCap: 128, PerLine: 32,
		RetryBase: 2 * time.Second, JitterCap: 3 * time.Second,
	}
	if got := GetAdmissionLimits(); got != want {
		t.Fatalf("admission without a configuration = %+v", got)
	}
	wantBackoff := PasswordBackoff{
		Window: 15 * time.Minute, SourceThreshold: 5, AccountThreshold: 20,
		Base: 30 * time.Second, Max: 15 * time.Minute, MissFloor: 300 * time.Millisecond,
	}
	if got := GetPasswordBackoff(); got != wantBackoff {
		t.Fatalf("backoff without a configuration = %+v", got)
	}
	if GetTerminalBootWindow() != 48*time.Hour {
		t.Fatal("boot window without a configuration")
	}

	ConfigData = DefaultConfig()
	if GetAdmissionLimits() != want || GetPasswordBackoff() != wantBackoff {
		t.Fatal("the default configuration differs from the built-in defaults")
	}
	ConfigData.Admission = AdmissionConfig{AdmitCapAccount: 4, AdmitCapLookup: 10, TrialAdmit: 2, Argon2Pool: 3, PoolCap: 20, PerLine: 5, JitterCapSeconds: 7, RetryBaseSeconds: 1}
	ConfigData.TerminalAuth = TerminalAuthConfig{BackoffWindowSeconds: 60, BackoffSourceThreshold: 2, BackoffAccountThreshold: 3, BackoffBaseSeconds: 10, BackoffMaxSeconds: 5, MissFloorMS: 150}
	ConfigData.TerminalProtocol.BootTimeWindowHours = 6
	got := GetAdmissionLimits()
	if got.AdmitCapAccount != 4 || got.AdmitCapLookup != 10 || got.TrialAdmit != 2 || got.Argon2Pool != 3 || got.PoolCap != 20 || got.PerLine != 5 ||
		got.JitterCap != 7*time.Second || got.RetryBase != time.Second {
		t.Fatalf("configured admission is not used: %+v", got)
	}
	backoff := GetPasswordBackoff()
	if backoff.Window != time.Minute || backoff.SourceThreshold != 2 || backoff.AccountThreshold != 3 || backoff.MissFloor != 150*time.Millisecond {
		t.Fatalf("configured backoff is not used: %+v", backoff)
	}
	if backoff.Base != 10*time.Second || backoff.Max != 10*time.Second {
		t.Fatalf("a cap below the base is raised to the base: %+v", backoff)
	}
	if GetTerminalBootWindow() != 6*time.Hour {
		t.Fatal("configured boot window is not used")
	}

	ConfigData.Admission = AdmissionConfig{AdmitCapAccount: -1, PoolCap: 1 << 30}
	ConfigData.TerminalAuth = TerminalAuthConfig{MissFloorMS: 60_000}
	ConfigData.TerminalProtocol.BootTimeWindowHours = 10_000
	if GetAdmissionLimits().AdmitCapAccount != 16 || GetAdmissionLimits().PoolCap != 128 || GetPasswordBackoff().MissFloor != 300*time.Millisecond ||
		GetTerminalBootWindow() != 48*time.Hour {
		t.Fatal("out-of-bounds values do not fall back")
	}
}

func TestCheckAdmission(t *testing.T) {
	preserveConfigGlobals(t)
	ConfigData = DefaultConfig()
	if warning, err := CheckAdmission(); warning != "" || err != nil {
		t.Fatalf("defaults: warning %q, err %v", warning, err)
	}
	ConfigData.Admission.Argon2Pool = 17
	if _, err := CheckAdmission(); err == nil || !strings.Contains(err.Error(), "argon2_pool") {
		t.Fatalf("a password pool looser than the account cap must stop the start, got %v", err)
	}
	ConfigData = DefaultConfig()
	ConfigData.Admission.PoolCap = 80
	if warning, err := CheckAdmission(); err != nil || !strings.Contains(warning, "pool_cap") {
		t.Fatalf("a pool cap not above both admission caps: warning %q, err %v", warning, err)
	}
}

func TestReissueReplayWindowFallsBackOutsideItsBounds(t *testing.T) {
	preserveConfigGlobals(t)
	ConfigData = nil
	if GetTerminalReissueReplayWindow() != 10*time.Minute {
		t.Fatal("default without a configuration")
	}
	ConfigData = DefaultConfig()
	if GetTerminalReissueReplayWindow() != 10*time.Minute {
		t.Fatal("the default configuration differs from the built-in default")
	}
	ConfigData.TerminalSession.ReissueReplaySeconds = 90
	if GetTerminalReissueReplayWindow() != 90*time.Second {
		t.Fatal("configured window is not used")
	}
	for _, invalid := range []int{0, 4, 3601} {
		ConfigData.TerminalSession.ReissueReplaySeconds = invalid
		if GetTerminalReissueReplayWindow() != 10*time.Minute {
			t.Fatalf("window %d does not fall back", invalid)
		}
	}
}

func TestTerminalAllowLegacyZeroIVReissue(t *testing.T) {
	preserveConfigGlobals(t)

	ConfigData = nil
	if !GetTerminalAllowLegacyZeroIVReissue() {
		t.Fatal("nil config must default to allowing legacy zero-IV reissue")
	}

	ConfigData = DefaultConfig()
	if ConfigData.TerminalAuth.AllowLegacyZeroIVReissue != nil {
		t.Fatal("default config should leave allow_legacy_zero_iv_reissue unset")
	}
	if !GetTerminalAllowLegacyZeroIVReissue() {
		t.Fatal("unset allow_legacy_zero_iv_reissue must default to true")
	}

	allowFalse := false
	ConfigData.TerminalAuth.AllowLegacyZeroIVReissue = &allowFalse
	if GetTerminalAllowLegacyZeroIVReissue() {
		t.Fatal("explicit false must disable legacy zero-IV reissue")
	}

	allowTrue := true
	ConfigData.TerminalAuth.AllowLegacyZeroIVReissue = &allowTrue
	if !GetTerminalAllowLegacyZeroIVReissue() {
		t.Fatal("explicit true must allow legacy zero-IV reissue")
	}

	// Verify YAML unmarshaling distinguishes omitted (defaults true) from explicit false.
	omitted := *DefaultConfig()
	if err := yaml.Unmarshal([]byte("terminal_auth:\n  miss_floor_ms: 250\n"), &omitted); err != nil {
		t.Fatalf("unmarshal omitted flag: %v", err)
	}
	if omitted.TerminalAuth.AllowLegacyZeroIVReissue != nil {
		t.Fatal("omitted YAML key must leave pointer nil")
	}
	ConfigData = &omitted
	if !GetTerminalAllowLegacyZeroIVReissue() {
		t.Fatal("omitted YAML key must default to true")
	}

	disabled := *DefaultConfig()
	if err := yaml.Unmarshal([]byte("terminal_auth:\n  allow_legacy_zero_iv_reissue: false\n"), &disabled); err != nil {
		t.Fatalf("unmarshal false flag: %v", err)
	}
	if disabled.TerminalAuth.AllowLegacyZeroIVReissue == nil || *disabled.TerminalAuth.AllowLegacyZeroIVReissue {
		t.Fatal("YAML false must set pointer to false")
	}
	ConfigData = &disabled
	if GetTerminalAllowLegacyZeroIVReissue() {
		t.Fatal("YAML false must disable legacy zero-IV reissue")
	}

	enabled := *DefaultConfig()
	if err := yaml.Unmarshal([]byte("terminal_auth:\n  allow_legacy_zero_iv_reissue: true\n"), &enabled); err != nil {
		t.Fatalf("unmarshal true flag: %v", err)
	}
	if enabled.TerminalAuth.AllowLegacyZeroIVReissue == nil || !*enabled.TerminalAuth.AllowLegacyZeroIVReissue {
		t.Fatal("YAML true must set pointer to true")
	}
	ConfigData = &enabled
	if !GetTerminalAllowLegacyZeroIVReissue() {
		t.Fatal("YAML true must allow legacy zero-IV reissue")
	}
}