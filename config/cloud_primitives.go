package config

import (
	"fmt"
	"time"
)

// CloudVarConfig bounds cloud variables. Line keys are written by the owner in the console;
// user keys by the identity itself from its terminal.
type CloudVarConfig struct {
	// MaxUserKeys is how many user keys one identity may hold.
	MaxUserKeys int `yaml:"max_user_keys"`
	// MaxUserValueBytes is the largest value of a user key, in bytes.
	MaxUserValueBytes int `yaml:"max_user_value_bytes"`
	// MaxLineKeys is how many line keys one line may hold.
	MaxLineKeys int `yaml:"max_line_keys"`
	// MaxLineValueBytes is the largest value of a line key, in bytes.
	MaxLineValueBytes int `yaml:"max_line_value_bytes"`
	// MaxKeyChars is the longest key name, in characters.
	MaxKeyChars int `yaml:"max_key_chars"`
	// MaxFetchKeys is how many keys one fetch may name.
	MaxFetchKeys int `yaml:"max_fetch_keys"`
}

// LinkHostConfig bounds hosted direct links.
type LinkHostConfig struct {
	// MaxEntries is how many links one line may hold.
	MaxEntries int `yaml:"max_entries"`
	// MaxURLChars is the longest link, in characters.
	MaxURLChars int `yaml:"max_url_chars"`
}

// CredHostConfig bounds the credential vault of one identity.
type CredHostConfig struct {
	// MaxEntries is how many entries one identity may hold.
	MaxEntries int `yaml:"max_entries"`
	// MaxFields is how many fields one entry may hold.
	MaxFields int `yaml:"max_fields"`
	// MaxNameChars is the longest key or field name, in characters.
	MaxNameChars int `yaml:"max_name_chars"`
	// MaxEntryBytes is the largest entry, counting field names and values in plaintext bytes.
	MaxEntryBytes int `yaml:"max_entry_bytes"`
}

// TelemetryConfig bounds what one telemetry batch may carry and how long events are kept.
type TelemetryConfig struct {
	// MaxBatch is how many events one batch may carry; the rest of a longer batch is dropped.
	MaxBatch int `yaml:"max_batch"`
	// MaxNameChars is the longest event type, feature code or extra field name, in characters.
	MaxNameChars int `yaml:"max_name_chars"`
	// MaxValueChars is the longest extra field value, in characters.
	MaxValueChars int `yaml:"max_value_chars"`
	// MaxExtraFields is how many extra fields one event may carry.
	MaxExtraFields int `yaml:"max_extra_fields"`
	// MaxEventTypes is how many event types one line may have used in the last 30 days.
	MaxEventTypes int `yaml:"max_event_types"`
	// RetentionDays is how long an event is kept after it was taken in. 0 or less uses the
	// default; anything from 1 to 6 is refused at start.
	RetentionDays int `yaml:"retention_days"`
}

// Cloud primitive defaults and bounds. A configured value outside its bounds uses the default.
const (
	DefaultCloudVarMaxUserKeys        = 50
	DefaultCloudVarMaxUserValueBytes  = 4 << 10
	DefaultCloudVarMaxLineKeys        = 200
	DefaultCloudVarMaxLineValueBytes  = 16 << 10
	DefaultCloudVarMaxKeyChars        = 64
	DefaultCloudVarMaxFetchKeys       = 50
	DefaultLinkHostMaxEntries         = 200
	DefaultLinkHostMaxURLChars        = 2048
	DefaultCredHostMaxEntries         = 20
	DefaultCredHostMaxFields          = 16
	DefaultCredHostMaxNameChars       = 64
	DefaultCredHostMaxEntryBytes      = 4 << 10
	DefaultTelemetryMaxBatch          = 100
	DefaultTelemetryMaxNameChars      = 64
	DefaultTelemetryMaxValueChars     = 256
	DefaultTelemetryMaxExtraFields    = 20
	DefaultTelemetryMaxEventTypes     = 200
	DefaultTelemetryRetentionDays     = 90
	MinTelemetryRetentionDays         = 7
	maxTelemetryRetentionDays         = 3650
	maxCloudPrimitiveNameChars        = 256
	maxCloudPrimitiveValueBytes       = 1 << 20
	maxCloudPrimitiveEntriesPerOwner  = 100_000
	maxTelemetryBatchOrEventTypeCount = 10_000
)

func cloudVar() CloudVarConfig {
	cfg := Current()
	if cfg == nil {
		return CloudVarConfig{}
	}
	return cfg.CloudVar
}

func linkHost() LinkHostConfig {
	cfg := Current()
	if cfg == nil {
		return LinkHostConfig{}
	}
	return cfg.LinkHost
}

func credHost() CredHostConfig {
	cfg := Current()
	if cfg == nil {
		return CredHostConfig{}
	}
	return cfg.CredHost
}

func telemetry() TelemetryConfig {
	cfg := Current()
	if cfg == nil {
		return TelemetryConfig{}
	}
	return cfg.Telemetry
}

