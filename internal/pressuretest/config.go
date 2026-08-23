/******************************************************************************
 *  File: internal/pressuretest/config.go
 *  Description: Load test harness for configuration, providing Mode and related types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-17
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package pressuretest

import (
	"crypto/subtle"
	"encoding/hex"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultRunTTL = 3 * time.Hour
	minRunTTL     = 15 * time.Minute
	maxRunTTL     = 3 * time.Hour
	minRate       = 1
	maxRate       = 500
	maxBurst      = 1000
)

// Mode identifies the selected isolated pressure-test behavior.
type Mode string

const (
	ModeNone       Mode = ""
	ModeCapacity   Mode = "capacity"
	ModeProtection Mode = "protection"
)

// Config contains a validated, fail-closed pressure-test override.
type Config struct {
	Mode               Mode
	Enabled            bool
	DiagnosticsEnabled bool
	DiagnosticsToken   string
	AllowedIP          netip.Addr
	Rate               int
	Burst              int
	TTL                time.Duration
	RunID              string
}

// LoadConfig reads the pressure-test environment contract. Invalid or partial
// configuration leaves Enabled false so callers retain their ordinary limits.
func LoadConfig() Config {
	config := Config{TTL: defaultRunTTL}
	if !strings.EqualFold(strings.TrimSpace(os.Getenv("APP_ENV")), "pressure_test") {
		return config
	}

	switch Mode(strings.ToLower(strings.TrimSpace(os.Getenv("PRESSURE_TEST_MODE")))) {
	case ModeCapacity:
		config.Mode = ModeCapacity
	case ModeProtection:
		config.Mode = ModeProtection
	default:
		return config
	}
	runID, ok := parseRunID(os.Getenv("PRESSURE_TEST_RUN_ID"))
	if !ok {
		return config
	}
	config.RunID = runID
	if config.Mode == ModeProtection {
		return config
	}

	if !strings.EqualFold(strings.TrimSpace(os.Getenv("PRESSURE_TEST_ENABLED")), "true") {
		return config
	}

	allowedIP, ok := parseSingleAddress(os.Getenv("PRESSURE_TEST_ALLOWED_IPS"))
	if !ok {
		return config
	}

	runTTL, ok := parseTTL(os.Getenv("PRESSURE_TEST_RUN_TTL_SECONDS"))
	if !ok {
		return config
	}

	rate, ok := parseBoundedInt(os.Getenv("PRESSURE_TEST_CLIENT_RATE"), minRate, maxRate)
	if !ok {
		return config
	}

	burstUpperBound := min(rate*4, maxBurst)
	burst, ok := parseBoundedInt(os.Getenv("PRESSURE_TEST_CLIENT_BURST"), rate, burstUpperBound)
	if !ok {
		return config
	}

	config.Enabled = true
	config.AllowedIP = allowedIP
	config.Rate = rate
	config.Burst = burst
	config.TTL = runTTL
	if token, valid := parseDiagnosticsToken(os.Getenv("PRESSURE_TEST_DIAGNOSTIC_TOKEN")); valid {
		config.DiagnosticsEnabled = true
		config.DiagnosticsToken = token
	}
	return config
}

// MatchesPreflightRunID verifies the current run identifier without exposing a
// reusable diagnostic switch outside a fully enabled pressure-test run.
func (config Config) MatchesPreflightRunID(value string) bool {
	if config.RunID == "" || value == "" || len(config.RunID) != len(value) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(config.RunID), []byte(value)) == 1
}

// RateLimitFor returns the pressure-test limit only for the single discovered
// runner address. Every other request preserves its endpoint's default limit.
func (config Config) RateLimitFor(sourceIP string, defaultRate time.Duration, defaultBurst int) (time.Duration, int) {
	if !config.Enabled {
		return defaultRate, defaultBurst
	}

	parsedSource, err := netip.ParseAddr(strings.TrimSpace(sourceIP))
	if err == nil {
		parsedSource = parsedSource.Unmap()
	}
	if err != nil || parsedSource != config.AllowedIP {
		return defaultRate, defaultBurst
	}
	return time.Second / time.Duration(config.Rate), config.Burst
}

func parseSingleAddress(value string) (netip.Addr, bool) {
	parts := strings.Split(value, ",")
	if len(parts) != 1 {
		return netip.Addr{}, false
	}
	address, err := netip.ParseAddr(strings.TrimSpace(parts[0]))
	if err != nil || !address.IsValid() || address.Zone() != "" {
		return netip.Addr{}, false
	}
	return address.Unmap(), true
}

func parseTTL(value string) (time.Duration, bool) {
	if strings.TrimSpace(value) == "" {
		return defaultRunTTL, true
	}
	seconds, ok := parseBoundedInt(value, int(minRunTTL/time.Second), int(maxRunTTL/time.Second))
	if !ok {
		return 0, false
	}
	return time.Duration(seconds) * time.Second, true
}

func parseRunID(value string) (string, bool) {
	runID := strings.TrimSpace(value)
	if len(runID) != 64 {
		return "", false
	}
	if _, err := hex.DecodeString(runID); err != nil {
		return "", false
	}
	return runID, true
}

func parseDiagnosticsToken(value string) (string, bool) {
	return parseRunID(value)
}

func parseBoundedInt(value string, minimum, maximum int) (int, bool) {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed < minimum || parsed > maximum {
		return 0, false
	}
	return parsed, true
}

func min(left, right int) int {
	if left < right {
		return left
	}
	return right
}
