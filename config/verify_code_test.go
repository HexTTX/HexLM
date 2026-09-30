package config

import "testing"

func TestVerifyCodeDailyCapFallsBackToItsDefault(t *testing.T) {
	previous := ConfigData
	t.Cleanup(func() { ConfigData = previous })

	ConfigData = nil
	if GetVerifyCodeDailyCap() != 5 {
		t.Fatal("the daily cap default is wrong")
	}
	ConfigData = DefaultConfig()
	if GetVerifyCodeDailyCap() != 5 {
		t.Fatal("the default configuration does not carry the daily cap")
	}
	ConfigData.VerifyCode = VerifyCodeConfig{DailyCap: 8}
	if GetVerifyCodeDailyCap() != 8 {
		t.Fatal("a configured daily cap is ignored")
	}
	// Zero or past the bound falls back rather than turning the guard off.
	for _, cap := range []int{0, -1, 101} {
		ConfigData.VerifyCode = VerifyCodeConfig{DailyCap: cap}
		if GetVerifyCodeDailyCap() != 5 {
			t.Fatalf("daily cap %d does not fall back", cap)
		}
	}
}
