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