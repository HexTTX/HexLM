/******************************************************************************
 *  File: internal/bootstrap/security_diagnostics_test.go
 *  Description: Unit tests for security_diagnostics module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package bootstrap

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"hexlm/internal/kit"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

func TestStartupSecurityDiagnosticsSkipsDatabaseChecksInInstallMode(t *testing.T) {
	report := buildStartupSecurityDiagnosticReport(startupSecurityDiagnosticInput{
		Installed: false,
		AdminUser: func() (bool, error) {
			t.Fatal("AdminUser must not be called in install mode")
			return false, nil
		},
		DatabasePing: func() error {
			t.Fatal("DatabasePing must not be called in install mode")
			return nil
		},
		FileExists: func(string) bool {
			return false
		},
	})

	items := diagnosticItemsByKey(report)
	require.Equal(t, securityDiagnosticStatusWarning, items["install"].Status)
	require.Equal(t, securityDiagnosticStatusSkipped, items["admin_user"].Status)
	require.Equal(t, securityDiagnosticStatusSkipped, items["database"].Status)
	require.Equal(t, securityDiagnosticStatusSkipped, items["rsa_key_pair"].Status)
	require.Equal(t, 5, report.WarningCount)
}

func TestStartupSecurityDiagnosticsWarnsForRiskyInstalledState(t *testing.T) {
	report := buildStartupSecurityDiagnosticReport(startupSecurityDiagnosticInput{
		Installed:    true,
		DatabaseType: "mysql",
		JWTSecret:    "",
		MasterSalt:   "",
		TLSEnabled:   false,
		HSTSEnabled:  false,
		AdminUser: func() (bool, error) {
			return false, nil
		},
		DatabasePing: func() error {
			return errors.New("connection failed")
		},
		FileExists: func(string) bool {
			return false
		},
	})

	items := diagnosticItemsByKey(report)
	require.Equal(t, securityDiagnosticStatusOK, items["install"].Status)
	require.Equal(t, securityDiagnosticStatusWarning, items["admin_user"].Status)
	require.Equal(t, securityDiagnosticStatusWarning, items["database"].Status)
	require.Equal(t, securityDiagnosticStatusWarning, items["jwt_secret"].Status)
	require.Equal(t, securityDiagnosticStatusWarning, items["master_salt"].Status)
	require.Equal(t, securityDiagnosticStatusWarning, items["rsa_key_pair"].Status)
	require.Equal(t, securityDiagnosticStatusWarning, items["tls"].Status)
	require.Equal(t, securityDiagnosticStatusWarning, items["hsts"].Status)
	require.Equal(t, 7, report.WarningCount)
	require.Zero(t, report.FatalCount)
	require.False(t, report.ShouldBlockStartup())
}

func TestStartupSecurityDiagnosticsDoesNotBlockInstallModeProduction(t *testing.T) {
	report := buildStartupSecurityDiagnosticReport(startupSecurityDiagnosticInput{
		Installed:    false,
		Environment:  "production",
		JWTSecret:    "",
		MasterSalt:   "",
		TLSEnabled:   false,
		HSTSEnabled:  false,
		AutoMigrate:  true,
		AutoSeed:     true,
		AdminUser:    func() (bool, error) { return false, nil },
		DatabasePing: func() error { return errors.New("not initialized") },
		FileExists:   func(string) bool { return false },
	})

	items := diagnosticItemsByKey(report)
	require.True(t, report.Production)
	require.False(t, report.PreflightEnforced)
	require.False(t, report.ShouldBlockStartup())
	require.Zero(t, report.FatalCount)
	require.Equal(t, securityDiagnosticStatusWarning, items["jwt_secret"].Status)
	require.Equal(t, securityDiagnosticStatusWarning, items["master_salt"].Status)
	require.Equal(t, securityDiagnosticStatusWarning, items["tls"].Status)
	require.Equal(t, securityDiagnosticStatusWarning, items["hsts"].Status)
	require.Equal(t, securityDiagnosticStatusWarning, items["production_migration"].Status)
}

func TestStartupSecurityDiagnosticsEscalatesProductionRisksToFatal(t *testing.T) {
	report := buildStartupSecurityDiagnosticReport(startupSecurityDiagnosticInput{
		Installed:    true,
		Environment:  "production",
		JWTSecret:    "HexLm-Secret-Key-Change-Me",
		MasterSalt:   "HexLm-Dev-Salt-Change-In-Production-2026",
		TLSEnabled:   false,
		HSTSEnabled:  false,
		AutoMigrate:  true,
		AutoSeed:     true,
		AdminUser:    func() (bool, error) { return false, nil },
		DatabasePing: func() error { return nil },
		FileExists:   func(string) bool { return false },
	})

	items := diagnosticItemsByKey(report)
	require.True(t, report.Production)
	require.True(t, report.PreflightEnforced)
	require.True(t, report.ShouldBlockStartup())
	require.Equal(t, 7, report.FatalCount)
	require.Equal(t, securityDiagnosticStatusFatal, items["admin_user"].Status)
	require.Equal(t, securityDiagnosticStatusFatal, items["jwt_secret"].Status)
	require.Equal(t, securityDiagnosticStatusFatal, items["master_salt"].Status)
	require.Equal(t, securityDiagnosticStatusFatal, items["rsa_key_pair"].Status)
	require.Equal(t, securityDiagnosticStatusFatal, items["tls"].Status)
	require.Equal(t, securityDiagnosticStatusFatal, items["hsts"].Status)
	require.Equal(t, securityDiagnosticStatusFatal, items["production_migration"].Status)

	err := report.StartupError()
	require.Error(t, err)
	require.Contains(t, err.Error(), "admin_user")
	require.Contains(t, err.Error(), "production_migration")
	require.NotContains(t, err.Error(), "HexLm-Secret-Key-Change-Me")
	require.NotContains(t, err.Error(), "HexLm-Dev-Salt-Change-In-Production-2026")
}

func TestStartupSecurityDiagnosticsRecognizesTLSOnlyForTrustedReverseProxies(t *testing.T) {
	tests := []struct {
		name           string
		proxyMode      string
		trustedProxies []string
		wantTLSStatus  string
		wantTLSMessage string
	}{
		{name: "caddy with trusted proxy", proxyMode: "caddy", trustedProxies: []string{"172.18.0.3"}, wantTLSStatus: securityDiagnosticStatusOK, wantTLSMessage: "可信反向代理"},
		{name: "nginx with trusted proxy", proxyMode: "nginx", trustedProxies: []string{"127.0.0.1"}, wantTLSStatus: securityDiagnosticStatusOK, wantTLSMessage: "可信反向代理"},
		{name: "caddy without trusted proxy", proxyMode: "caddy", wantTLSStatus: securityDiagnosticStatusWarning},
		{name: "caddy with invalid trusted proxy", proxyMode: "caddy", trustedProxies: []string{"not-an-ip"}, wantTLSStatus: securityDiagnosticStatusWarning},
		{name: "auto mode", proxyMode: "auto", trustedProxies: []string{"127.0.0.1"}, wantTLSStatus: securityDiagnosticStatusWarning},
		{name: "direct mode", proxyMode: "direct", trustedProxies: []string{"127.0.0.1"}, wantTLSStatus: securityDiagnosticStatusWarning},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report := buildStartupSecurityDiagnosticReport(startupSecurityDiagnosticInput{
				Installed:      true,
				ProxyMode:      tt.proxyMode,
				TrustedProxies: tt.trustedProxies,
				TLSEnabled:     false,
				HSTSEnabled:    true,
				AdminUser:      func() (bool, error) { return true, nil },
				DatabasePing:   func() error { return nil },
				FileExists:     func(string) bool { return true },
			})

			items := diagnosticItemsByKey(report)
			require.Equal(t, tt.wantTLSStatus, items["tls"].Status)
			if tt.wantTLSMessage != "" {
				require.True(t, strings.Contains(items["tls"].Message, tt.wantTLSMessage))
			}
		})
	}
}

func TestStartupSecurityDiagnosticsKeepsHSTSAndMigrationFatalBehindTrustedProxyTLS(t *testing.T) {
	masterSalt := base64.StdEncoding.EncodeToString([]byte("01234567890123456789012345678901"))
	report := buildStartupSecurityDiagnosticReport(startupSecurityDiagnosticInput{
		Installed:      true,
		Environment:    "production",
		ProxyMode:      "caddy",
		TrustedProxies: []string{"172.18.0.3"},
		JWTSecret:      "01234567890123456789012345678901",
		MasterSalt:     masterSalt,
		PublicKeyPath:  "public.pem",
		PrivateKeyPath: "private.pem",
		TLSEnabled:     false,
		HSTSEnabled:    false,
		AutoMigrate:    true,
		AdminUser:      func() (bool, error) { return true, nil },
		DatabasePing:   func() error { return nil },
		FileExists: func(path string) bool {
			return path == "public.pem" || path == "private.pem"
		},
	})

	items := diagnosticItemsByKey(report)
	require.Equal(t, securityDiagnosticStatusOK, items["tls"].Status)
	require.Equal(t, securityDiagnosticStatusFatal, items["hsts"].Status)
	require.Equal(t, securityDiagnosticStatusFatal, items["production_migration"].Status)
	require.True(t, report.ShouldBlockStartup())
}

func TestStartupSecurityDiagnosticsBlocksWhenRequiredRedisIsUnavailable(t *testing.T) {
	masterSalt := base64.StdEncoding.EncodeToString([]byte("01234567890123456789012345678901"))
	report := buildStartupSecurityDiagnosticReport(startupSecurityDiagnosticInput{
		Installed:      true,
		Environment:    "production",
		DatabaseType:   "mysql",
		JWTSecret:      "01234567890123456789012345678901",
		MasterSalt:     masterSalt,
		PublicKeyPath:  "public.pem",
		PrivateKeyPath: "private.pem",
		TLSEnabled:     true,
		HSTSEnabled:    true,
		RedisRequired:  true,
		RedisReady:     false,
		AdminUser:      func() (bool, error) { return true, nil },
		DatabasePing:   func() error { return nil },
		FileExists: func(path string) bool {
			return path == "public.pem" || path == "private.pem"
		},
	})

	items := diagnosticItemsByKey(report)
	require.True(t, report.ShouldBlockStartup())
	require.Equal(t, securityDiagnosticStatusFatal, items["redis_required"].Status)
	require.Contains(t, report.FatalCheckKeys(), "redis_required")
}

func TestStartupSecurityDiagnosticsAllowsMemoryFallbackWhenRedisIsNotRequired(t *testing.T) {
	masterSalt := base64.StdEncoding.EncodeToString([]byte("01234567890123456789012345678901"))
	report := buildStartupSecurityDiagnosticReport(startupSecurityDiagnosticInput{
		Installed:      true,
		Environment:    "production",
		DatabaseType:   "sqlite",
		JWTSecret:      "01234567890123456789012345678901",
		MasterSalt:     masterSalt,
		PublicKeyPath:  "public.pem",
		PrivateKeyPath: "private.pem",
		TLSEnabled:     true,
		HSTSEnabled:    true,
		RedisRequired:  false,
		RedisReady:     false,
		AdminUser:      func() (bool, error) { return true, nil },
		DatabasePing:   func() error { return nil },
		FileExists: func(path string) bool {
			return path == "public.pem" || path == "private.pem"
		},
	})

	items := diagnosticItemsByKey(report)
	require.False(t, report.ShouldBlockStartup())
	require.Equal(t, securityDiagnosticStatusOK, items["redis_required"].Status)
	require.Zero(t, report.FatalCount)
}

func TestStartupSecurityDiagnosticsBypassAllowsStartupButKeepsFatalEvidence(t *testing.T) {
	report := buildStartupSecurityDiagnosticReport(startupSecurityDiagnosticInput{
		Installed:       true,
		Environment:     "production",
		PreflightBypass: true,
		BypassReason:    "maintenance-window",
		JWTSecret:       "short-secret",
		MasterSalt:      "not-base64-secret-salt",
		TLSEnabled:      false,
		HSTSEnabled:     false,
		AutoMigrate:     true,
		AutoSeed:        true,
		AdminUser:       func() (bool, error) { return false, nil },
		DatabasePing:    func() error { return nil },
		FileExists:      func(string) bool { return false },
	})

	require.True(t, report.PreflightEnforced)
	require.True(t, report.PreflightBypassed)
	require.False(t, report.ShouldBlockStartup())
	require.Equal(t, 7, report.FatalCount)
	require.ElementsMatch(t, []string{
		"admin_user",
		"jwt_secret",
		"master_salt",
		"rsa_key_pair",
		"tls",
		"hsts",
		"production_migration",
	}, report.FatalCheckKeys())
	require.NoError(t, report.StartupError())
}

func TestStartupSecurityDiagnosticsRequiresBypassReason(t *testing.T) {
	report := buildStartupSecurityDiagnosticReport(startupSecurityDiagnosticInput{
		Installed:       true,
		Environment:     "production",
		PreflightBypass: true,
		BypassReason:    "  ",
		AdminUser:       func() (bool, error) { return false, nil },
		DatabasePing:    func() error { return nil },
		FileExists:      func(string) bool { return false },
	})
	require.False(t, report.PreflightBypassed)
	require.True(t, report.ShouldBlockStartup())
}

func TestTrustedReverseProxyTLSRejectsUnboundedPrefixes(t *testing.T) {
	require.False(t, trustedReverseProxyTLSConfigured("nginx", []string{"0.0.0.0/0"}))
	require.False(t, trustedReverseProxyTLSConfigured("caddy", []string{"::/0"}))
	require.True(t, trustedReverseProxyTLSConfigured("nginx", []string{"172.18.0.0/16"}))
}

func TestEmitStartupSecurityDiagnosticsAuditsBypassWithoutSensitiveValues(t *testing.T) {
	core, observed := observer.New(zapcore.DebugLevel)
	previousLogger := kit.Logger
	previousSugared := kit.SugaredLogger
	kit.Logger = zap.New(core)
	kit.SugaredLogger = kit.Logger.Sugar()
	t.Cleanup(func() {
		kit.Logger = previousLogger
		kit.SugaredLogger = previousSugared
	})

	report := buildStartupSecurityDiagnosticReport(startupSecurityDiagnosticInput{
		Installed:       true,
		Environment:     "production",
		PreflightBypass: true,
		BypassReason:    "operator-approved",
		JWTSecret:       "short-secret",
		MasterSalt:      "not-base64-secret-salt",
		TLSEnabled:      false,
		HSTSEnabled:     false,
		AutoMigrate:     true,
		AutoSeed:        true,
		AdminUser:       func() (bool, error) { return false, nil },
		DatabasePing:    func() error { return nil },
		FileExists:      func(string) bool { return false },
	})

	EmitStartupSecurityDiagnostics(report)

	logs := observed.All()
	require.NotEmpty(t, logs)
	auditEntries := observed.FilterMessage("[安全] 生产安全预检已显式 bypass").All()
	require.Len(t, auditEntries, 1)
	context := auditEntries[0].ContextMap()
	require.Equal(t, true, context["production_preflight_bypass"])
	require.Equal(t, "operator-approved", context["bypass_reason"])
	require.Contains(t, context["fatal_checks"], "jwt_secret")
	require.Contains(t, context["fatal_checks"], "master_salt")
	for _, entry := range logs {
		rendered := entry.Message
		for _, field := range entry.Context {
			rendered += field.String
		}
		require.NotContains(t, rendered, "short-secret")
		require.NotContains(t, rendered, "not-base64-secret-salt")
	}
}

func TestStartupSecurityDiagnosticsPassesForSecureInstalledState(t *testing.T) {
	masterSalt := base64.StdEncoding.EncodeToString([]byte("01234567890123456789012345678901"))
	report := buildStartupSecurityDiagnosticReport(startupSecurityDiagnosticInput{
		Installed:      true,
		DatabaseType:   "sqlite",
		JWTSecret:      "01234567890123456789012345678901",
		MasterSalt:     masterSalt,
		PublicKeyPath:  "public.pem",
		PrivateKeyPath: "private.pem",
		TLSEnabled:     true,
		HSTSEnabled:    true,
		AdminUser: func() (bool, error) {
			return true, nil
		},
		DatabasePing: func() error {
			return nil
		},
		FileExists: func(path string) bool {
			return path == "public.pem" || path == "private.pem"
		},
	})

	for _, item := range report.Items {
		require.Equal(t, securityDiagnosticStatusOK, item.Status, item.Key)
	}
	require.Zero(t, report.WarningCount)
}

func TestCheckJWTSecretRejectsLowEntropyAndTrimsWhitespace(t *testing.T) {
	lowEntropy := checkJWTSecret(strings.Repeat("a", 32))
	require.Equal(t, securityDiagnosticStatusWarning, lowEntropy.Status)
	require.Contains(t, lowEntropy.Message, "熵不足")

	trimmed := checkJWTSecret("  01234567890123456789012345678901  ")
	require.Equal(t, securityDiagnosticStatusOK, trimmed.Status)
}

func diagnosticItemsByKey(report SecurityDiagnosticReport) map[string]SecurityDiagnosticItem {
	items := make(map[string]SecurityDiagnosticItem, len(report.Items))
	for _, item := range report.Items {
		items[item.Key] = item
	}
	return items
}
