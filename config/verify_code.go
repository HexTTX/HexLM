package config

// VerifyCodeConfig holds the daily cap of sign-up and recovery codes.
type VerifyCodeConfig struct {
	// DailyCap is how many code requests one contact may make under one owner in a business day,
	// whether or not the contact is registered.
	DailyCap int `yaml:"daily_cap"`
}

// Verification code defaults and bounds. A configured value outside its bounds uses the default.
const (
	DefaultVerifyCodeDailyCap = 5
	maxVerifyCodeDailyCap     = 100
)

func verifyCode() VerifyCodeConfig {
	cfg := Current()
	if cfg == nil {
		return VerifyCodeConfig{}
	}
	return cfg.VerifyCode
}

// GetVerifyCodeDailyCap returns how many code requests one contact may make in a business day.
func GetVerifyCodeDailyCap() int {
	return boundedInt(verifyCode().DailyCap, DefaultVerifyCodeDailyCap, 1, maxVerifyCodeDailyCap)
}
