package config

import "time"

// EventDeliveryConfig sets how the outbound events of a line reach its owner's endpoint: how
// often a failed event is tried, how long one try may take, how many events may wait, when an
// endpoint that keeps failing is paused, and how long delivered and dead events are kept.
type EventDeliveryConfig struct {
	// RetryMax is how many times one event is tried, the first try included.
	RetryMax int `yaml:"retry_max"`
	// TimeoutSeconds bounds one try.
	TimeoutSeconds int `yaml:"timeout_seconds"`
	// QueueCap is how many events of one line may wait; past it the oldest waiting one is dropped.
	QueueCap int `yaml:"queue_cap"`
	// BreakerFailures is how many failures in a row pause an endpoint.
	BreakerFailures int `yaml:"breaker_failures"`
	// BreakerProbeSeconds is how long a paused endpoint waits before one event probes it.
	BreakerProbeSeconds int `yaml:"breaker_probe_seconds"`
	// DoneKeepDays and DeadKeepDays are how long delivered and dead events are kept.
	DoneKeepDays int `yaml:"done_keep_days"`
	DeadKeepDays int `yaml:"dead_keep_days"`
}

// Event delivery defaults (PR RetryMax, WebhookQueueCap, BreakerNM). A value outside its bounds
// uses the default.
const (
	DefaultEventRetryMax            = 8
	DefaultEventTimeoutSeconds      = 10
	DefaultEventQueueCap            = 10_000
	DefaultEventBreakerFailures     = 10
	DefaultEventBreakerProbeSeconds = 300
	DefaultEventDoneKeepDays        = 7
	DefaultEventDeadKeepDays        = 30
)

// EventDelivery is the event delivery setting in effect.
type EventDelivery struct {
	RetryMax        int
	Timeout         time.Duration
	QueueCap        int
	BreakerFailures int
	BreakerProbe    time.Duration
	DoneKeep        time.Duration
	DeadKeep        time.Duration
}

// GetEventDelivery returns the event delivery setting in effect.
func GetEventDelivery() EventDelivery {
	cfg := Current()
	var c EventDeliveryConfig
	if cfg != nil {
		c = cfg.EventDelivery
	}
	day := 24 * time.Hour
	return EventDelivery{
		RetryMax:        boundedInt(c.RetryMax, DefaultEventRetryMax, 1, 20),
		Timeout:         time.Duration(boundedInt(c.TimeoutSeconds, DefaultEventTimeoutSeconds, 1, 60)) * time.Second,
		QueueCap:        boundedInt(c.QueueCap, DefaultEventQueueCap, 100, 1_000_000),
		BreakerFailures: boundedInt(c.BreakerFailures, DefaultEventBreakerFailures, 1, 1000),
		BreakerProbe:    time.Duration(boundedInt(c.BreakerProbeSeconds, DefaultEventBreakerProbeSeconds, 10, 86_400)) * time.Second,
		DoneKeep:        time.Duration(boundedInt(c.DoneKeepDays, DefaultEventDoneKeepDays, 1, 365)) * day,
		DeadKeep:        time.Duration(boundedInt(c.DeadKeepDays, DefaultEventDeadKeepDays, 1, 365)) * day,
	}
}
