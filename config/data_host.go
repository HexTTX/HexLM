package config

import "time"

// DataHostConfig bounds hosted files (DataHostCap) and says where they are kept. The owner of a
// line sets a quota per person at most MaxUserBytes; the rest is the platform's.
type DataHostConfig struct {
	// Root is the directory the files are kept under, relative to the configuration directory.
	Root string `yaml:"root"`
	// MaxFileBytes is the largest single file.
	MaxFileBytes int `yaml:"max_file_bytes"`
	// MaxUserBytes is the most one person may keep, and the highest quota an owner can set.
	MaxUserBytes int `yaml:"max_user_bytes"`
	// MaxUserObjects is how many files one person may keep.
	MaxUserObjects int `yaml:"max_user_objects"`
	// MaxLineBytes is what all the people of one line may keep together.
	MaxLineBytes int `yaml:"max_line_bytes"`
}

// PresignConfig sets the life of the signed transfer addresses (PresignTTL), how many transfers
// one instance runs at a time (XferCap), and the per-transfer I/O deadline.
type PresignConfig struct {
	TTLSeconds             int `yaml:"ttl_seconds"`
	MaxTransfers           int `yaml:"max_transfers"`
	TransferTimeoutSeconds int `yaml:"transfer_timeout_seconds"`
}

// Data hosting defaults and bounds. A configured value outside its bounds uses the default.
const (
	DefaultDataHostRoot                  = "uploads/data-host"
	DefaultDataHostMaxFileBytes          = 10 << 20
	DefaultDataHostMaxUserBytes          = 50 << 20
	DefaultDataHostMaxUserObjects        = 100
	DefaultDataHostMaxLineBytes          = 2 << 30
	DefaultPresignTTLSeconds             = 600
	DefaultPresignMaxTransfers           = 16
	DefaultPresignTransferTimeoutSeconds = 60
	maxDataHostFileBytes                 = 10 << 20
)

func dataHost() DataHostConfig {
	cfg := Current()
	if cfg == nil {
		return DataHostConfig{}
	}
	return cfg.DataHost
}

func presign() PresignConfig {
	cfg := Current()
	if cfg == nil {
		return PresignConfig{}
	}
	return cfg.Presign
}

// DataHostLimits are the platform's bounds on hosted files.
type DataHostLimits struct {
	MaxFileBytes   int64
	MaxUserBytes   int64
	MaxUserObjects int
	MaxLineBytes   int64
}

// GetDataHostLimits returns the platform's bounds on hosted files. A file never exceeds what a
// person may keep, nor the 10 MiB the router lets any request body carry.
func GetDataHostLimits() DataHostLimits {
	c := dataHost()
	user := boundedInt(c.MaxUserBytes, DefaultDataHostMaxUserBytes, 1<<20, 1<<40)
	maxFileCap := min(user, maxDataHostFileBytes)
	defaultFile := min(DefaultDataHostMaxFileBytes, maxFileCap)
	defaultLine := max(DefaultDataHostMaxLineBytes, user)
	return DataHostLimits{
		MaxFileBytes:   int64(boundedInt(c.MaxFileBytes, defaultFile, 1<<10, maxFileCap)),
		MaxUserBytes:   int64(user),
		MaxUserObjects: boundedInt(c.MaxUserObjects, DefaultDataHostMaxUserObjects, 1, 100_000),
		MaxLineBytes:   int64(boundedInt(c.MaxLineBytes, defaultLine, user, 1<<50)),
	}
}

// GetDataHostRoot returns the directory hosted files are kept under.
func GetDataHostRoot() string {
	root := dataHost().Root
	if root == "" {
		root = DefaultDataHostRoot
	}
	return ResolvePath(root)
}

// GetPresignTTL returns how long a signed transfer address works.
func GetPresignTTL() time.Duration {
	return time.Duration(boundedInt(presign().TTLSeconds, DefaultPresignTTLSeconds, 60, 3600)) * time.Second
}

// GetPresignMaxTransfers returns how many transfers one instance runs at a time.
func GetPresignMaxTransfers() int {
	return boundedInt(presign().MaxTransfers, DefaultPresignMaxTransfers, 1, 64)
}

// GetPresignTransferTimeout returns the read/write deadline applied to a single transfer request
// so slow or stalled clients cannot hold transfer slots indefinitely.
func GetPresignTransferTimeout() time.Duration {
	return time.Duration(boundedInt(presign().TransferTimeoutSeconds, DefaultPresignTransferTimeoutSeconds, 5, 600)) * time.Second
}
