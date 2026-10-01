package config

import (
	"strings"
	"testing"
	"time"
)

func TestTerminalProtocolGettersFallBackOutsideTheirBounds(t *testing.T) {
	preserveConfigGlobals(t)
	ConfigData = nil
	if perMinute, burst := GetTerminalSourceRate(); perMinute != 60 || burst != 60 {
		t.Fatalf("source rate without a configuration = %d/%d", perMinute, burst)
	}
	if GetTerminalTimeWindow() != 5*time.Minute || GetTerminalDedupeTTL() != 10*time.Minute {
		t.Fatal("window defaults without a configuration")
	}
	if GetTerminalSizeCap() != 256<<10 || GetTerminalUnzipCap() != 1<<20 || GetTerminalSessionRateMax() != 600 {
		t.Fatal("cap defaults without a configuration")
	}
	if GetRiskAnomalyStreak() != 5 || GetRiskSrcGateFactor() != 4 {
		t.Fatal("risk defaults without a configuration")
	}

	ConfigData = DefaultConfig()
	ConfigData.TerminalProtocol = TerminalProtocolConfig{
		SourcePerMinute: 120, SourceBurst: 30, SessionPerMinute: 90, SessionBurst: 20, SessionPerMinuteMax: 300,
		TimeWindowSeconds: 120, DedupeTTLSeconds: 240, SizeCapBytes: 64 << 10, UnzipCapBytes: 512 << 10,
	}
	ConfigData.Risk = RiskConfig{AnomalyStreak: 7, SrcGateFactor: 10}
	if perMinute, burst := GetTerminalSourceRate(); perMinute != 120 || burst != 30 {
		t.Fatalf("configured source rate = %d/%d", perMinute, burst)
	}
	if perMinute, burst := GetTerminalSessionRate(); perMinute != 90 || burst != 20 {
		t.Fatalf("configured session rate = %d/%d", perMinute, burst)
	}
	if GetTerminalTimeWindow() != 2*time.Minute || GetTerminalDedupeTTL() != 4*time.Minute || GetTerminalSessionRateMax() != 300 {
		t.Fatal("configured windows are not used")
	}
	if GetTerminalSizeCap() != 64<<10 || GetTerminalUnzipCap() != 512<<10 || GetRiskAnomalyStreak() != 7 || GetRiskSrcGateFactor() != 10 {
		t.Fatal("configured caps are not used")
	}

	ConfigData.TerminalProtocol = TerminalProtocolConfig{TimeWindowSeconds: 10, DedupeTTLSeconds: 30, SizeCapBytes: 100, UnzipCapBytes: 128 << 20}
	ConfigData.Risk = RiskConfig{AnomalyStreak: 0, SrcGateFactor: -1}
	if GetTerminalTimeWindow() != 5*time.Minute || GetTerminalDedupeTTL() != 10*time.Minute {
		t.Fatal("out-of-bounds windows do not fall back")
	}
	if GetTerminalSizeCap() != 256<<10 || GetTerminalUnzipCap() != 1<<20 {
		t.Fatal("out-of-bounds caps do not fall back")
	}
	if GetRiskAnomalyStreak() != 5 || GetRiskSrcGateFactor() != 4 {
		t.Fatal("a threshold of zero or less does not fall back; zero would accuse on the first failure")
	}
}

func TestCheckTerminalProtocol(t *testing.T) {
	preserveConfigGlobals(t)
	ConfigData = DefaultConfig()
	if warning, err := CheckTerminalProtocol(); warning != "" || err != nil {
		t.Fatalf("defaults: warning %q, err %v", warning, err)
	}

	ConfigData.TerminalProtocol.SessionPerMinute = 700
	if _, err := CheckTerminalProtocol(); err == nil || !strings.Contains(err.Error(), "session_per_minute_max") {
		t.Fatalf("a global session rate above the line cap must stop the start, got %v", err)
	}

	ConfigData = DefaultConfig()
	ConfigData.TerminalProtocol.DedupeTTLSeconds = 200
	if _, err := CheckTerminalProtocol(); err == nil {
		t.Fatal("replay entries shorter than the time window must stop the start")
	}
	ConfigData.TerminalProtocol.DedupeTTLSeconds = 450
	if warning, err := CheckTerminalProtocol(); err != nil || !strings.Contains(warning, "two time windows") {
		t.Fatalf("entries shorter than two windows: warning %q, err %v", warning, err)
	}
}

