/******************************************************************************
 *  File: internal/bootstrap/security_diagnostics.go
 *  Description: Startup bootstrap for security diagnostics, providing SecurityDiagnosticItem and related types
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
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hexlm/config"
	"hexlm/database/core"
	"hexlm/internal/kit"
	"math"
	"net/netip"
	"os"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

const (
	securityDiagnosticStatusOK      = "ok"
	securityDiagnosticStatusWarning = "warning"
	securityDiagnosticStatusFatal   = "fatal"
	securityDiagnosticStatusSkipped = "skipped"

	legacyDefaultJWTSecretDigest = "74563747777d23f5c36a1c68968a131312f1e121cd45f6521c875d3a9cccdbd1"

	securityKeyAdminUser            = "admin_user"
	securityKeyJWTSecret            = "jwt_secret"
	securityKeyServerSecrets        = "server_secrets"
	securityKeyRSAPair              = "rsa_key_pair"
	securityKeyTLS                  = "tls"
	securityKeyProductionMigration  = "production_migration"
	securityKeyRedisRequired        = "redis_required"
	securityNameAdminUser           = "管理员账号"
	securityNameJWTSecret           = "JWT 密钥" // #nosec G101 -- configuration display label, not a credential
	securityNameServerSecrets       = "服务端秘密"  // #nosec G101 -- configuration display label, not a credential
	securityNameRSAPair             = "RSA 密钥对"
	securityNameTLS                 = "HTTPS/TLS"
	securityNameProductionMigration = "生产迁移策略"
	securityNameRedisRequired       = "Redis 必需模式"
)

type SecurityDiagnosticItem struct {
	Key         string
	Name        string
	Status      string
	Message     string
	Remediation string
}

type SecurityDiagnosticReport struct {
	Installed         bool
	Production        bool
	PreflightEnforced bool
	PreflightBypassed bool
	BypassReason      string
	Items             []SecurityDiagnosticItem
	WarningCount      int
	FatalCount        int
}

type startupSecurityDiagnosticInput struct {
	Installed       bool
	Environment     string
	PreflightBypass bool
	BypassReason    string
	DatabaseType    string
	JWTSecret       string
	SecretsLoaded   bool
	SecretsPath     string
	PublicKeyPath   string
	PrivateKeyPath  string
	TLSEnabled      bool
	ProxyMode       string
	TrustedProxies  []string
	HSTSEnabled     bool
	AutoMigrate     bool
	AutoSeed        bool
	RedisRequired   bool
	RedisReady      bool
	AdminUser       func() (bool, error)
	DatabasePing    func() error
	FileExists      func(string) bool
}

func RunStartupSecurityDiagnostics(installed bool) (SecurityDiagnosticReport, error) {
	_, _, tlsEnabled := config.GetTLSConfig()
	security := config.GetSecurityConfig()
	redisRequired := config.IsRedisRequired()

	report := buildStartupSecurityDiagnosticReport(startupSecurityDiagnosticInput{
		Installed:       installed,
		Environment:     config.GetAppEnvironment(),
		PreflightBypass: config.GetSecurityPreflightBypass(),
		BypassReason:    config.GetSecurityPreflightBypassReason(),
		DatabaseType:    config.GetDatabaseType(),
		JWTSecret:       config.GetJWTSecret(),
		SecretsLoaded:   kit.ServerSecretsLoaded(),
		SecretsPath:     config.GetSecretsFilePath(),
		PublicKeyPath:   config.GetPublicKeyPath(),
		PrivateKeyPath:  config.GetPrivateKeyPath(),
		TLSEnabled:      tlsEnabled,
		ProxyMode:       config.GetServerProxyMode(),
		TrustedProxies:  config.GetServerTrustedProxies(),
		HSTSEnabled:     security.HSTS.Enabled,
		AutoMigrate:     config.GetDatabaseAutoMigrate(),
		AutoSeed:        config.GetDatabaseAutoSeed(),
		RedisRequired:   redisRequired,
		RedisReady:      !redisRequired || configuredRedisReady(),
		AdminUser:       core.HasAdminUser,
		DatabasePing:    pingRuntimeDatabase,
		FileExists:      pathExists,
	})

	EmitStartupSecurityDiagnostics(report)
	return report, report.StartupError()
}

func buildStartupSecurityDiagnosticReport(input startupSecurityDiagnosticInput) SecurityDiagnosticReport {
	if input.FileExists == nil {
		input.FileExists = pathExists
	}

	report := SecurityDiagnosticReport{
		Installed:         input.Installed,
		Production:        isProductionEnvironment(input.Environment),
		PreflightEnforced: input.Installed && isProductionEnvironment(input.Environment),
		PreflightBypassed: input.Installed && isProductionEnvironment(input.Environment) && input.PreflightBypass && strings.TrimSpace(input.BypassReason) != "",
		BypassReason:      strings.TrimSpace(input.BypassReason),
	}
	for _, item := range startupSecurityDiagnosticItems(input) {
		report.add(item)
	}
	if report.PreflightEnforced {
		report.escalateProductionFatalChecks()
	}
	return report
}

func startupSecurityDiagnosticItems(input startupSecurityDiagnosticInput) []SecurityDiagnosticItem {
	return []SecurityDiagnosticItem{
		checkInstallStatus(input.Installed),
		checkAdminUser(input),
		checkDatabaseConnection(input),
		checkJWTSecret(input.JWTSecret),
		checkServerSecrets(input),
		checkRSAKeyPair(input),
		checkTLS(input.TLSEnabled, trustedReverseProxyTLSConfigured(input.ProxyMode, input.TrustedProxies)),
		checkHSTS(input.HSTSEnabled),
		checkProductionMigration(input.AutoMigrate, input.AutoSeed),
		checkRequiredRedis(input.RedisRequired, input.RedisReady),
	}
}

func (report *SecurityDiagnosticReport) add(item SecurityDiagnosticItem) {
	report.Items = append(report.Items, item)
	switch item.Status {
	case securityDiagnosticStatusWarning:
		report.WarningCount++
	case securityDiagnosticStatusFatal:
		report.FatalCount++
	}
}

func (report *SecurityDiagnosticReport) escalateProductionFatalChecks() {
	report.WarningCount = 0
	report.FatalCount = 0
	for i := range report.Items {
		item := &report.Items[i]
		item.Status = productionDiagnosticStatus(item.Key, item.Status)
		switch item.Status {
		case securityDiagnosticStatusWarning:
			report.WarningCount++
		case securityDiagnosticStatusFatal:
			report.FatalCount++
		}
	}
}

func productionDiagnosticStatus(key, status string) string {
	if status == securityDiagnosticStatusWarning && isProductionFatalCheck(key) {
		return securityDiagnosticStatusFatal
	}
	return status
}

func (report SecurityDiagnosticReport) FatalCheckKeys() []string {
	keys := make([]string, 0, report.FatalCount)
	for _, item := range report.Items {
		if item.Status == securityDiagnosticStatusFatal {
			keys = append(keys, item.Key)
		}
	}
	return keys
}

func (report SecurityDiagnosticReport) ShouldBlockStartup() bool {
	return report.PreflightEnforced && !report.PreflightBypassed && report.FatalCount > 0
}

func (report SecurityDiagnosticReport) StartupError() error {
	if !report.ShouldBlockStartup() {
		return nil
	}
	return fmt.Errorf("生产安全预检失败: fatal_checks=%s", strings.Join(report.FatalCheckKeys(), ","))
}

func isProductionEnvironment(environment string) bool {
	return strings.EqualFold(strings.TrimSpace(environment), "production")
}

func isProductionFatalCheck(key string) bool {
	switch key {
	case securityKeyAdminUser, securityKeyJWTSecret, securityKeyServerSecrets, securityKeyRSAPair, securityKeyTLS, "hsts", securityKeyProductionMigration, securityKeyRedisRequired:
		return true
	default:
		return false
	}
}

func checkInstallStatus(installed bool) SecurityDiagnosticItem {
	if !installed {
		return warningItem("install", "安装状态", "系统尚未完成安装，当前处于安装模式", "完成安装向导并确认 data/install.lock 已创建")
	}
	return okItem("install", "安装状态", "系统已安装")
}

func checkAdminUser(input startupSecurityDiagnosticInput) SecurityDiagnosticItem {
	if !input.Installed {
		return skippedItem(securityKeyAdminUser, securityNameAdminUser, "安装模式下跳过管理员账号检查")
	}
	if input.AdminUser == nil {
		return warningItem(securityKeyAdminUser, securityNameAdminUser, "管理员账号检查不可用", "确认数据库初始化成功后重启服务")
	}
	hasAdmin, err := input.AdminUser()
	if err != nil {
		return warningItem(securityKeyAdminUser, securityNameAdminUser, "读取管理员账号状态失败", "检查数据库连接和 users 表状态")
	}
	if !hasAdmin {
		return warningItem(securityKeyAdminUser, securityNameAdminUser, "未检测到管理员账号", "通过安装向导或后台维护流程创建管理员账号")
	}
	return okItem(securityKeyAdminUser, securityNameAdminUser, "已检测到管理员账号")
}

func checkDatabaseConnection(input startupSecurityDiagnosticInput) SecurityDiagnosticItem {
	if !input.Installed {
		return skippedItem("database", "数据库连接", "安装模式下跳过数据库连接检查")
	}
	if input.DatabasePing == nil {
		return warningItem("database", "数据库连接", "数据库连接检查不可用", "确认数据库已初始化")
	}
	if err := input.DatabasePing(); err != nil {
		return warningItem("database", "数据库连接", "数据库连接不可用（"+strings.ToLower(input.DatabaseType)+"）", "检查数据库服务、配置文件和网络连通性")
	}
	return okItem("database", "数据库连接", "数据库连接正常（"+strings.ToLower(input.DatabaseType)+"）")
}

func checkJWTSecret(secret string) SecurityDiagnosticItem {
	secret = strings.TrimSpace(secret)
	switch {
	case secret == "":
		return warningItem(securityKeyJWTSecret, securityNameJWTSecret, "JWT secret 未配置", "在 config.yaml 的 jwt.secret 中配置至少 32 字符的随机密钥")
	case securityDiagnosticValueDigest(secret) == legacyDefaultJWTSecretDigest:
		return warningItem(securityKeyJWTSecret, securityNameJWTSecret, "JWT secret 仍为默认值", "使用 openssl rand -base64 32 生成生产密钥并轮换 JWT")
	case len(secret) < 32:
		return warningItem(securityKeyJWTSecret, securityNameJWTSecret, "JWT secret 长度不足", "配置至少 32 字符的随机密钥")
	case !hasJWTSecretEntropy(secret):
		return warningItem(securityKeyJWTSecret, securityNameJWTSecret, "JWT secret 熵不足", "使用密码学安全随机源生成 JWT secret")
	default:
		return okItem(securityKeyJWTSecret, securityNameJWTSecret, "JWT secret 已配置且长度满足要求")
	}
}

func hasJWTSecretEntropy(secret string) bool {
	counts := make(map[rune]int)
	for _, char := range secret {
		counts[char]++
	}
	if len(counts) < 2 {
		return false
	}
	entropy := 0.0
	length := float64(len([]rune(secret)))
	for _, count := range counts {
		probability := float64(count) / length
		entropy -= probability * math.Log2(probability)
	}
	return entropy >= 2
}

// checkServerSecrets reports whether the install-time secrets are active. Startup already stops
// an installed deployment without them, so a warning here points at a broken start.
func checkServerSecrets(input startupSecurityDiagnosticInput) SecurityDiagnosticItem {
	if !input.Installed {
		return skippedItem(securityKeyServerSecrets, securityNameServerSecrets, "安装模式下跳过，秘密文件在安装时生成")
	}
	if !input.SecretsLoaded {
		return warningItem(securityKeyServerSecrets, securityNameServerSecrets, "秘密文件未加载："+input.SecretsPath, "从备份恢复秘密文件；它必须跟数据库分开备份")
	}
	return okItem(securityKeyServerSecrets, securityNameServerSecrets, "秘密文件已加载，请确认它跟数据库分开备份")
}

func securityDiagnosticValueDigest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func checkRSAKeyPair(input startupSecurityDiagnosticInput) SecurityDiagnosticItem {
	if !input.Installed {
		return skippedItem(securityKeyRSAPair, securityNameRSAPair, "安装模式下跳过 RSA 密钥对检查")
	}
	publicExists := input.FileExists(input.PublicKeyPath)
	privateExists := input.FileExists(input.PrivateKeyPath)
	if !publicExists || !privateExists {
		return warningItem(securityKeyRSAPair, securityNameRSAPair, "RSA 公私钥文件不完整", "确认 data/hexlm_public.pem 和 data/hexlm_private.pem 存在且权限正确")
	}
	return okItem(securityKeyRSAPair, securityNameRSAPair, "RSA 公私钥文件存在")
}

func checkTLS(enabled, trustedProxyTLS bool) SecurityDiagnosticItem {
	if enabled {
		return okItem(securityKeyTLS, securityNameTLS, "HTTPS/TLS 已启用")
	}
	if trustedProxyTLS {
		return okItem(securityKeyTLS, securityNameTLS, "HTTPS/TLS 由已配置可信反向代理终止")
	}
	return warningItem(securityKeyTLS, securityNameTLS, "HTTPS/TLS 未启用或证书不可用", "为生产环境配置 TLS 证书，或放在可信 HTTPS 反向代理后")
}

func trustedReverseProxyTLSConfigured(mode string, proxies []string) bool {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "nginx", "caddy":
	default:
		return false
	}
	if len(proxies) == 0 {
		return false
	}
	for _, proxy := range proxies {
		value := strings.TrimSpace(proxy)
		if value == "" {
			return false
		}
		if _, err := netip.ParseAddr(value); err == nil {
			continue
		}
		prefix, err := netip.ParsePrefix(value)
		if err == nil && trustedProxyPrefixIsBounded(prefix) {
			continue
		}
		return false
	}
	return true
}

func trustedProxyPrefixIsBounded(prefix netip.Prefix) bool {
	prefix = prefix.Masked()
	if prefix.Addr().IsUnspecified() {
		return false
	}
	minimumBits := 16
	if prefix.Addr().Is4() {
		minimumBits = 8
	}
	return prefix.Bits() >= minimumBits
}

func checkHSTS(enabled bool) SecurityDiagnosticItem {
	if !enabled {
		return warningItem("hsts", "HSTS", "HSTS 未启用", "确认全站 HTTPS 后启用 security_headers.hsts.enabled")
	}
	return okItem("hsts", "HSTS", "HSTS 已启用")
}

func checkProductionMigration(autoMigrate, autoSeed bool) SecurityDiagnosticItem {
	if autoMigrate && autoSeed {
		return warningItem(securityKeyProductionMigration, securityNameProductionMigration, "database.auto_migrate 与 database.auto_seed 已开启", "生产发布前关闭 auto_migrate 和 auto_seed，改用版本化迁移流程")
	}
	if autoMigrate {
		return warningItem(securityKeyProductionMigration, securityNameProductionMigration, "database.auto_migrate 已开启", "生产发布前关闭 auto_migrate，改用独立迁移流程执行版本化迁移")
	}
	if autoSeed {
		return warningItem(securityKeyProductionMigration, securityNameProductionMigration, "database.auto_seed 已开启", "生产发布前关闭 auto_seed，避免启动期写入种子数据")
	}
	return okItem(securityKeyProductionMigration, securityNameProductionMigration, "生产启动自动迁移和自动种子数据已关闭")
}

func checkRequiredRedis(required, ready bool) SecurityDiagnosticItem {
	if !required {
		return okItem(securityKeyRedisRequired, securityNameRedisRequired, "Redis 未标记为必需，允许内存缓存回退")
	}
	if !ready {
		return warningItem(securityKeyRedisRequired, securityNameRedisRequired, "Redis 标记为必需但当前不可用", "检查 redis.enabled、redis.addr、网络连通性和认证配置，或关闭 redis.required 使用轻量内存回退")
	}
	return okItem(securityKeyRedisRequired, securityNameRedisRequired, "Redis 必需模式已启用且连接可用")
}

func okItem(key, name, message string) SecurityDiagnosticItem {
	return SecurityDiagnosticItem{Key: key, Name: name, Status: securityDiagnosticStatusOK, Message: message}
}

func warningItem(key, name, message, remediation string) SecurityDiagnosticItem {
	return SecurityDiagnosticItem{Key: key, Name: name, Status: securityDiagnosticStatusWarning, Message: message, Remediation: remediation}
}

func skippedItem(key, name, message string) SecurityDiagnosticItem {
	return SecurityDiagnosticItem{Key: key, Name: name, Status: securityDiagnosticStatusSkipped, Message: message}
}

func EmitStartupSecurityDiagnostics(report SecurityDiagnosticReport) {
	if kit.Logger == nil {
		return
	}

	kit.Logger.Info("[安全] 启动安全自检完成",
		zap.Bool("installed", report.Installed),
		zap.Bool("production", report.Production),
		zap.Bool("production_preflight_enforced", report.PreflightEnforced),
		zap.Bool("production_preflight_bypass", report.PreflightBypassed),
		zap.Int("checks", len(report.Items)),
		zap.Int("warnings", report.WarningCount),
		zap.Int("fatal", report.FatalCount),
	)

	if report.PreflightBypassed {
		kit.Logger.Warn("[安全] 生产安全预检已显式 bypass",
			zap.Bool("production_preflight_bypass", true),
			zap.String("bypass_reason", report.BypassReason),
			zap.Strings("fatal_checks", report.FatalCheckKeys()),
		)
	}

	for _, item := range report.Items {
		emitStartupSecurityDiagnosticItem(item)
	}
}

func emitStartupSecurityDiagnosticItem(item SecurityDiagnosticItem) {
	fields := []zap.Field{
		zap.String("check", item.Key),
		zap.String("status", item.Status),
		zap.String("message", item.Message),
	}
	if item.Remediation != "" {
		fields = append(fields, zap.String("remediation", item.Remediation))
	}
	switch item.Status {
	case securityDiagnosticStatusWarning:
		kit.Logger.Warn("[安全] "+item.Name, fields...)
	case securityDiagnosticStatusFatal:
		kit.Logger.Error("[安全] "+item.Name, fields...)
	case securityDiagnosticStatusOK, securityDiagnosticStatusSkipped:
		if config.GetLoggingLevel() == "debug" {
			kit.Logger.Debug("[安全] "+item.Name, fields...)
		}
	}
}

func pingRuntimeDatabase() error {
	db := core.ActiveDB()
	if db == nil {
		return errors.New("database is not initialized")
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Ping()
}

func configuredRedisReady() bool {
	if !config.IsRedisEnabled() {
		return false
	}
	client := redis.NewClient(&redis.Options{
		Addr:     config.GetRedisAddr(),
		Password: config.GetRedisPassword(),
		DB:       config.GetRedisDB(),
	})
	defer func() { _ = client.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return client.Ping(ctx).Err() == nil
}

func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
