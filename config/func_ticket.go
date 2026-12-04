package config

import "time"

// FuncTicketConfig sets how long the temporary vendor credentials of cloud functions live and how
// early a cached one is traded for a new one (FuncTicketTTL).
type FuncTicketConfig struct {
	// TTLSeconds is the life of a credential; Aliyun takes 900 to 3600.
	TTLSeconds int `yaml:"ttl_seconds"`
	// RenewBeforeSeconds is how much life a cached credential must have left to be handed out.
	RenewBeforeSeconds int `yaml:"renew_before_seconds"`
	// MaxFunctions is how many functions one line may hold.
	MaxFunctions int `yaml:"max_functions"`
}

// Cloud function defaults and bounds. A configured value outside its bounds uses the default.
const (
	DefaultFuncTicketTTLSeconds         = 900
	DefaultFuncTicketRenewBeforeSeconds = 300
	DefaultFuncMaxFunctions             = 100
)

func funcTicket() FuncTicketConfig {
	cfg := Current()
	if cfg == nil {
		return FuncTicketConfig{}
	}
	return cfg.FuncTicket
}

// GetFuncTicketTTL returns the life of a temporary vendor credential.
func GetFuncTicketTTL() time.Duration {
	return time.Duration(boundedInt(funcTicket().TTLSeconds, DefaultFuncTicketTTLSeconds, 900, 3600)) * time.Second
}

// GetFuncTicketRenewBefore returns how much life a cached credential must have left; it stays
// below the life itself.
func GetFuncTicketRenewBefore() time.Duration {
	ttl := int(GetFuncTicketTTL() / time.Second)
	return time.Duration(boundedInt(funcTicket().RenewBeforeSeconds, DefaultFuncTicketRenewBeforeSeconds, 60, ttl-60)) * time.Second
}

// GetFuncMaxFunctions returns how many cloud functions one line may hold.
func GetFuncMaxFunctions() int {
	return boundedInt(funcTicket().MaxFunctions, DefaultFuncMaxFunctions, 1, 1000)
}