// CloudVarLimits are the bounds of cloud variables in effect.
type CloudVarLimits struct {
	MaxUserKeys, MaxUserValueBytes, MaxLineKeys, MaxLineValueBytes, MaxKeyChars, MaxFetchKeys int
}

// GetCloudVarLimits returns the bounds of cloud variables.
func GetCloudVarLimits() CloudVarLimits {
	c := cloudVar()
	return CloudVarLimits{
		MaxUserKeys:       boundedInt(c.MaxUserKeys, DefaultCloudVarMaxUserKeys, 1, maxCloudPrimitiveEntriesPerOwner),
		MaxUserValueBytes: boundedInt(c.MaxUserValueBytes, DefaultCloudVarMaxUserValueBytes, 1, maxCloudPrimitiveValueBytes),
		MaxLineKeys:       boundedInt(c.MaxLineKeys, DefaultCloudVarMaxLineKeys, 1, maxCloudPrimitiveEntriesPerOwner),
		MaxLineValueBytes: boundedInt(c.MaxLineValueBytes, DefaultCloudVarMaxLineValueBytes, 1, maxCloudPrimitiveValueBytes),
		MaxKeyChars:       boundedInt(c.MaxKeyChars, DefaultCloudVarMaxKeyChars, 1, maxCloudPrimitiveNameChars),
		MaxFetchKeys:      boundedInt(c.MaxFetchKeys, DefaultCloudVarMaxFetchKeys, 1, maxCloudPrimitiveEntriesPerOwner),
	}
}

// LinkHostLimits are the bounds of hosted links in effect.
type LinkHostLimits struct {
	MaxEntries, MaxURLChars int
}

// GetLinkHostLimits returns the bounds of hosted links.
func GetLinkHostLimits() LinkHostLimits {
	c := linkHost()
	return LinkHostLimits{
		MaxEntries:  boundedInt(c.MaxEntries, DefaultLinkHostMaxEntries, 1, maxCloudPrimitiveEntriesPerOwner),
		MaxURLChars: boundedInt(c.MaxURLChars, DefaultLinkHostMaxURLChars, 16, 1<<16),
	}
}

// CredHostLimits are the bounds of the credential vault in effect.
type CredHostLimits struct {
	MaxEntries, MaxFields, MaxNameChars, MaxEntryBytes int
}

// GetCredHostLimits returns the bounds of the credential vault.
func GetCredHostLimits() CredHostLimits {
	c := credHost()
	return CredHostLimits{
		MaxEntries:    boundedInt(c.MaxEntries, DefaultCredHostMaxEntries, 1, maxCloudPrimitiveEntriesPerOwner),
		MaxFields:     boundedInt(c.MaxFields, DefaultCredHostMaxFields, 1, 1024),
		MaxNameChars:  boundedInt(c.MaxNameChars, DefaultCredHostMaxNameChars, 1, maxCloudPrimitiveNameChars),
		MaxEntryBytes: boundedInt(c.MaxEntryBytes, DefaultCredHostMaxEntryBytes, 1, maxCloudPrimitiveValueBytes),
	}
}

// TelemetryLimits are the intake bounds of telemetry in effect.
type TelemetryLimits struct {
	MaxBatch, MaxNameChars, MaxValueChars, MaxExtraFields, MaxEventTypes int
}

// GetTelemetryLimits returns the intake bounds of telemetry.
func GetTelemetryLimits() TelemetryLimits {
	c := telemetry()
	return TelemetryLimits{
		MaxBatch:       boundedInt(c.MaxBatch, DefaultTelemetryMaxBatch, 1, maxTelemetryBatchOrEventTypeCount),
		MaxNameChars:   boundedInt(c.MaxNameChars, DefaultTelemetryMaxNameChars, 1, maxCloudPrimitiveNameChars),
		MaxValueChars:  boundedInt(c.MaxValueChars, DefaultTelemetryMaxValueChars, 1, 1<<16),
		MaxExtraFields: boundedInt(c.MaxExtraFields, DefaultTelemetryMaxExtraFields, 1, 1024),
		MaxEventTypes:  boundedInt(c.MaxEventTypes, DefaultTelemetryMaxEventTypes, 1, maxTelemetryBatchOrEventTypeCount),
	}
}

// GetTelemetryRetention returns how long telemetry events are kept.
func GetTelemetryRetention() time.Duration {
	days := telemetry().RetentionDays
	if days <= 0 || days > maxTelemetryRetentionDays {
		days = DefaultTelemetryRetentionDays
	}
	if days < MinTelemetryRetentionDays {
		days = MinTelemetryRetentionDays
	}
	return time.Duration(days) * 24 * time.Hour
}

// CheckCloudPrimitives refuses telemetry kept for less than a week. Such a setting is taken as a
// mistake rather than silently raised: the owner would read the trends as terminals going quiet.
func CheckCloudPrimitives() error {
	if days := telemetry().RetentionDays; days > 0 && days < MinTelemetryRetentionDays {
		return fmt.Errorf("telemetry.retention_days (%d) must not be shorter than %d days", days, MinTelemetryRetentionDays)
	}
	return nil
}
