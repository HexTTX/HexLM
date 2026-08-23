/******************************************************************************
 *  File: internal/kit/error_registry.go
 *  Description: Shared utilities for error registry, providing ErrorDefinition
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

package kit

import "hexlm/internal/i18n"

// ErrorDefinition describes the stable, localizable contract for an error code.
type ErrorDefinition struct {
	Code       ErrorCode
	Key        string
	Zh         string
	En         string
	HTTPStatus int
	Reason     string
}

var errorRegistry = map[ErrorCode]ErrorDefinition{
	CodeSuccess:          {CodeSuccess, "success", "成功", "Success", ErrorCodeToHTTPStatus(CodeSuccess), "SUCCESS"},
	CodeParamError:       {CodeParamError, "invalid_params", "参数错误", "Invalid parameters", ErrorCodeToHTTPStatus(CodeParamError), ReasonInvalidParams},
	CodeSystemError:      {CodeSystemError, "system_error", "系统错误", "System error", ErrorCodeToHTTPStatus(CodeSystemError), ReasonSystemError},
	CodeNotFound:         {CodeNotFound, "not_found", "资源不存在", "Resource not found", ErrorCodeToHTTPStatus(CodeNotFound), ReasonNotFound},
	CodeForbidden:        {CodeForbidden, "forbidden", "无权限访问", "Access denied", ErrorCodeToHTTPStatus(CodeForbidden), ReasonForbidden},
	CodeConflict:         {CodeConflict, "conflict", "资源冲突", "Resource conflict", ErrorCodeToHTTPStatus(CodeConflict), ReasonConflict},
	CodeSignFailed:       {CodeSignFailed, "sign_failed", "签名验证失败", "Signature verification failed", ErrorCodeToHTTPStatus(CodeSignFailed), "SIGN_FAILED"},
	CodeAppNotExist:      {CodeAppNotExist, "app_not_exist", "应用不存在或已禁用", "Application not found or disabled", ErrorCodeToHTTPStatus(CodeAppNotExist), "APP_NOT_EXIST"},
	CodeAppAuthFailed:    {CodeAppAuthFailed, "app_auth_failed", "应用认证失败", "Application authentication failed", ErrorCodeToHTTPStatus(CodeAppAuthFailed), ReasonAppAuthFailed},
	CodeRateLimited:      {CodeRateLimited, "rate_limited", "请求过于频繁", "Too many requests", ErrorCodeToHTTPStatus(CodeRateLimited), "RATE_LIMITED"},
	CodeVersionNotExist:  {CodeVersionNotExist, "version_not_exist", "版本不存在", "Version not found", ErrorCodeToHTTPStatus(CodeVersionNotExist), "VERSION_NOT_EXIST"},
	CodeVersionDisabled:  {CodeVersionDisabled, "version_disabled", "版本已停用", "Version disabled", ErrorCodeToHTTPStatus(CodeVersionDisabled), "VERSION_DISABLED"},
	CodeNonceUsed:        {CodeNonceUsed, "nonce_used", "请求已被使用", "Request already used", ErrorCodeToHTTPStatus(CodeNonceUsed), "NONCE_USED"},
	CodeTimestampExpired: {CodeTimestampExpired, "timestamp_expired", "时间戳已过期", "Timestamp expired", ErrorCodeToHTTPStatus(CodeTimestampExpired), "TIMESTAMP_EXPIRED"},
	CodeRequestTooLarge:  {CodeRequestTooLarge, "request_too_large", "请求体过大", "Request body too large", ErrorCodeToHTTPStatus(CodeRequestTooLarge), "REQUEST_TOO_LARGE"},

	CodeUserNotLogin:            {CodeUserNotLogin, "user_not_login", "用户未登录", "User not logged in", ErrorCodeToHTTPStatus(CodeUserNotLogin), ReasonUserNotLogin},
	CodeUsernameOrPasswordError: {CodeUsernameOrPasswordError, "username_password_error", "用户名或密码错误", "Invalid username or password", ErrorCodeToHTTPStatus(CodeUsernameOrPasswordError), ReasonUsernameOrPassword},
	CodeOldPasswordIncorrect:    {CodeOldPasswordIncorrect, "old_password_incorrect", "旧密码不正确", "Old password is incorrect", ErrorCodeToHTTPStatus(CodeOldPasswordIncorrect), ReasonOldPasswordWrong},
	CodeAccountLocked:           {CodeAccountLocked, "account_locked", "账号已被锁定", "Account is locked", ErrorCodeToHTTPStatus(CodeAccountLocked), ReasonAccountLocked},
	CodeAccountDisabled:         {CodeAccountDisabled, "account_disabled", "账号已被禁用", "Account is disabled", ErrorCodeToHTTPStatus(CodeAccountDisabled), ReasonAccountDisabled},
	CodeTokenExpired:            {CodeTokenExpired, "token_expired", "登录已过期", "Login expired", ErrorCodeToHTTPStatus(CodeTokenExpired), ReasonTokenExpired},
	CodeTokenInvalid:            {CodeTokenInvalid, "token_invalid", "无效的登录凭证", "Invalid credential", ErrorCodeToHTTPStatus(CodeTokenInvalid), ReasonTokenInvalid},
	CodeSessionExpired:          {CodeSessionExpired, "session_expired", "会话无效或已过期", "Session invalid or expired", ErrorCodeToHTTPStatus(CodeSessionExpired), "SESSION_EXPIRED"},
	CodeAccountExpired:          {CodeAccountExpired, "account_expired", "账号已过期", "Account expired", ErrorCodeToHTTPStatus(CodeAccountExpired), "ACCOUNT_EXPIRED"},
	CodeRegisterDisabled:        {CodeRegisterDisabled, "register_disabled", "注册功能已关闭", "Registration disabled", ErrorCodeToHTTPStatus(CodeRegisterDisabled), "REGISTER_DISABLED"},
	CodeLoginDisabled:           {CodeLoginDisabled, "login_disabled", "登录方式未启用", "Login method disabled", ErrorCodeToHTTPStatus(CodeLoginDisabled), "LOGIN_DISABLED"},
	CodeResetDailyLimit:         {CodeResetDailyLimit, "reset_daily_limit", "今日重置次数已达上限", "Daily reset limit reached", ErrorCodeToHTTPStatus(CodeResetDailyLimit), "RESET_DAILY_LIMIT"},
	CodeNoVerificationMethod:    {CodeNoVerificationMethod, "no_verification_method", "无可用的验证方式", "No verification method available", ErrorCodeToHTTPStatus(CodeNoVerificationMethod), "NO_VERIFICATION_METHOD"},

	CodeDeviceBanned:        {CodeDeviceBanned, "device_banned", "设备已被封禁", "Device is banned", ErrorCodeToHTTPStatus(CodeDeviceBanned), ReasonDeviceBanned},
	CodeDeviceCheckFailed:   {CodeDeviceCheckFailed, "device_check_failed", "设备检查失败", "Device check failed", ErrorCodeToHTTPStatus(CodeDeviceCheckFailed), ReasonDeviceCheckFailed},
	CodeDeviceLimitExceeded: {CodeDeviceLimitExceeded, "device_limit_exceeded", "设备数量超限", "Device limit exceeded", ErrorCodeToHTTPStatus(CodeDeviceLimitExceeded), "DEVICE_LIMIT_EXCEEDED"},
	CodeDeviceBound:         {CodeDeviceBound, "device_bound", "设备已被绑定", "Device already bound", ErrorCodeToHTTPStatus(CodeDeviceBound), "DEVICE_BOUND"},
	CodeDeviceMismatch:      {CodeDeviceMismatch, "device_mismatch", "设备不匹配", "Device mismatch", ErrorCodeToHTTPStatus(CodeDeviceMismatch), ReasonDeviceMismatch},
	CodeDeviceNotBound:      {CodeDeviceNotBound, "device_not_bound", "未绑定设备", "Device not bound", ErrorCodeToHTTPStatus(CodeDeviceNotBound), "DEVICE_NOT_BOUND"},

	CodeAccountNotExist:        {CodeAccountNotExist, "account_not_exist", "账号不存在", "Account not found", ErrorCodeToHTTPStatus(CodeAccountNotExist), ReasonAccountNotExist},
	CodeAccountAlreadyExist:    {CodeAccountAlreadyExist, "account_exists", "账号已存在", "Account already exists", ErrorCodeToHTTPStatus(CodeAccountAlreadyExist), ReasonAccountExists},
	CodeEmailAlreadyRegistered: {CodeEmailAlreadyRegistered, "email_registered", "邮箱已注册", "Email already registered", ErrorCodeToHTTPStatus(CodeEmailAlreadyRegistered), ReasonEmailRegistered},
	CodePhoneAlreadyRegistered: {CodePhoneAlreadyRegistered, "phone_registered", "手机号已注册", "Phone already registered", ErrorCodeToHTTPStatus(CodePhoneAlreadyRegistered), ReasonPhoneRegistered},
	CodeEmailOrPhoneNotExist:   {CodeEmailOrPhoneNotExist, "email_or_phone_not_exist", "邮箱/手机不存在", "Email or phone not found", ErrorCodeToHTTPStatus(CodeEmailOrPhoneNotExist), ReasonEmailOrPhoneNotExist},
	CodeCannotTransferToSelf:   {CodeCannotTransferToSelf, "cannot_transfer_to_self", "不能转赠给自己", "Cannot transfer to yourself", ErrorCodeToHTTPStatus(CodeCannotTransferToSelf), ReasonTransferToSelf},
	CodeUserNotExist:           {CodeUserNotExist, "user_not_exist", "用户不存在", "User not found", ErrorCodeToHTTPStatus(CodeUserNotExist), "USER_NOT_EXIST"},
	CodeEmailNotBound:          {CodeEmailNotBound, "email_not_bound", "未绑定邮箱", "Email not bound", ErrorCodeToHTTPStatus(CodeEmailNotBound), "EMAIL_NOT_BOUND"},
	CodePhoneNotBound:          {CodePhoneNotBound, "phone_not_bound", "未绑定手机号", "Phone not bound", ErrorCodeToHTTPStatus(CodePhoneNotBound), "PHONE_NOT_BOUND"},
	CodeTransferTargetNotExist: {CodeTransferTargetNotExist, "transfer_target_not_exist", "转赠对象不存在", "Transfer target not found", ErrorCodeToHTTPStatus(CodeTransferTargetNotExist), "TRANSFER_TARGET_NOT_EXIST"},
	CodeTransferTargetBanned:   {CodeTransferTargetBanned, "transfer_target_banned", "转赠对象已被封禁", "Transfer target is banned", ErrorCodeToHTTPStatus(CodeTransferTargetBanned), "TRANSFER_TARGET_BANNED"},

	CodeCardNotExist:       {CodeCardNotExist, "card_not_exist", "卡密不存在", "Card not found", ErrorCodeToHTTPStatus(CodeCardNotExist), ReasonCardNotExist},
	CodeCardAlreadyUsed:    {CodeCardAlreadyUsed, "card_used", "卡密已使用", "Card already used", ErrorCodeToHTTPStatus(CodeCardAlreadyUsed), ReasonCardUsed},
	CodeCardExpired:        {CodeCardExpired, "card_expired", "卡密已过期", "Card expired", ErrorCodeToHTTPStatus(CodeCardExpired), ReasonCardExpired},
	CodeCardTypeMismatch:   {CodeCardTypeMismatch, "card_type_mismatch", "卡密类型不匹配", "Card type mismatch", ErrorCodeToHTTPStatus(CodeCardTypeMismatch), "CARD_TYPE_MISMATCH"},
	CodeCardInvalid:        {CodeCardInvalid, "card_invalid", "卡密无效", "Card invalid", ErrorCodeToHTTPStatus(CodeCardInvalid), ReasonCardDisabled},
	CodeCardNotForRecharge: {CodeCardNotForRecharge, "card_not_for_recharge", "卡密不支持充值", "Card cannot be used for recharge", ErrorCodeToHTTPStatus(CodeCardNotForRecharge), "CARD_NOT_FOR_RECHARGE"},

	CodeVerificationCodeError:       {CodeVerificationCodeError, "code_error", "验证码错误", "Invalid verification code", ErrorCodeToHTTPStatus(CodeVerificationCodeError), ReasonCodeError},
	CodeVerificationCodeExpired:     {CodeVerificationCodeExpired, "code_expired", "验证码已过期", "Verification code expired", ErrorCodeToHTTPStatus(CodeVerificationCodeExpired), ReasonCodeExpired},
	CodeVerificationCodeTooFrequent: {CodeVerificationCodeTooFrequent, "code_too_frequent", "验证码发送过于频繁", "Verification code sent too frequently", ErrorCodeToHTTPStatus(CodeVerificationCodeTooFrequent), ReasonCodeTooFrequent},
	CodeResetTokenInvalid:           {CodeResetTokenInvalid, "reset_token_invalid", "重置令牌无效", "Reset token invalid", ErrorCodeToHTTPStatus(CodeResetTokenInvalid), "RESET_TOKEN_INVALID"},
	CodeResetTokenExpired:           {CodeResetTokenExpired, "reset_token_expired", "重置令牌已过期", "Reset token expired", ErrorCodeToHTTPStatus(CodeResetTokenExpired), "RESET_TOKEN_EXPIRED"},
	CodeVerificationDailyLimit:      {CodeVerificationDailyLimit, "verification_daily_limit", "今日验证码次数已达上限", "Daily verification limit reached", ErrorCodeToHTTPStatus(CodeVerificationDailyLimit), "VERIFICATION_DAILY_LIMIT"},
	CodeSecurityAnswerWrong:         {CodeSecurityAnswerWrong, "security_answer_wrong", "密保答案错误", "Security answer incorrect", ErrorCodeToHTTPStatus(CodeSecurityAnswerWrong), "SECURITY_ANSWER_WRONG"},
	CodeVerificationSceneDisabled:   {CodeVerificationSceneDisabled, "verification_scene_disabled", "当前场景未启用验证码", "Verification is disabled for this scene", ErrorCodeToHTTPStatus(CodeVerificationSceneDisabled), "VERIFICATION_SCENE_DISABLED"},
	CodeEmailFormatError:            {CodeEmailFormatError, "email_format_error", "邮箱格式不正确", "Invalid email format", ErrorCodeToHTTPStatus(CodeEmailFormatError), "EMAIL_FORMAT_ERROR"},
	CodePhoneFormatError:            {CodePhoneFormatError, "phone_format_error", "手机号格式不正确", "Invalid phone format", ErrorCodeToHTTPStatus(CodePhoneFormatError), "PHONE_FORMAT_ERROR"},
	CodeEmailVerifyDisabled:         {CodeEmailVerifyDisabled, "email_verify_disabled", "邮箱验证码未启用", "Email verification disabled", ErrorCodeToHTTPStatus(CodeEmailVerifyDisabled), "EMAIL_VERIFY_DISABLED"},
	CodeSmsVerifyDisabled:           {CodeSmsVerifyDisabled, "sms_verify_disabled", "短信验证码未启用", "SMS verification disabled", ErrorCodeToHTTPStatus(CodeSmsVerifyDisabled), "SMS_VERIFY_DISABLED"},

	CodeOrderNotFound:    {CodeOrderNotFound, "order_not_found", "订单不存在", "Order not found", ErrorCodeToHTTPStatus(CodeOrderNotFound), ReasonOrderNotFound},
	CodeOrderExpired:     {CodeOrderExpired, "order_expired", "订单已过期", "Order expired", ErrorCodeToHTTPStatus(CodeOrderExpired), ReasonOrderExpired},
	CodeOrderAlreadyPaid: {CodeOrderAlreadyPaid, "order_paid", "订单已支付", "Order already paid", ErrorCodeToHTTPStatus(CodeOrderAlreadyPaid), ReasonOrderAlreadyPaid},
	CodeOrderCancelled:   {CodeOrderCancelled, "order_cancelled", "订单已取消", "Order cancelled", ErrorCodeToHTTPStatus(CodeOrderCancelled), ReasonOrderCancelled},
	CodePaymentFailed:    {CodePaymentFailed, "payment_failed", "支付失败", "Payment failed", ErrorCodeToHTTPStatus(CodePaymentFailed), ReasonPaymentFailed},
	CodeRefundFailed:     {CodeRefundFailed, "refund_failed", "退款失败", "Refund failed", ErrorCodeToHTTPStatus(CodeRefundFailed), ReasonRefundFailed},

	CodeAmountTooSmall:       {CodeAmountTooSmall, "amount_too_small", "支付金额低于最小限额", "Amount below minimum limit", ErrorCodeToHTTPStatus(CodeAmountTooSmall), ReasonAmountTooSmall},
	CodeAmountTooLarge:       {CodeAmountTooLarge, "amount_too_large", "支付金额超过单笔限额", "Amount exceeds maximum limit", ErrorCodeToHTTPStatus(CodeAmountTooLarge), ReasonAmountTooLarge},
	CodeDailyLimitExceeded:   {CodeDailyLimitExceeded, "daily_limit_exceeded", "已超过每日支付限额", "Daily limit exceeded", ErrorCodeToHTTPStatus(CodeDailyLimitExceeded), ReasonDailyLimitExceeded},
	CodeChannelLimitExceeded: {CodeChannelLimitExceeded, "channel_limit_exceeded", "支付渠道已达每日限额", "Channel daily limit exceeded", ErrorCodeToHTTPStatus(CodeChannelLimitExceeded), ReasonChannelLimitExceeded},

	CodeInsufficientBalance:     {CodeInsufficientBalance, "balance_insufficient", "余额不足", "Insufficient balance", ErrorCodeToHTTPStatus(CodeInsufficientBalance), ReasonBalanceInsufficient},
	CodeTrialLimitReached:       {CodeTrialLimitReached, "trial_limit_reached", "试用次数已达上限", "Trial limit reached", ErrorCodeToHTTPStatus(CodeTrialLimitReached), ReasonTrialLimitReached},
	CodeRechargeFailed:          {CodeRechargeFailed, "recharge_failed", "充值失败", "Recharge failed", ErrorCodeToHTTPStatus(CodeRechargeFailed), ReasonRechargeFailed},
	CodeDeliveryFailed:          {CodeDeliveryFailed, "delivery_failed", "发货失败", "Delivery failed", ErrorCodeToHTTPStatus(CodeDeliveryFailed), ReasonDeliveryFailed},
	CodeUnbindQuotaExhausted:    {CodeUnbindQuotaExhausted, "unbind_quota_exhausted", "解绑次数已用完", "Unbind quota exhausted", ErrorCodeToHTTPStatus(CodeUnbindQuotaExhausted), "UNBIND_QUOTA_EXHAUSTED"},
	CodeStorageQuotaExhausted:   {CodeStorageQuotaExhausted, "storage_quota_exhausted", "存储配额已用完", "Storage quota exhausted", ErrorCodeToHTTPStatus(CodeStorageQuotaExhausted), "STORAGE_QUOTA_EXHAUSTED"},
	CodeDataNotExist:            {CodeDataNotExist, "data_not_exist", "数据不存在", "Data not found", ErrorCodeToHTTPStatus(CodeDataNotExist), "DATA_NOT_EXIST"},
	CodeTransferFailed:          {CodeTransferFailed, "transfer_failed", "转赠失败", "Transfer failed", ErrorCodeToHTTPStatus(CodeTransferFailed), "TRANSFER_FAILED"},
	CodeDeductFailed:            {CodeDeductFailed, "deduct_failed", "扣费失败", "Deduction failed", ErrorCodeToHTTPStatus(CodeDeductFailed), "DEDUCT_FAILED"},
	CodeUnbindFailed:            {CodeUnbindFailed, "unbind_failed", "解绑失败", "Unbind failed", ErrorCodeToHTTPStatus(CodeUnbindFailed), "UNBIND_FAILED"},
	CodeTooFrequent:             {CodeTooFrequent, "too_frequent", "操作过于频繁", "Operation too frequent", ErrorCodeToHTTPStatus(CodeTooFrequent), "TOO_FREQUENT"},
	CodeVerifyFailed:            {CodeVerifyFailed, "verify_failed", "验证失败", "Verification failed", ErrorCodeToHTTPStatus(CodeVerifyFailed), "VERIFY_FAILED"},
	CodeSendFailed:              {CodeSendFailed, "send_failed", "发送失败", "Send failed", ErrorCodeToHTTPStatus(CodeSendFailed), "SEND_FAILED"},
	CodeDataSizeExceeded:        {CodeDataSizeExceeded, "data_size_exceeded", "数据超出大小限制", "Data size exceeded", ErrorCodeToHTTPStatus(CodeDataSizeExceeded), "DATA_SIZE_EXCEEDED"},
	CodeAccountNameNotExist:     {CodeAccountNameNotExist, "account_name_not_exist", "账号名称不存在", "Account name not found", ErrorCodeToHTTPStatus(CodeAccountNameNotExist), "ACCOUNT_NAME_NOT_EXIST"},
	CodeSecurityAnswerRequired:  {CodeSecurityAnswerRequired, "security_answer_required", "请提供密保答案", "Security answer required", ErrorCodeToHTTPStatus(CodeSecurityAnswerRequired), "SECURITY_ANSWER_REQUIRED"},
	CodeResetCodeInvalid:        {CodeResetCodeInvalid, "reset_code_invalid", "重置码错误或已过期", "Reset code invalid or expired", ErrorCodeToHTTPStatus(CodeResetCodeInvalid), "RESET_CODE_INVALID"},
	CodeUnsupportedVerification: {CodeUnsupportedVerification, "unsupported_verification", "不支持的验证方式", "Unsupported verification method", ErrorCodeToHTTPStatus(CodeUnsupportedVerification), "UNSUPPORTED_VERIFICATION"},
	CodeEmailPhoneNotExist:      {CodeEmailPhoneNotExist, "email_phone_not_exist", "邮箱/手机不存在", "Email or phone not found", ErrorCodeToHTTPStatus(CodeEmailPhoneNotExist), "EMAIL_PHONE_NOT_EXIST"},

	CodeSystemInitFailed:      {CodeSystemInitFailed, "system_init_failed", "系统初始化失败", "System initialization failed", ErrorCodeToHTTPStatus(CodeSystemInitFailed), ReasonSystemInitFailed},
	CodeConfigMismatch:        {CodeConfigMismatch, "config_mismatch", "配置不一致", "Configuration mismatch", ErrorCodeToHTTPStatus(CodeConfigMismatch), "CONFIG_MISMATCH"},
	CodeMaintenance:           {CodeMaintenance, "maintenance", "系统维护中", "System under maintenance", ErrorCodeToHTTPStatus(CodeMaintenance), ReasonMaintenance},
	CodeVersionTooLow:         {CodeVersionTooLow, "version_too_low", "版本过低，需要更新", "Version too low, update required", ErrorCodeToHTTPStatus(CodeVersionTooLow), ReasonVersionTooLow},
	CodeVersionConfigMismatch: {CodeVersionConfigMismatch, "version_config_mismatch", "版本配置不一致", "Version configuration mismatch", ErrorCodeToHTTPStatus(CodeVersionConfigMismatch), ReasonVersionMismatch},
	CodeConfigNotFound:        {CodeConfigNotFound, "config_not_found", "配置不存在", "Configuration not found", ErrorCodeToHTTPStatus(CodeConfigNotFound), "CONFIG_NOT_FOUND"},
}

// GetErrorDefinition returns the stable registry entry for an error code.
func GetErrorDefinition(code ErrorCode) (ErrorDefinition, bool) {
	def, ok := errorRegistry[code]
	return def, ok
}

// GetErrorRegistry returns a copy of the error-code registry.
func GetErrorRegistry() map[ErrorCode]ErrorDefinition {
	result := make(map[ErrorCode]ErrorDefinition, len(errorRegistry))
	for code, def := range errorRegistry {
		result[code] = def
	}
	return result
}

// GetErrorMessageForLocale renders the message for a code and locale.
func GetErrorMessageForLocale(code ErrorCode, locale i18n.Locale) string {
	def, ok := errorRegistry[code]
	if !ok {
		return GetErrorMessage(code)
	}
	if locale == i18n.LocaleEn {
		return def.En
	}
	return def.Zh
}

// GetErrorReason returns the stable machine-readable reason for a code.
func GetErrorReason(code ErrorCode) string {
	if def, ok := errorRegistry[code]; ok {
		return def.Reason
	}
	return "UNKNOWN_ERROR"
}
