/******************************************************************************
 *  File: api/client_config.go
 *  Description: HTTP API handlers for client / configuration, exposing ClientGetConfig, ClientServiceStatus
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

package api

import (
	"net/http"
	"strconv"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/middleware"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// ========== 客户端配置 ==========

type clientConfigRequest struct {
	AppID, Nonce, DeviceID, VersionID string
	Timestamp                         int64
}

func readClientConfigRequest(c *gin.Context) (clientConfigRequest, bool) {
	request := clientConfigRequest{
		AppID: c.GetHeader("X-App-ID"), Nonce: c.GetHeader("X-Nonce"),
		DeviceID: c.GetHeader("X-Device-ID"), VersionID: c.GetHeader("X-Version-ID"),
	}
	fields := []struct{ value, zh, en string }{
		{request.AppID, "应用ID", "app ID"}, {c.GetHeader("X-Timestamp"), "时间戳", "timestamp"},
		{request.Nonce, "随机数", "nonce"}, {request.DeviceID, "设备标识", "device ID"}, {request.VersionID, "版本标识", "version ID"},
	}
	for _, field := range fields {
		if field.value == "" {
			publicClientConfigParamError(c, field.zh, field.en)
			return clientConfigRequest{}, false
		}
	}
	timestamp, err := strconv.ParseInt(fields[1].value, 10, 64)
	if err != nil {
		kit.BusinessErrorTemplate(c, kit.CodeParamError, "无效的%s", "Invalid %s", kit.LocalizedArg("时间戳", "timestamp"))
		return clientConfigRequest{}, false
	}
	if delta := time.Now().Unix() - timestamp; delta > 300 || delta < -300 {
		kit.TimestampExpired(c)
		return clientConfigRequest{}, false
	}
	request.Timestamp = timestamp
	return request, true
}

func applyClientConfigVersionPolicy(config *core.ClientConfig, versionInfo *core.VersionKeyInfo, latestVersion *models.AppVersion) {
	if latestVersion != nil && latestVersion.VersionCode > versionInfo.VersionCode {
		config.UpdateRequired, config.ForceUpdate = true, latestVersion.ForceUpdate
		config.DownloadURL, config.UpdateMessage = latestVersion.DownloadURL, "发现新版本，建议更新"
	}
	if config.MinVersionCode > 0 && versionInfo.VersionCode < config.MinVersionCode {
		config.UpdateRequired, config.ForceUpdate, config.UpdateMessage = true, true, "版本过低，请更新"
		if latestVersion != nil {
			config.DownloadURL = latestVersion.DownloadURL
		}
	}
	if !config.UpdateRequired {
		config.DownloadURL, config.UpdateMessage = "", ""
	}
	if versionInfo.ConfigSignKey != "" {
		config.ConfigSignature = core.GenerateConfigSignature(config, versionInfo.ConfigSignKey)
	}
}

// ClientGetConfig 客户端获取软件配置（公开接口，version_key验证）
func ClientGetConfig(c *gin.Context) {
	// ========== 第0层：限流保护 ==========

	// IP 限流：每秒最多 2 次请求，突发最多 5 次
	// 注意：只对 IP 限流，不对 AppID 限流，避免影响所有用户
	allowed, errMsg := checkRateLimit(c, 500*time.Millisecond, 5)
	if !allowed {
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	request, ok := readClientConfigRequest(c)
	if !ok {
		return
	}
	appID, nonce, versionID := request.AppID, request.Nonce, request.VersionID

	// ========== 第2层：缓存查询 ==========

	// 1. 获取应用配置（缓存）
	config, err := core.GetClientConfig(appID)
	if err != nil {
		if err == core.ErrAppDisabled {
			kit.AppNotExist(c)
			return
		}
		kit.Logger.Error("获取应用配置失败", zap.Error(err))
		kit.SystemError(c)
		return
	}

	// 2. 根据 version_id 获取版本信息（包含 version_key，用于签名配置）
	versionInfo, err := core.GetVersionInfoByVersionID(appID, versionID)
	if err != nil {
		kit.VersionNotExist(c)
		return
	}

	// 3. 检查版本状态
	if versionInfo.Status != "active" {
		kit.VersionDisabled(c)
		return
	}

	// 4. 验证 Nonce（防重放）
	stored, err := middleware.CheckAndStoreClientConfigNonce(c.Request.Context(), serviceProvider().DB(), appID, nonce, time.Now())
	if err != nil {
		kit.Logger.Error("客户端配置 nonce 存储失败", zap.Error(err))
		kit.SystemError(c)
		return
	}
	if !stored {
		kit.NonceUsed(c)
		return
	}

	// ========== 第3层：构建响应 ==========

	latestVersion, _ := core.GetLatestVersion(appID)
	applyClientConfigVersionPolicy(config, versionInfo, latestVersion)

	c.JSON(http.StatusOK, gin.H{
		"code":    100,
		"message": "success",
		"data":    config,
	})
}

func publicClientConfigParamError(c *gin.Context, zhField, enField string) {
	kit.BusinessErrorTemplate(c, kit.CodeParamError, "缺少%s", "Missing %s", kit.LocalizedArg(zhField, enField))
}

func ClientServiceStatus(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	if app == nil {
		kit.AppAuthFailed(c)
		return
	}

	allowed, errMsg := checkRateLimit(c, 200*time.Millisecond, 20)
	if !allowed {
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	available := app.Status == "active"
	message := "服务可用"
	if !available {
		message = "应用当前不可用"
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 100,
		"data": gin.H{
			"available":             available,
			"maintenance":           false,
			"message":               message,
			"app_status":            app.Status,
			"server_time":           time.Now().Unix(),
			"heartbeat_interval":    app.HeartbeatInterval,
			"version":               app.Version,
			"min_version":           app.MinVersion,
			"force_update":          app.ForceUpdate,
			"auth_capabilities_api": "/client/auth/capabilities",
			"version_check_api":     "/client/version",
		},
	})
}
