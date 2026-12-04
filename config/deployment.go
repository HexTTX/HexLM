package config

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"time"
)

// DeploymentConfig says whether this server runs alone or beside others, and how the circuit
// breaker in front of Redis behaves (BreakerNM, CircuitBreak).
type DeploymentConfig struct {
	// Shape is "single" or "multi". Without Redis the server is single whatever this says; with
	// Redis it defaults to multi, where losing Redis never falls back to memory.
	Shape string `yaml:"shape"`
	// BreakerThreshold is how many failed Redis calls in a row open the breaker (N).
	BreakerThreshold int `yaml:"breaker_threshold"`
	// BreakerWaitSeconds is how long a single server waits for Redis before it switches to memory (W).
	BreakerWaitSeconds int `yaml:"breaker_wait_seconds"`
	// BreakerProbeSeconds is how often an open breaker tries Redis again (M).
	BreakerProbeSeconds int `yaml:"breaker_probe_seconds"`
}

// Deployment shapes.
const (
	ShapeSingle = "single"
	ShapeMulti  = "multi"
)

// Breaker defaults. A value that is not positive uses the default.
const (
	DefaultBreakerThreshold    = 5
	DefaultBreakerWaitSeconds  = 30
	DefaultBreakerProbeSeconds = 5
)

// ErrShapeNeedsRedis is a multi-instance deployment configured without Redis.
var ErrShapeNeedsRedis = errors.New("deployment.shape is multi but Redis is not enabled")

func deployment() DeploymentConfig {
	cfg := Current()
	if cfg == nil {
		return DeploymentConfig{}
	}
	return cfg.Deployment
}

// GetDeploymentShape returns the shape the server runs in: single without Redis, otherwise what
// the operator wrote, multi when they wrote nothing.
func GetDeploymentShape() string {
	if !IsRedisEnabled() {
		return ShapeSingle
	}
	if strings.EqualFold(strings.TrimSpace(deployment().Shape), ShapeSingle) {
		return ShapeSingle
	}
	return ShapeMulti
}

// CheckDeploymentShape refuses a configuration that names multi without Redis to share state in.
func CheckDeploymentShape() error {
	if strings.EqualFold(strings.TrimSpace(deployment().Shape), ShapeMulti) && !IsRedisEnabled() {
		return ErrShapeNeedsRedis
	}
	return nil
}

// GetBreakerThreshold returns N.
func GetBreakerThreshold() int {
	return boundedInt(deployment().BreakerThreshold, DefaultBreakerThreshold, 1, 1000)
}

// GetBreakerWait returns W.
func GetBreakerWait() time.Duration {
	return time.Duration(boundedInt(deployment().BreakerWaitSeconds, DefaultBreakerWaitSeconds, 1, 3600)) * time.Second
}

// GetBreakerProbe returns M.
func GetBreakerProbe() time.Duration {
	return time.Duration(boundedInt(deployment().BreakerProbeSeconds, DefaultBreakerProbeSeconds, 1, 600)) * time.Second
}

// GetInstanceID names this server among its peers: HEXLM_INSTANCE_ID, or host name and process.
func GetInstanceID() string {
	if id := strings.TrimSpace(os.Getenv("HEXLM_INSTANCE_ID")); id != "" {
		return id
	}
	host, err := os.Hostname()
	if err != nil || host == "" {
		host = "unknown"
	}
	return host + ":" + strconv.Itoa(os.Getpid())
}
