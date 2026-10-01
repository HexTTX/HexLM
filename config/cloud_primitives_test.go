package config

import (
	"strings"
	"testing"
	"time"
)

func TestCloudPrimitiveLimitsFallBackToTheirDefaults(t *testing.T) {
	previous := ConfigData
	t.Cleanup(func() { ConfigData = previous })

	ConfigData = &Config{}
	if got := GetCloudVarLimits(); got.MaxUserKeys != DefaultCloudVarMaxUserKeys || got.MaxLineValueBytes != DefaultCloudVarMaxLineValueBytes || got.MaxFetchKeys != DefaultCloudVarMaxFetchKeys {
		t.Fatalf("unset cloud variable limits = %+v", got)
	}
	if got := GetTelemetryLimits(); got.MaxExtraFields != DefaultTelemetryMaxExtraFields || got.MaxEventTypes != DefaultTelemetryMaxEventTypes {
		t.Fatalf("unset telemetry limits = %+v", got)
	}
	if got := GetTelemetryRetention(); got != DefaultTelemetryRetentionDays*24*time.Hour {
		t.Fatalf("unset telemetry retention = %s", got)
	}

	ConfigData = &Config{CredHost: CredHostConfig{MaxEntries: -1, MaxFields: 3}, LinkHost: LinkHostConfig{MaxURLChars: 4}}
	if got := GetCredHostLimits(); got.MaxEntries != DefaultCredHostMaxEntries || got.MaxFields != 3 {
		t.Fatalf("cred host limits = %+v", got)
	}
	if got := GetLinkHostLimits(); got.MaxURLChars != DefaultLinkHostMaxURLChars {
		t.Fatalf("a link shorter than any URL falls back to the default, got %+v", got)
	}
}

func TestTelemetryKeptForLessThanAWeekStopsTheStart(t *testing.T) {
	previous := ConfigData
	t.Cleanup(func() { ConfigData = previous })

	for days, refused := range map[int]bool{0: false, 6: true, 7: false, 365: false} {
		ConfigData = &Config{Telemetry: TelemetryConfig{RetentionDays: days}}
		err := CheckCloudPrimitives()
		if refused != (err != nil) {
			t.Fatalf("retention %d days: err = %v", days, err)
		}
		if err != nil && !strings.Contains(err.Error(), "telemetry.retention_days") {
			t.Fatalf("the refusal names the key, got %v", err)
		}
	}
}
