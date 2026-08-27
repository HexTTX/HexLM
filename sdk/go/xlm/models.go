/******************************************************************************
 *  File: sdk/go/xlm/models.go
 *  Description: xlm module for models, providing XlmConfig and related types
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-06-28
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package xlm

type XlmConfig struct {
	BaseUrl        string
	AppId          string
	DeviceId       string
	DeviceInfo     string
	TimeoutMs      int
	EncryptionMode string
	ClientVersion  string
	SignKey        string
	VersionKey     string
	ConsultKey     string
}

const (
	ResultOk                   = 0
	ResultErrorInvalidArgument = 1
	ResultErrorHttp            = 2
	ResultErrorJson            = 3
	ResultErrorApi             = 4
	ResultErrorState           = 5
	ResultErrorInternal        = 100
)

type LoginRequest struct {
	Username string
	Password string
}

type Balance struct {
	BalanceTime       int
	BalancePoints     int
	HeartbeatInterval int
}

type HeartbeatStatus struct {
	ServerTime    int64
	SessionStatus string
	NextHeartbeat int
}

type AuthorizeRequest struct {
	Action      string
	FeatureCode string
	Quantity    int
	Reason      string
}

type AccessDecision struct {
	Allowed       bool
	Reason        string
	Message       string
	Action        string
	BillingMode   string
	BalanceTime   int
	BalancePoints int
	SessionStatus string
	FeatureCode   string
	Quantity      int
	ServerTime    int64
}

type RegisterRequest struct {
	Username         string
	Password         string
	Email            string
	Phone            string
	VerificationCode string
	DeviceId         string
	DeviceInfo       string
	ClientVersion    string
}

type ChangePasswordRequest struct {
	Username         string
	OldPassword      string
	NewPassword      string
	EmailOrPhone     string
	VerificationCode string
	DeviceId         string
	DeviceInfo       string
	ClientVersion    string
}

type ResetRequestInput struct {
	Username string
}

type VerifyResetInput struct {
	Username string
	Method   string
	Code     string
	Answer1  string
	Answer2  string
	DeviceId string
	CardCode string
}

type SetPasswordInput struct {
	Username    string
	ResetToken  string
	NewPassword string
}

type ErrorInfo struct {
	Result     int
	HttpStatus int
	ApiCode    int
	Category   string
	Message    string
}

type CloudEntry struct {
	Key       string `json:"key"`
	Size      int64  `json:"size"`
	UpdatedAt int64  `json:"updated_at"`
}
