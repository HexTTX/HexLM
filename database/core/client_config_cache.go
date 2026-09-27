/******************************************************************************
 *  File: database/core/client_config_cache.go
 *  Description: Core database for client / configuration, providing ClientConfig and related types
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

package core

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"hexlm/database/models"
)

const (
	// 客户端配置缓存
	ClientConfigCachePrefix = "client:config:"
	ClientConfigCacheTTL    = 10 * time.Minute

	// version_key 索引缓存
	VersionKeyCachePrefix = "version_key:"
	VersionKeyCacheTTL    = 10 * time.Minute
)

// ClientConfig 客户端配置响应结构
type ClientConfig struct {
	// 加密模式: plain/lightweight/static/dynamic
	EncryptionMode string `json:"encryption_mode"`

	// 公钥（统一字段名）
	// consult_key: 密钥协商公钥（X25519 或 ML-KEM，根据加密模式）
	ConsultKey string `json:"consult_key,omitempty"`
	// SignKey 仅保留给旧内部调用兼容，不会出现在公开客户端配置中。
	SignKey string `json:"-"`

	// 配置签名（防中间人攻击）
	// 签名内容: HMAC-SHA256(key=version_key, message=encryption_mode|consult_key|billing_mode)
	ConfigSignature string `json:"config_signature,omitempty"`

	// 版本控制
	UpdateRequired bool   `json:"update_required"`
	ForceUpdate    bool   `json:"force_update"`
	DownloadURL    string `json:"download_url,omitempty"`
	UpdateMessage  string `json:"update_message,omitempty"`

	// 其他配置
	HeartbeatInterval int    `json:"heartbeat_interval"`
	LoginMode         string `json:"login_mode"`
	BillingMode       string `json:"billing_mode"` // 计费模式: time/points

	// 系统公告（启动时显示）
	SystemAnnouncements []SystemAnnouncement `json:"system_announcements,omitempty"`

	// 内部使用，不返回给客户端
	MinVersionCode int `json:"-"`
}

// SystemAnnouncement 系统公告（简化版）
type SystemAnnouncement struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Content string `json:"content"`
	Type    string `json:"type"` // popup, banner
}

// VersionKeyInfo 版本密钥信息
type VersionKeyInfo struct {
	Version       string `json:"version"`
	VersionCode   int    `json:"version_code"`
	Status        string `json:"status"`
	ConfigSignKey string `json:"-"` // 签名密钥只保留在进程内存，不写入缓存 JSON
}

// GenerateConfigSignature 生成配置签名
// 签名内容: HMAC-SHA256(key=version_key, message=encryption_mode|consult_key|billing_mode)
func GenerateConfigSignature(config *ClientConfig, configSignKey string) string {
	if configSignKey == "" {
		return ""
	}

	payload := configSignatureV1Payload(config)
	mac := hmac.New(sha256.New, []byte(configSignKey))
	mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifyConfigSignature 验证配置签名（客户端使用）
func VerifyConfigSignature(config *ClientConfig, configSignKey string, providedSignature string) bool {
	payload := configSignatureV1Payload(config)
	if configSignKey == "" {
		return hmac.Equal([]byte{}, []byte(providedSignature))
	}
	mac := hmac.New(sha256.New, []byte(configSignKey))
	mac.Write(payload)
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(providedSignature))
}

func configSignatureV1Payload(config *ClientConfig) []byte {
	return []byte(config.EncryptionMode + "|" + config.ConsultKey + "|" + config.BillingMode)
}

// GetClientConfig 获取客户端配置（带缓存）
func GetClientConfig(appID string) (*ClientConfig, error) {
	cacheKey := ClientConfigCachePrefix + appID

	// 1. 尝试从缓存获取
	if Cache != nil {
		cached, err := Cache.Get(cacheKey)
		if err == nil && cached != "" {
			var config ClientConfig
			if err := json.Unmarshal([]byte(cached), &config); err == nil {
				if models.IsSupportedEncryptionMode(config.EncryptionMode) {
					return &config, nil
				}
				_ = Cache.Delete(cacheKey)
			}
		}
	}

	// 2. 缓存未命中，从数据库查询
	var app models.App
	if err := DB.Where("app_id = ?", appID).First(&app).Error; err != nil {
		return nil, err
	}

	// 检查应用状态
	if app.Status != "active" || !models.IsSupportedEncryptionMode(app.EncryptionMode) {
		return nil, ErrAppDisabled
	}

	// 3. 构建配置
	config := &ClientConfig{
		EncryptionMode:    app.EncryptionMode,
		HeartbeatInterval: app.HeartbeatInterval,
		LoginMode:         app.LoginMode,
		BillingMode:       app.BillingMode,
		MinVersionCode:    parseVersionToCode(app.MinVersion),
	}

	// 根据加密模式设置公钥
	// consult_key: 密钥协商公钥（静态/动态模式用 X25519）
	// sign_key: 签名公钥（可选，用于请求签名）
	switch app.EncryptionMode {
	case "plain":
		// 明文模式：明文传输，不需要公钥
	case "lightweight":
		// 轻量模式：使用版本密钥，不需要公钥
	case "static", "dynamic":
		config.ConsultKey = app.X25519PublicKey
	}

	// 5. 获取系统公告（启动时显示）
	config.SystemAnnouncements = getSystemAnnouncements(appID)

	// 6. 写入缓存
	if Cache != nil {
		if data, err := json.Marshal(config); err == nil {
			cacheSetBestEffort(cacheKey, string(data), "client_config", ClientConfigCacheTTL)
		}
	}

	return config, nil
}

// GetVersionKeyInfo 获取版本密钥信息（带缓存）
func GetVersionKeyInfo(appID, versionKey string) (*VersionKeyInfo, error) {
	cacheKey := VersionKeyCachePrefix + appID + ":" + versionKey

	// 1. 尝试从缓存获取
	if Cache != nil {
		cached, err := Cache.Get(cacheKey)
		if err == nil && cached != "" {
			var info VersionKeyInfo
			if err := json.Unmarshal([]byte(cached), &info); err == nil && info.ConfigSignKey != "" {
				return &info, nil
			}
			_ = Cache.Delete(cacheKey)
		}
	}

	// 2. 缓存未命中，从数据库查询
	var version models.AppVersion
	if err := DB.Where("app_id = ? AND version_key = ?", appID, versionKey).First(&version).Error; err != nil {
		return nil, err
	}

	// 3. 构建信息
	info := &VersionKeyInfo{
		Version:       version.Version,
		VersionCode:   version.VersionCode,
		Status:        version.Status,
		ConfigSignKey: version.VersionKey, // version_key 本身就是签名密钥
	}

	// 4. 写入缓存
	if Cache != nil {
		if data, err := json.Marshal(info); err == nil {
			cacheSetBestEffort(cacheKey, string(data), "version_key", VersionKeyCacheTTL)
		}
	}

	return info, nil
}

// GetVersionInfoByVersionID 根据版本号获取版本信息（用于配置签名）
// 客户端发送 version_id（如 "v1.0.0"），服务端查找对应的 version_key 用于签名
func GetVersionInfoByVersionID(appID, versionID string) (*VersionKeyInfo, error) {
	cacheKey := "version_id:" + appID + ":" + versionID

	// 1. 尝试从缓存获取
	if Cache != nil {
		cached, err := Cache.Get(cacheKey)
		if err == nil && cached != "" {
			var info VersionKeyInfo
			if err := json.Unmarshal([]byte(cached), &info); err == nil && info.ConfigSignKey != "" {
				return &info, nil
			}
			_ = Cache.Delete(cacheKey)
		}
	}

	// 2. 缓存未命中，从数据库查询
	var version models.AppVersion
	if err := DB.Where("app_id = ? AND version = ?", appID, versionID).First(&version).Error; err != nil {
		return nil, err
	}

	// 3. 构建信息
	info := &VersionKeyInfo{
		Version:       version.Version,
		VersionCode:   version.VersionCode,
		Status:        version.Status,
		ConfigSignKey: version.VersionKey, // version_key 本身就是签名密钥
	}

	// 4. 写入缓存
	if Cache != nil {
		if data, err := json.Marshal(info); err == nil {
			cacheSetBestEffort(cacheKey, string(data), "version_key", VersionKeyCacheTTL)
		}
	}

	return info, nil
}

// GetLatestVersion 获取最新版本信息
func GetLatestVersion(appID string) (*models.AppVersion, error) {
	var version models.AppVersion
	if err := DB.Where("app_id = ? AND status = ?", appID, "active").
		Order("version_code DESC").
		First(&version).Error; err != nil {
		return nil, err
	}
	return &version, nil
}

// InvalidateClientConfig 使客户端配置缓存失效
func InvalidateClientConfig(appID string) {
	if Cache != nil {
		cacheDeleteBestEffort(ClientConfigCachePrefix+appID, "client_config")
	}
}

// InvalidateVersionKeyCache 使版本密钥缓存失效
func InvalidateVersionKeyCache(appID, versionKey string) {
	if Cache != nil {
		cacheDeleteBestEffort(VersionKeyCachePrefix+appID+":"+versionKey, "version_key")
	}
}

// InvalidateVersionIDCache 使版本ID缓存失效（用于配置签名）
func InvalidateVersionIDCache(appID, versionID string) {
	if Cache != nil {
		cacheDeleteBestEffort("version_id:"+appID+":"+versionID, "version_id")
	}
}

// parseVersionToCode 解析版本号为版本代码
func parseVersionToCode(version string) int {
	if version == "" {
		return 0
	}
	parts := strings.Split(version, ".")
	code := 0
	for i, part := range parts {
		if i >= 3 {
			break
		}
		n := 0
		for _, c := range part {
			if c >= '0' && c <= '9' {
				n = n*10 + int(c-'0')
			}
		}
		code = code*100 + n
	}
	return code
}

// 错误定义
var ErrAppDisabled = &AppError{Code: 40401, Message: "应用不存在或已禁用"}

type AppError struct {
	Code    int
	Message string
}

func (e *AppError) Error() string {
	return e.Message
}

// getSystemAnnouncements 获取系统公告（启动时显示）
func getSystemAnnouncements(appID string) []SystemAnnouncement {
	var announcements []models.Announcement
	now := time.Now()

	// 查询系统公告：category=system, status=published, 未过期
	DB.Where("app_id = ? AND category = ? AND status = ?",
		appID, models.AnnouncementCategorySystem, models.AnnouncementStatusPublished).
		Where("expires_at IS NULL OR expires_at > ?", now).
		Order("priority DESC, created_at DESC").
		Limit(5).
		Find(&announcements)

	// 转换为简化格式
	result := make([]SystemAnnouncement, 0, len(announcements))
	for _, a := range announcements {
		result = append(result, SystemAnnouncement{
			ID:      a.AnnouncementID,
			Title:   a.Title,
			Content: a.Content,
			Type:    a.Type,
		})
	}
	return result
}