func TestRiskEnforcementGettersFallBackOutsideTheirBounds(t *testing.T) {
	preserveConfigGlobals(t)
	ConfigData = nil
	if GetRiskThrottleFactor() != 0.5 || GetRiskSignalRetention() != 90*24*time.Hour {
		t.Fatal("defaults without a configuration")
	}
	for action, want := range map[string]time.Duration{"notify": 24 * time.Hour, "throttle": 6 * time.Hour, "restrict_device": 24 * time.Hour, "drop": 6 * time.Hour, "revoke": 0, "hold": 0} {
		if got := GetRiskEnforceTTL(action); got != want {
			t.Fatalf("%s runs %s by default, want %s", action, got, want)
		}
	}

	ConfigData = DefaultConfig()
	ConfigData.Risk = RiskConfig{ThrottleFactor: 0.25, NotifyHours: 2, ThrottleHours: 3, RestrictHours: 4, DropHours: 5, SignalRetentionDays: 30}
	if GetRiskThrottleFactor() != 0.25 || GetRiskSignalRetention() != 30*24*time.Hour {
		t.Fatal("configured factor and retention are not used")
	}
	if GetRiskEnforceTTL("notify") != 2*time.Hour || GetRiskEnforceTTL("throttle") != 3*time.Hour ||
		GetRiskEnforceTTL("restrict_device") != 4*time.Hour || GetRiskEnforceTTL("drop") != 5*time.Hour {
		t.Fatal("configured hours are not used")
	}

	ConfigData.Risk = RiskConfig{ThrottleFactor: 1.5, RestrictHours: -1, SignalRetentionDays: -3}
	if GetRiskThrottleFactor() != 0.5 || GetRiskEnforceTTL("restrict_device") != 24*time.Hour || GetRiskSignalRetention() != 90*24*time.Hour {
		t.Fatal("out-of-bounds values do not fall back")
	}
	ConfigData.Risk.ThrottleFactor = 0
	if GetRiskThrottleFactor() != 0.5 {
		t.Fatal("a factor of zero would stop the session; it must fall back")
	}
}

func TestCheckTerminalProtocolRefusesShortSignalRetention(t *testing.T) {
	preserveConfigGlobals(t)
	ConfigData = DefaultConfig()
	ConfigData.Risk.SignalRetentionDays = 6
	if _, err := CheckTerminalProtocol(); err == nil || !strings.Contains(err.Error(), "signal_retention_days") {
		t.Fatalf("signals kept shorter than the prior-offence window must stop the start, got %v", err)
	}
	ConfigData.Risk.SignalRetentionDays = 7
	if _, err := CheckTerminalProtocol(); err != nil {
		t.Fatalf("seven days is enough, got %v", err)
	}
}

func TestOpIDTTLFallsBackOutsideItsBounds(t *testing.T) {
	preserveConfigGlobals(t)
	ConfigData = nil
	if GetTerminalOpIDTTL() != 24*time.Hour {
		t.Fatal("default without a configuration")
	}
	ConfigData = DefaultConfig()
	ConfigData.TerminalProtocol.OpIDTTLHours = 6
	if GetTerminalOpIDTTL() != 6*time.Hour {
		t.Fatal("configured retention is not used")
	}
	for _, invalid := range []int{0, -1, 721} {
		ConfigData.TerminalProtocol.OpIDTTLHours = invalid
		if GetTerminalOpIDTTL() != 24*time.Hour {
			t.Fatalf("retention %d does not fall back", invalid)
		}
	}
}
