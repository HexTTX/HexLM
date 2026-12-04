package config

import "time"

// LogLifecycleConfig holds how long the logs of the enterprise trails are kept.
type LogLifecycleConfig struct {
	// SeatLogDays is how long a seat log row is kept, counted from the last decision it stands
	// for. 0 or less uses the default.
	SeatLogDays int `yaml:"seat_log_days"`
}

// Seat log retention bounds, in days.
const (
	DefaultSeatLogDays = 180
	maxSeatLogDays     = 3650
)

// GetSeatLogRetention returns how long seat log rows are kept.
func GetSeatLogRetention() time.Duration {
	cfg := Current()
	days := DefaultSeatLogDays
	if cfg != nil {
		days = boundedInt(cfg.LogLifecycle.SeatLogDays, DefaultSeatLogDays, 1, maxSeatLogDays)
	}
	return time.Duration(days) * 24 * time.Hour
}
