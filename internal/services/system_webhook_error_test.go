/******************************************************************************
 *  File: internal/services/system_webhook_error_test.go
 *  Description: Unit tests for system_webhook_error module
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
	"crypto/x509"
	"errors"
	"net"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWebhookLocalizedErrorMessage(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		statusCode int
		want       string
	}{
		{
			name: "malformed config",
			err:  webhookTestDispatchError(webhookDispatchErrorKindConfigParse),
			want: "渠道配置格式无效，请重新保存该渠道配置。",
		},
		{
			name: "generic webhook URL required",
			err:  webhookTestDispatchError(webhookDispatchErrorKindConfigGenericURL),
			want: "通用钩子地址不能为空。",
		},
		{
			name: "Telegram credentials required",
			err:  webhookTestDispatchError(webhookDispatchErrorKindConfigTelegramCredentials),
			want: "Telegram Bot Token 和 Chat ID 不能为空。",
		},
		{
			name: "Webhook URL required",
			err:  webhookTestDispatchError(webhookDispatchErrorKindConfigWebhookURL),
			want: "Webhook 地址不能为空。",
		},
		{
			name: "Discord API base invalid",
			err:  webhookTestDispatchError(webhookDispatchErrorKindConfigDiscordAPIBase),
			want: "Discord API 地址格式无效。",
		},
		{
			name: "Bark target invalid",
			err:  webhookTestDispatchError(webhookDispatchErrorKindConfigBarkTarget),
			want: "Bark 服务地址或设备 Key 无效。",
		},
		{
			name: "Matrix credentials required",
			err:  webhookTestDispatchError(webhookDispatchErrorKindConfigMatrixCredentials),
			want: "Matrix 服务器地址、房间 ID 和访问令牌不能为空。",
		},
		{
			name: "unsupported provider",
			err:  webhookTestDispatchError(webhookDispatchErrorKindConfigUnsupportedProvider),
			want: "不支持的钩子渠道。",
		},
		{
			name: "request construction failed",
			err:  webhookTestDispatchError(webhookDispatchErrorKindConfigRequestBuild),
			want: "渠道请求构建失败，请检查渠道配置。",
		},
		{
			name: "invalid target URL",
			err:  webhookTestDispatchError(webhookDispatchErrorKindTargetInvalidURL),
			want: "渠道地址格式无效，请填写完整的 HTTP 或 HTTPS 地址。",
		},
		{
			name: "unsupported target scheme",
			err:  webhookTestDispatchError(webhookDispatchErrorKindTargetUnsupportedScheme),
			want: "渠道地址仅支持 HTTP 或 HTTPS。",
		},
		{
			name: "target user info",
			err:  webhookTestDispatchError(webhookDispatchErrorKindTargetUserInfo),
			want: "渠道地址不得包含用户名或密码。",
		},
		{
			name: "unsafe private address",
			err:  webhookTestDispatchError(webhookDispatchErrorKindTargetPrivateAddress),
			want: "API 地址不安全，疑似劫持，请检查后重试",
		},
		{
			name: "target has no public address",
			err:  webhookTestDispatchError(webhookDispatchErrorKindTargetNoResolvedAddress),
			want: "渠道地址未解析到可用公网 IP，请检查 DNS 或代理配置。",
		},
		{
			name: "DNS lookup failure",
			err:  webhookTestDispatchError(webhookDispatchErrorKindDNS),
			want: "无法解析渠道域名，请检查 DNS、域名或代理配置。",
		},
		{
			name:       "bad request",
			err:        ErrWebhookDispatchFailed,
			statusCode: 400,
			want:       "渠道返回 HTTP 400，请检查请求参数或消息格式。",
		},
		{
			name:       "authentication failure",
			err:        ErrWebhookDispatchFailed,
			statusCode: 401,
			want:       "渠道认证或权限校验失败，请检查 Token、密钥或机器人权限。",
		},
		{
			name:       "not found",
			err:        ErrWebhookDispatchFailed,
			statusCode: 404,
			want:       "渠道地址不存在，请检查 Webhook 地址或 API 路径。",
		},
		{
			name:       "request timeout status",
			err:        ErrWebhookDispatchFailed,
			statusCode: 408,
			want:       "渠道响应超时，请稍后重试。",
		},
		{
			name:       "payload too large",
			err:        ErrWebhookDispatchFailed,
			statusCode: 413,
			want:       "渠道拒绝了过大的消息，请缩短消息内容。",
		},
		{
			name:       "rate limited",
			err:        ErrWebhookDispatchFailed,
			statusCode: 429,
			want:       "渠道请求过于频繁，请稍后重试。",
		},
		{
			name:       "upstream server failure",
			err:        ErrWebhookDispatchFailed,
			statusCode: 500,
			want:       "渠道服务暂时异常，请稍后重试。",
		},
		{
			name:       "other HTTP failure",
			err:        ErrWebhookDispatchFailed,
			statusCode: 451,
			want:       "渠道返回 HTTP 状态异常，请查看第三方响应原文。",
		},
		{
			name: "transport timeout",
			err:  context.DeadlineExceeded,
			want: "连接渠道超时，请检查网络或代理配置。",
		},
		{
			name: "standard DNS error",
			err:  &net.DNSError{Err: "no such host", Name: "example.test"},
			want: "无法解析渠道域名，请检查 DNS、域名或代理配置。",
		},
		{
			name: "TLS certificate error",
			err:  x509.UnknownAuthorityError{},
			want: "渠道 TLS 证书校验或握手失败，请检查证书和代理配置。",
		},
		{
			name: "connection refused",
			err:  syscall.ECONNREFUSED,
			want: "渠道服务拒绝连接，请检查地址、端口或服务状态。",
		},
		{
			name: "unknown transport failure",
			err:  errors.New("unexpected transport failure"),
			want: "无法连接渠道服务，请检查服务器网络或代理配置。",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, webhookLocalizedErrorMessage(tt.err, tt.statusCode))
		})
	}
}

func webhookTestDispatchError(kind webhookDispatchErrorKind) error {
	return newWebhookDispatchError(kind, errors.New(string(kind)))
}

func TestSanitizeWebhookDiagnosticTextRedactsSensitiveURLAndValues(t *testing.T) {
	raw := `webhook dispatch failed: Post "https://example.test/dingtalk?sign=RfYtGRhNwqzo8qU%2Fhglp4HDxTcfpRbux2NGVP%2BhR5aU%3D&timestamp=1784275414104": resolve webhook target; Post "HTTPS://upper.example.test/token-path?sign=upper-sign": failed; token=telegram-secret; device_key=bark-device; Authorization: Bearer matrix-secret; {"access_token":"matrix-access-token"}; {"url":"https:\/\/api.telegram.org\/bot123456:token\/sendMessage"}; {"url":"https\u003a\u002f\u002fapi.telegram.org\u002fbot456:unicode-token\u002fsendMessage\u003fsign\u003dunicode-sign"}; {"Authorization":"Bearer demo-secret"}`

	sanitized := sanitizeWebhookDiagnosticText(raw)

	require.NotContains(t, sanitized, "sign=")
	require.NotContains(t, sanitized, "1784275414104")
	require.NotContains(t, sanitized, "telegram-secret")
	require.NotContains(t, sanitized, "bark-device")
	require.NotContains(t, sanitized, "matrix-secret")
	require.NotContains(t, sanitized, "matrix-access-token")
	require.NotContains(t, sanitized, "upper-sign")
	require.NotContains(t, sanitized, "token-path")
	require.NotContains(t, sanitized, "bot123456:token")
	require.NotContains(t, sanitized, "bot456:unicode-token")
	require.NotContains(t, sanitized, "sendMessage")
	require.NotContains(t, sanitized, "demo-secret")
	require.NotContains(t, sanitized, "unicode-sign")
	require.Contains(t, sanitized, "https://example.test/****")
	require.Contains(t, sanitized, "upper.example.test/****")
}

func TestSanitizeWebhookDiagnosticTextRedactsCredentialKeyVariants(t *testing.T) {
	raw := `{"api_key":"api-secret","client_secret":"client-secret","private_key":"private-secret","password":"password-secret","x-api-key":"header-secret","tokenized_amount":"keep-visible","private_mode":"keep-visible"}`
	sanitized := sanitizeWebhookDiagnosticText(raw)

	require.NotContains(t, sanitized, "api-secret")
	require.NotContains(t, sanitized, "client-secret")
	require.NotContains(t, sanitized, "private-secret")
	require.NotContains(t, sanitized, "password-secret")
	require.NotContains(t, sanitized, "header-secret")
	require.Contains(t, sanitized, "tokenized_amount")
	require.Contains(t, sanitized, "keep-visible")
}

func TestWebhookStoredErrorMessageInfersHistoricHTTPStatus(t *testing.T) {
	require.Equal(t,
		"渠道地址不存在，请检查 Webhook 地址或 API 路径。",
		webhookStoredErrorMessage(`webhook dispatch failed: status 404`, 0),
	)
	require.Equal(t,
		"渠道服务暂时异常，请稍后重试。",
		webhookStoredErrorMessage(`webhook dispatch failed: Post "https://example.test/dingtalk?sign=historic-sign": status 500`, 0),
	)
}
