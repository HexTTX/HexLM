package api

import (
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"go.uber.org/zap"
)

type ClientDeviceSwitchRequest struct {
	AuthCode      string `json:"authCode" binding:"required"`
	Password      string `json:"password"`
	UnbindCard    string `json:"unbind_card"`
	DeviceID      string `json:"device_id" binding:"required"`
	DeviceInfo    string `json:"device_info"`
	ClientVersion string `json:"client_version"`
}

// ========== 试用限制检查 ==========

// CheckTrialLimit 检查试用限制
func CheckTrialLimit(app *models.App, deviceID, ip string) (bool, error) {
	return serviceProvider().ClientAuth().CheckTrialLimit(app, deviceID, ip)
}

// CreateTrialRecord 创建试用记录
func CreateTrialRecord(appID, deviceID, ip, username, email, phone string) error {
	return serviceProvider().ClientAuth().CreateTrialRecord(services.TrialRecordInput{
		AppID:    appID,
		DeviceID: deviceID,
		IP:       ip,
		Username: username,
		Email:    email,
		Phone:    phone,
	})
}

// ========== 注册日志记录 ==========

// CreateRegisterLog 创建注册日志
func CreateRegisterLog(appID, userID, username, email, phone, deviceID, ip, userAgent, deviceInfo, clientIP, clientVersion, status, errorMsg string) error {
	return serviceProvider().ClientAuth().CreateRegisterLog(services.RegisterLogInput{
		AppID:         appID,
		UserID:        userID,
		Username:      username,
		Email:         email,
		Phone:         phone,
		DeviceID:      deviceID,
		IP:            ip,
		UserAgent:     userAgent,
		DeviceInfo:    deviceInfo,
		ClientIP:      clientIP,
		ClientVersion: clientVersion,
		Status:        status,
		ErrorMsg:      errorMsg,
	})
}

// ========== 登录相关功能 ==========

// CreateLoginLog records an authentication audit event without changing the
// authentication response when audit persistence is temporarily unavailable.
func CreateLoginLog(appID, userID, username, deviceID, ip, userAgent, deviceInfo, clientIP, clientVersion, loginMethod, status, errorMsg string) {
	CreateLoginLogWithService(serviceProvider().ClientAuth(), appID, userID, username, deviceID, ip, userAgent, deviceInfo, clientIP, clientVersion, loginMethod, status, errorMsg)
}

func CreateLoginLogWithService(authService *services.ClientAuthService, appID, userID, username, deviceID, ip, userAgent, deviceInfo, clientIP, clientVersion, loginMethod, status, errorMsg string) {
	if err := authService.CreateLoginLog(services.LoginLogInput{
		AppID:         appID,
		UserID:        userID,
		Username:      username,
		DeviceID:      deviceID,
		IP:            ip,
		UserAgent:     userAgent,
		DeviceInfo:    deviceInfo,
		ClientIP:      clientIP,
		ClientVersion: clientVersion,
		LoginMethod:   loginMethod,
		Status:        status,
		ErrorMsg:      errorMsg,
	}); err != nil {
		kit.Logger.Warn("failed to persist client login audit log", zap.Error(err))
	}
}

// CreateLoginLogWithSQLiteWriteAdmissionHeld records a login audit entry in a
// caller-owned SQLite mutation permit.
func CreateLoginLogWithSQLiteWriteAdmissionHeld(appID, userID, username, deviceID, ip, userAgent, deviceInfo, clientIP, clientVersion, loginMethod, status, errorMsg string) {
	CreateLoginLogWithServiceAndSQLiteWriteAdmissionHeld(serviceProvider().ClientAuth(), appID, userID, username, deviceID, ip, userAgent, deviceInfo, clientIP, clientVersion, loginMethod, status, errorMsg)
}

func CreateLoginLogWithServiceAndSQLiteWriteAdmissionHeld(authService *services.ClientAuthService, appID, userID, username, deviceID, ip, userAgent, deviceInfo, clientIP, clientVersion, loginMethod, status, errorMsg string) {
	if err := authService.CreateLoginLogWithSQLiteWriteAdmissionHeld(services.LoginLogInput{
		AppID:         appID,
		UserID:        userID,
		Username:      username,
		DeviceID:      deviceID,
		IP:            ip,
		UserAgent:     userAgent,
		DeviceInfo:    deviceInfo,
		ClientIP:      clientIP,
		ClientVersion: clientVersion,
		LoginMethod:   loginMethod,
		Status:        status,
		ErrorMsg:      errorMsg,
	}); err != nil {
		kit.Logger.Warn("failed to persist client login audit log", zap.Error(err))
	}
}

// CheckDeviceBlacklist 检查设备是否在黑名单中
func CheckDeviceBlacklist(appID, deviceID string) (bool, error) {
	return serviceProvider().ClientAuth().CheckDeviceBlacklist(appID, deviceID)
}

// UnbindDeviceInternal 设备转绑（内部函数）
func UnbindDeviceInternal(user *models.LicenseUser, app *models.App, newDeviceID, unbindType string) error {
	return serviceProvider().ClientAuth().UnbindDeviceInternal(services.DeviceUnbindInput{
		App:         app,
		User:        user,
		NewDeviceID: newDeviceID,
		UnbindType:  unbindType,
	})
}

// CheckDeviceUnbindLimit 检查设备转绑次数限制
func CheckDeviceUnbindLimit(app *models.App, userID string) (bool, error) {
	return serviceProvider().ClientAuth().CheckDeviceUnbindLimit(services.DeviceUnbindLimitInput{
		App:    app,
		UserID: userID,
	})
}
