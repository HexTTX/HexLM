/******************************************************************************
 *  File: api/client_login_audit.go
 *  Description: HTTP API handlers for client / login / audit, providing clientLoginAuditRecorder
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-27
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
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"go.uber.org/zap"
)

type clientLoginAuditRecorder struct {
	authService   *services.ClientAuthService
	appID         string
	ip            string
	userAgent     string
	deviceInfo    string
	clientIP      string
	clientVersion string
	loginMethod   string
}

func (r clientLoginAuditRecorder) input(userID, username, deviceID, status, errorMsg string) services.LoginLogInput {
	return services.LoginLogInput{
		AppID:         r.appID,
		UserID:        userID,
		Username:      username,
		DeviceID:      deviceID,
		IP:            r.ip,
		UserAgent:     r.userAgent,
		DeviceInfo:    r.deviceInfo,
		ClientIP:      r.clientIP,
		ClientVersion: r.clientVersion,
		LoginMethod:   r.loginMethod,
		Status:        status,
		ErrorMsg:      errorMsg,
	}
}

func (r clientLoginAuditRecorder) record(userID, username, deviceID, status, errorMsg string) {
	CreateLoginLogWithService(r.authService, r.input(userID, username, deviceID, status, errorMsg))
}

func (r clientLoginAuditRecorder) recordWithSQLiteWriteAdmissionHeld(userID, username, deviceID, status, errorMsg string) {
	if err := CreateLoginLogWithServiceAndSQLiteWriteAdmissionHeld(r.authService, r.input(userID, username, deviceID, status, errorMsg)); err != nil {
		kit.Logger.Warn("failed to persist client login audit log with admission held", zap.Error(err))
	}
}
