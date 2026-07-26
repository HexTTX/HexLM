package api

import "hexlm/internal/services"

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
	CreateLoginLogWithServiceAndSQLiteWriteAdmissionHeld(r.authService, r.input(userID, username, deviceID, status, errorMsg))
}
