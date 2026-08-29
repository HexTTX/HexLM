/******************************************************************************
 *  File: internal/services/system_webhook_error.go
 *  Description: Business service for system / webhook, providing webhookDispatchErrorKind and related types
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

package services

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"syscall"
)

type webhookDispatchErrorKind string

const (
	webhookDispatchErrorKindConfigParse               webhookDispatchErrorKind = "config_parse"
	webhookDispatchErrorKindConfigGenericURL          webhookDispatchErrorKind = "config_generic_url"
	webhookDispatchErrorKindConfigTelegramCredentials webhookDispatchErrorKind = "config_telegram_credentials"
	webhookDispatchErrorKindConfigWebhookURL          webhookDispatchErrorKind = "config_webhook_url"
	webhookDispatchErrorKindConfigDiscordAPIBase      webhookDispatchErrorKind = "config_discord_api_base"
	webhookDispatchErrorKindConfigBarkTarget          webhookDispatchErrorKind = "config_bark_target"
	webhookDispatchErrorKindConfigMatrixCredentials   webhookDispatchErrorKind = "config_matrix_credentials" // #nosec G101 -- error kind label, not a credential.
	webhookDispatchErrorKindConfigUnsupportedProvider webhookDispatchErrorKind = "config_unsupported_provider"
	webhookDispatchErrorKindConfigRequestBuild        webhookDispatchErrorKind = "config_request_build"
	webhookDispatchErrorKindTargetInvalidURL          webhookDispatchErrorKind = "target_invalid_url"
	webhookDispatchErrorKindTargetUnsupportedScheme   webhookDispatchErrorKind = "target_unsupported_scheme"
	webhookDispatchErrorKindTargetUserInfo            webhookDispatchErrorKind = "target_user_info"
	webhookDispatchErrorKindTargetPrivateAddress      webhookDispatchErrorKind = "target_private_address"
	webhookDispatchErrorKindTargetNoResolvedAddress   webhookDispatchErrorKind = "target_no_resolved_address"
	webhookDispatchErrorKindDNS                       webhookDispatchErrorKind = "dns"
	webhookDispatchErrorKindHTTPStatus                webhookDispatchErrorKind = "http_status"
)

type webhookDispatchError struct {
	kind  webhookDispatchErrorKind
	cause error
}

type webhookLocalizedError struct {
	message string
	cause   error
}

const (
	webhookMessageInvalidURL        = "渠道地址格式无效，请填写完整的 HTTP 或 HTTPS 地址。"
	webhookMessageUnsupportedScheme = "渠道地址仅支持 HTTP 或 HTTPS。"
	webhookMessageUserInfo          = "渠道地址不得包含用户名或密码。"
	webhookMessagePrivateAddress    = "API 地址不安全，疑似劫持，请检查后重试"
	webhookMessageNoResolvedAddress = "渠道地址未解析到可用公网 IP，请检查 DNS 或代理配置。"
	webhookMessageDNS               = "无法解析渠道域名，请检查 DNS、域名或代理配置。"
	webhookMessageAuthFailure       = "渠道认证或权限校验失败，请检查 Token、密钥或机器人权限。"
	webhookTransportTimeoutMessage  = "连接渠道超时，请检查网络或代理配置。"
	webhookTransportDNSMessage      = "无法解析渠道域名，请检查 DNS、域名或代理配置。"
	webhookTransportTLSMessage      = "渠道 TLS 证书校验或握手失败，请检查证书和代理配置。"
	webhookTransportRefusedMessage  = "渠道服务拒绝连接，请检查地址、端口或服务状态。"
	webhookTransportGenericMessage  = "无法连接渠道服务，请检查服务器网络或代理配置。"
	webhookUnsafePrivateDetail      = "unsafe webhook target: private address"
)

func (e *webhookDispatchError) Error() string {
	if e == nil || e.cause == nil {
		return string(e.kind)
	}
	return e.cause.Error()
}

func (e *webhookDispatchError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

func (e *webhookLocalizedError) Error() string {
	if e == nil {
		return ""
	}
	return e.message
}

func (e *webhookLocalizedError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

func newWebhookDispatchError(kind webhookDispatchErrorKind, cause error) error {
	return &webhookDispatchError{kind: kind, cause: cause}
}

func newWebhookLocalizedError(err error, statusCode int) error {
	if err == nil {
		err = ErrWebhookDispatchFailed
	}
	return &webhookLocalizedError{
		message: webhookLocalizedErrorMessage(err, statusCode),
		cause:   err,
	}
}

func newWebhookDispatchConfigError(kind webhookDispatchErrorKind, detail string) error {
	return newWebhookDispatchError(kind, fmt.Errorf("%w: %s", ErrWebhookDispatchConfig, detail))
}

func newWebhookTargetError(kind webhookDispatchErrorKind, detail string) error {
	return newWebhookDispatchError(kind, errors.New(detail))
}

func webhookLocalizedErrorMessage(err error, statusCode int) string {
	if kind, ok := webhookDispatchErrorKindOf(err); ok {
		if message, ok := webhookLocalizedDispatchMessage(kind, statusCode); ok {
			return message
		}
	}

	if statusCode >= 400 {
		return webhookHTTPStatusErrorMessage(statusCode)
	}
	if message := webhookDiagnosticErrorMessage(err); message != "" {
		return message
	}
	return webhookTransportErrorMessage(err)
}

func webhookLocalizedDispatchMessage(kind webhookDispatchErrorKind, statusCode int) (string, bool) {
	if kind == webhookDispatchErrorKindHTTPStatus {
		return webhookHTTPStatusErrorMessage(statusCode), true
	}
	message, ok := webhookLocalizedMessagesByKind[kind]
	return message, ok
}

func webhookDiagnosticErrorMessage(err error) string {
	if err == nil {
		return ""
	}
	message := strings.ToLower(err.Error())
	for _, rule := range webhookDiagnosticMessageRules {
		if strings.Contains(message, rule.fragment) {
			return rule.message
		}
	}
	return ""
}

func webhookTransportErrorMessage(err error) string {
	if errors.Is(err, context.DeadlineExceeded) || isWebhookTimeoutError(err) {
		return webhookTransportTimeoutMessage
	}
	if isWebhookDNSError(err) {
		return webhookTransportDNSMessage
	}
	if isWebhookTLSError(err) {
		return webhookTransportTLSMessage
	}
	if errors.Is(err, syscall.ECONNREFUSED) {
		return webhookTransportRefusedMessage
	}
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "connection refused") {
		return webhookTransportRefusedMessage
	}
	return webhookTransportGenericMessage
}

func webhookDispatchErrorKindOf(err error) (webhookDispatchErrorKind, bool) {
	var dispatchError *webhookDispatchError
	if errors.As(err, &dispatchError) && dispatchError != nil {
		return dispatchError.kind, true
	}
	return "", false
}

func webhookHTTPStatusErrorMessage(statusCode int) string {
	if message, ok := webhookHTTPStatusMessages[statusCode]; ok {
		return message
	}
	if statusCode >= 500 && statusCode <= 599 {
		return "渠道服务暂时异常，请稍后重试。"
	}
	return "渠道返回 HTTP 状态异常，请查看第三方响应原文。"
}

var webhookLocalizedMessagesByKind = map[webhookDispatchErrorKind]string{ // #nosec G101 -- localized user-facing messages, not credentials
	webhookDispatchErrorKindConfigParse:               "渠道配置格式无效，请重新保存该渠道配置。",
	webhookDispatchErrorKindConfigGenericURL:          "通用钩子地址不能为空。",
	webhookDispatchErrorKindConfigTelegramCredentials: "Telegram Bot Token 和 Chat ID 不能为空。",
	webhookDispatchErrorKindConfigWebhookURL:          "Webhook 地址不能为空。",
	webhookDispatchErrorKindConfigDiscordAPIBase:      "Discord API 地址格式无效。",
	webhookDispatchErrorKindConfigBarkTarget:          "Bark 服务地址或设备 Key 无效。",
	webhookDispatchErrorKindConfigMatrixCredentials:   "Matrix 服务器地址、房间 ID 和访问令牌不能为空。",
	webhookDispatchErrorKindConfigUnsupportedProvider: "不支持的钩子渠道。",
	webhookDispatchErrorKindConfigRequestBuild:        "渠道请求构建失败，请检查渠道配置。",
	webhookDispatchErrorKindTargetInvalidURL:          webhookMessageInvalidURL,
	webhookDispatchErrorKindTargetUnsupportedScheme:   webhookMessageUnsupportedScheme,
	webhookDispatchErrorKindTargetUserInfo:            webhookMessageUserInfo,
	webhookDispatchErrorKindTargetPrivateAddress:      webhookMessagePrivateAddress,
	webhookDispatchErrorKindTargetNoResolvedAddress:   webhookMessageNoResolvedAddress,
	webhookDispatchErrorKindDNS:                       webhookMessageDNS,
}

var webhookDiagnosticMessageRules = []struct {
	fragment string
	message  string
}{
	{fragment: "private address", message: webhookMessagePrivateAddress},
	{fragment: "no resolved address", message: webhookMessageNoResolvedAddress},
	{fragment: "resolve webhook target", message: webhookMessageDNS},
	{fragment: "no such host", message: webhookMessageDNS},
	{fragment: "timeout", message: webhookTransportTimeoutMessage},
	{fragment: "unsupported scheme", message: webhookMessageUnsupportedScheme},
	{fragment: "user info is not allowed", message: webhookMessageUserInfo},
	{fragment: "invalid url", message: webhookMessageInvalidURL},
	{fragment: "invalid webhook dispatch config", message: "渠道配置无效，请检查渠道配置。"},
}

var webhookHTTPStatusMessages = map[int]string{
	400: "渠道返回 HTTP 400，请检查请求参数或消息格式。",
	401: webhookMessageAuthFailure,
	403: webhookMessageAuthFailure,
	404: "渠道地址不存在，请检查 Webhook 地址或 API 路径。",
	408: "渠道响应超时，请稍后重试。",
	413: "渠道拒绝了过大的消息，请缩短消息内容。",
	429: "渠道请求过于频繁，请稍后重试。",
}

func isWebhookTimeoutError(err error) bool {
	var netError net.Error
	return errors.As(err, &netError) && netError.Timeout()
}

func isWebhookDNSError(err error) bool {
	var dnsError *net.DNSError
	return errors.As(err, &dnsError)
}

func isWebhookTLSError(err error) bool {
	var certificateError x509.UnknownAuthorityError
	if errors.As(err, &certificateError) {
		return true
	}
	var verificationError *tls.CertificateVerificationError
	if errors.As(err, &verificationError) {
		return true
	}
	return strings.Contains(strings.ToLower(err.Error()), "tls handshake")
}

var (
	webhookDiagnosticURLPattern               = regexp.MustCompile(`(?i)https?://[^\s"'<>]+`)
	webhookDiagnosticUnicodeEscapePattern     = regexp.MustCompile(`(?i)\\u[0-9a-f]{4}`)
	webhookDiagnosticJSONAuthorizationPattern = regexp.MustCompile(`(?i)("authorization"\s*:\s*")(?:(?:bearer|basic)\s+)?[^"]*(")`)
	webhookDiagnosticAuthorizationPattern     = regexp.MustCompile(`(?i)(authorization\s*:\s*(?:bearer|basic)\s+)[^\s,;"'}]+`)
	webhookDiagnosticSecretPattern            = regexp.MustCompile(`(?i)("?(?:authorization|x[_-]?api[_-]?key|(?:api|client|access|refresh|bot|device|private|signing|webhook)[_-]?(?:token|secret|key|password|credential|signature)|token|secret|sign|timestamp|device[_-]?key|access[_-]?token|password|private[_-]?key)"?\s*[:=]\s*"?)([^\s,;"'}&]+)`)
	webhookHistoricHTTPStatusPattern          = regexp.MustCompile(`(?i)\b(?:http(?:\s+status)?|status)\s*[:=]?\s*([45][0-9]{2})\b`)
)

// sanitizedWebhookError preserves errors.Is/errors.As matching while keeping
// credentials and endpoint paths out of the diagnostic string.
type sanitizedWebhookError struct {
	err error
}

func (e sanitizedWebhookError) Error() string {
	if e.err == nil {
		return ""
	}
	return sanitizeWebhookDiagnosticText(e.err.Error())
}

func (e sanitizedWebhookError) Unwrap() error { return e.err }

func sanitizeWebhookDiagnosticText(value string) string {
	value = webhookDiagnosticUnicodeEscapePattern.ReplaceAllStringFunc(value, func(escaped string) string {
		codePoint, err := strconv.ParseInt(escaped[2:], 16, 32)
		if err != nil {
			return escaped
		}
		return string(rune(codePoint))
	})
	for strings.Contains(value, `\/`) {
		value = strings.ReplaceAll(value, `\/`, "/")
	}
	value = webhookDiagnosticURLPattern.ReplaceAllStringFunc(value, sanitizeWebhookDiagnosticURL)
	value = webhookDiagnosticJSONAuthorizationPattern.ReplaceAllString(value, "${1}****${2}")
	value = webhookDiagnosticAuthorizationPattern.ReplaceAllString(value, "${1}****")
	return webhookDiagnosticSecretPattern.ReplaceAllString(value, "${1}****")
}

func sanitizeWebhookDiagnosticURL(rawURL string) string {
	parsedURL, err := url.Parse(rawURL)
	if err != nil || parsedURL.Scheme == "" || parsedURL.Host == "" {
		return "[已脱敏地址]"
	}
	return parsedURL.Scheme + "://" + parsedURL.Host + "/****"
}

func webhookStoredErrorMessage(value string, statusCode int) string {
	if value == "" || isWebhookLocalizedErrorMessage(value) {
		return value
	}
	if statusCode == 0 {
		if matches := webhookHistoricHTTPStatusPattern.FindStringSubmatch(value); len(matches) == 2 {
			statusCode, _ = strconv.Atoi(matches[1])
		}
	}
	return webhookLocalizedErrorMessage(errors.New(value), statusCode)
}

func isWebhookLocalizedErrorMessage(value string) bool {
	_, ok := webhookLocalizedErrorMessages[value]
	return ok
}

var webhookLocalizedErrorMessages = map[string]struct{}{
	"通用钩子地址不能为空。":                        {},
	"Telegram Bot Token 和 Chat ID 不能为空。": {},
	"Webhook 地址不能为空。":                    {},
	"Discord API 地址格式无效。":                {},
	"Bark 服务地址或设备 Key 无效。":               {},
	"Matrix 服务器地址、房间 ID 和访问令牌不能为空。":      {},
	"不支持的钩子渠道。":                          {},
	"渠道请求构建失败，请检查渠道配置。":                  {},
	"渠道配置格式无效，请重新保存该渠道配置。":               {},
	"渠道配置无效，请检查渠道配置。":                    {},
	webhookMessageInvalidURL:             {},
	webhookMessageUnsupportedScheme:      {},
	webhookMessageUserInfo:               {},
	webhookMessagePrivateAddress:         {},
	webhookMessageNoResolvedAddress:      {},
	webhookMessageDNS:                    {},
	webhookTransportTimeoutMessage:       {},
	webhookTransportTLSMessage:           {},
	webhookTransportRefusedMessage:       {},
	"无法连接渠道服务，请检查服务器网络或代理配置。":            {},
	"渠道返回 HTTP 400，请检查请求参数或消息格式。":        {},
	webhookMessageAuthFailure:            {},
	"渠道地址不存在，请检查 Webhook 地址或 API 路径。":    {},
	"渠道响应超时，请稍后重试。":                      {},
	"渠道拒绝了过大的消息，请缩短消息内容。":                {},
	"渠道请求过于频繁，请稍后重试。":                    {},
	"渠道服务暂时异常，请稍后重试。":                    {},
	"渠道返回 HTTP 状态异常，请查看第三方响应原文。":         {},
}
