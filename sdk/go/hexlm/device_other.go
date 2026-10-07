//go:build !windows && !linux && !darwin

package hexlm

// machineID has no source on this platform; the SDK falls back to a kept random identifier.
func machineID() string { return "" }
