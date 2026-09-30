package config

import (
	"testing"
	"time"
)

func TestReachSettingsFallBackToTheirDefaults(t *testing.T) {
	previous := ConfigData
	t.Cleanup(func() { ConfigData = previous })

	ConfigData = nil
	if GetReachPromoPerDay() != 1 || GetReachQuietSpan() != 7*24*time.Hour ||
		GetReachExpiryLead() != 72*time.Hour || GetReachFreezeLead() != 24*time.Hour {
		t.Fatal("reach defaults are wrong")
	}
	if GetPushMaxChars() != 500 || GetPushMaxPending() != 20 ||
		GetPushManualTTL() != 30*24*time.Hour || GetPushRetention() != 30*24*time.Hour {
		t.Fatal("push message defaults are wrong")
	}

	ConfigData = DefaultConfig()
	ConfigData.Reach = ReachConfig{PromoPerDay: 3, QuietDays: 2, ExpiryLeadHours: 48, FreezeLeadHours: 12}
	ConfigData.PushMessage = PushMessageConfig{MaxChars: 200, MaxPending: 5, ManualTTLDays: 7, RetentionDays: 90}
	if GetReachPromoPerDay() != 3 || GetReachQuietSpan() != 2*24*time.Hour ||
		GetReachExpiryLead() != 48*time.Hour || GetReachFreezeLead() != 12*time.Hour {
		t.Fatal("configured reach settings are ignored")
	}
	if GetPushMaxChars() != 200 || GetPushMaxPending() != 5 ||
		GetPushManualTTL() != 7*24*time.Hour || GetPushRetention() != 90*24*time.Hour {
		t.Fatal("configured push message settings are ignored")
	}

	// Out of bounds falls back rather than turning a guard off.
	ConfigData.Reach = ReachConfig{PromoPerDay: 0, QuietDays: -1, ExpiryLeadHours: 100000}
	ConfigData.PushMessage = PushMessageConfig{MaxChars: 0, MaxPending: 5000}
	if GetReachPromoPerDay() != 1 || GetReachQuietSpan() != 7*24*time.Hour || GetReachExpiryLead() != 72*time.Hour ||
		GetPushMaxChars() != 500 || GetPushMaxPending() != 20 {
		t.Fatal("out-of-bounds settings do not fall back")
	}
}
