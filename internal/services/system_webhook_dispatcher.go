/******************************************************************************
 *  File: internal/services/system_webhook_dispatcher.go
 *  Description: Business service for system / webhook, providing SystemWebhookEvent and related types
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-01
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
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"hexlm/database/models"
)

var (
	ErrWebhookDispatchConfig = errors.New("invalid webhook dispatch config")
	ErrWebhookDispatchFailed = errors.New("webhook dispatch failed")
)

const webhookResponseExcerptLimit = 512

const (
	webhookTemplateEnabledKey  = "template_enabled"
	webhookTemplateGeneralKey  = "template_general"
	webhookTemplateTestKey     = "template_test"
	webhookTemplateSecurityKey = "template_security"
	webhookTemplatePaymentKey  = "template_payment"
	webhookTemplateSystemKey   = "template_system"
	webhookTemplateAuditKey    = "template_audit"
)

type SystemWebhookEvent struct {
	Version    string            `json:"version,omitempty"`
	Type       string            `json:"event_type"`
	Subject    string            `json:"subject,omitempty"`
	Level      string            `json:"level"`
	Title      string            `json:"title"`
	Message    string            `json:"message"`
	Fields     map[string]string `json:"fields,omitempty"`
	Timestamp  time.Time         `json:"timestamp"`
	OccurredAt time.Time         `json:"occurred_at,omitempty"`
	Source     string            `json:"source,omitempty"`
	Data       map[string]string `json:"data,omitempty"`
}

type SystemWebhookDispatchResult struct {
	Success             bool
	StatusCode          int
	RequestSummary      string
	ResponseBodyExcerpt string
}

type SystemWebhookDispatcher struct {
	client *http.Client
}

func NewSystemWebhookDispatcher(client *http.Client) *SystemWebhookDispatcher {
	if client == nil {
		client = newSafeSystemWebhookHTTPClient()
	}
	return &SystemWebhookDispatcher{client: client}
}

func (d *SystemWebhookDispatcher) Dispatch(channel models.WebhookChannel, event SystemWebhookEvent) (SystemWebhookDispatchResult, error) {
	return d.DispatchContext(context.Background(), channel, event)
}

// DispatchContext sends a webhook request using the caller's cancellation and
// deadline. Dispatch remains as a background-context compatibility wrapper for
// callers that do not have a request lifecycle to propagate.
func (d *SystemWebhookDispatcher) DispatchContext(ctx context.Context, channel models.WebhookChannel, event SystemWebhookEvent) (SystemWebhookDispatchResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now()
	}
	targetURL, payload, headers, err := buildSystemWebhookRequest(channel.Provider, channel.ConfigJSON, event)
	if err != nil {
		return SystemWebhookDispatchResult{}, err
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return SystemWebhookDispatchResult{}, newWebhookDispatchError(
			webhookDispatchErrorKindConfigRequestBuild,
			fmt.Errorf("%w: marshal payload: %w", ErrWebhookDispatchConfig, err),
		)
	}
	method := http.MethodPost
	if channel.Provider == models.WebhookProviderMatrix {
		method = http.MethodPut
	}
	req, err := http.NewRequestWithContext(ctx, method, targetURL, bytes.NewReader(body))
	if err != nil {
		return SystemWebhookDispatchResult{}, newWebhookDispatchError(
			webhookDispatchErrorKindConfigRequestBuild,
			fmt.Errorf("%w: build request: %w", ErrWebhookDispatchConfig, err),
		)
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	for key, value := range headers {
		req.Header.Set(key, value)
	}

	resp, err := d.client.Do(req)
	if err != nil {
		return SystemWebhookDispatchResult{RequestSummary: requestSummary(req, channel.Provider)}, fmt.Errorf("%w: %w", ErrWebhookDispatchFailed, sanitizedWebhookError{err: err})
	}
	defer func() { _ = resp.Body.Close() }()

	excerpt := readWebhookResponseExcerpt(resp.Body)
	result := SystemWebhookDispatchResult{
		Success:             resp.StatusCode < http.StatusBadRequest,
		StatusCode:          resp.StatusCode,
		RequestSummary:      requestSummary(req, channel.Provider),
		ResponseBodyExcerpt: excerpt,
	}
	if !result.Success {
		return result, newWebhookDispatchError(
			webhookDispatchErrorKindHTTPStatus,
			fmt.Errorf("%w: status %d", ErrWebhookDispatchFailed, resp.StatusCode),
		)
	}
	return result, nil
}

func buildSystemWebhookRequest(provider, configJSON string, event SystemWebhookEvent) (string, map[string]interface{}, map[string]string, error) {
	config, err := parseWebhookConfig(configJSON)
	if err != nil {
		return "", nil, nil, err
	}
	event = applyWebhookMessageTemplate(config, event)
	builder, ok := webhookRequestBuilders[provider]
	if !ok {
		return "", nil, nil, newWebhookDispatchError(webhookDispatchErrorKindConfigUnsupportedProvider, ErrInvalidWebhookProvider)
	}
	return builder(config, event)
}

type webhookRequestBuilder func(map[string]interface{}, SystemWebhookEvent) (string, map[string]interface{}, map[string]string, error)

var webhookRequestBuilders = map[string]webhookRequestBuilder{
	models.WebhookProviderGeneric:  buildGenericWebhookRequest,
	models.WebhookProviderTelegram: buildTelegramWebhookRequest,
	models.WebhookProviderDingTalk: buildDingTalkWebhookRequest,
	models.WebhookProviderWeCom: func(config map[string]interface{}, event SystemWebhookEvent) (string, map[string]interface{}, map[string]string, error) {
		return buildMarkdownRobotRequest(config, event, "markdown")
	},
	models.WebhookProviderFeishu:  buildFeishuWebhookRequest,
	models.WebhookProviderDiscord: buildDiscordWebhookRequest,
	models.WebhookProviderBark:    buildBarkWebhookRequest,
	models.WebhookProviderSlack:   buildSlackWebhookRequest,
	models.WebhookProviderTeams:   buildTeamsWebhookRequest,
	models.WebhookProviderMatrix:  buildMatrixWebhookRequest,
}

func buildGenericWebhookRequest(config map[string]interface{}, event SystemWebhookEvent) (string, map[string]interface{}, map[string]string, error) {
	targetURL := firstConfigString(config, "url", "webhook_url")
	if targetURL == "" {
		return "", nil, nil, newWebhookDispatchConfigError(webhookDispatchErrorKindConfigGenericURL, "generic URL required")
	}
	return targetURL, map[string]interface{}{
		"event_type": event.Type,
		"level":      event.Level,
		"title":      event.Title,
		"message":    event.Message,
		"fields":     event.Fields,
		"timestamp":  event.Timestamp.Format(time.RFC3339),
		"source":     event.Source,
	}, readWebhookHeaders(config), nil
}

func buildTelegramWebhookRequest(config map[string]interface{}, event SystemWebhookEvent) (string, map[string]interface{}, map[string]string, error) {
	apiBase := firstConfigString(config, "api_base")
	if apiBase == "" {
		apiBase = "https://api.telegram.org"
	}
	botToken := firstConfigString(config, "bot_token", "token")
	chatID := firstConfigString(config, "chat_id")
	if botToken == "" || chatID == "" {
		return "", nil, nil, newWebhookDispatchConfigError(webhookDispatchErrorKindConfigTelegramCredentials, "Telegram credentials required")
	}
	targetURL := strings.TrimRight(apiBase, "/") + "/bot" + botToken + "/sendMessage"
	parseMode := firstConfigString(config, "parse_mode", "parseMode")
	if parseMode == "" {
		parseMode = "Markdown"
	}
	payload := map[string]interface{}{
		"chat_id":    chatID,
		"text":       renderWebhookMarkdown(event),
		"parse_mode": parseMode,
	}
	if topicID := firstConfigString(config, "topic_id", "message_thread_id"); topicID != "" {
		if parsedTopicID, err := strconv.Atoi(topicID); err == nil {
			payload["message_thread_id"] = parsedTopicID
		}
	}
	if configBool(config, "disable_web_page_preview", "disableWebPagePreview") {
		payload["disable_web_page_preview"] = true
	}
	if configBool(config, "disable_notification", "disableNotification") {
		payload["disable_notification"] = true
	}
	return targetURL, payload, nil, nil
}

func buildMarkdownRobotRequest(config map[string]interface{}, event SystemWebhookEvent, messageType string) (string, map[string]interface{}, map[string]string, error) {
	targetURL := firstConfigString(config, "webhook_url", "url")
	if targetURL == "" {
		return "", nil, nil, newWebhookDispatchConfigError(webhookDispatchErrorKindConfigWebhookURL, "Webhook URL required")
	}
	return targetURL, map[string]interface{}{
		"msgtype": messageType,
		messageType: map[string]interface{}{
			"title":   event.Title,
			"content": renderWebhookMarkdown(event),
		},
	}, nil, nil
}

func buildDingTalkWebhookRequest(config map[string]interface{}, event SystemWebhookEvent) (string, map[string]interface{}, map[string]string, error) {
	targetURL := firstConfigString(config, "webhook_url", "url")
	if targetURL == "" {
		return "", nil, nil, newWebhookDispatchConfigError(webhookDispatchErrorKindConfigWebhookURL, "DingTalk Webhook URL required")
	}
	if secret := firstConfigString(config, "secret"); secret != "" {
		signedURL, err := signDingTalkWebhookURL(targetURL, secret, event.Timestamp)
		if err != nil {
			return "", nil, nil, err
		}
		targetURL = signedURL
	}
	content := renderWebhookMarkdown(event)
	if keyword := firstConfigString(config, "keyword"); keyword != "" && !strings.Contains(content, keyword) {
		content += "\n" + keyword
	}
	return targetURL, map[string]interface{}{
		"msgtype": "markdown",
		"markdown": map[string]interface{}{
			"title": event.Title,
			"text":  content,
		},
	}, nil, nil
}

func buildFeishuWebhookRequest(config map[string]interface{}, event SystemWebhookEvent) (string, map[string]interface{}, map[string]string, error) {
	targetURL := firstConfigString(config, "webhook_url", "url")
	if targetURL == "" {
		return "", nil, nil, newWebhookDispatchConfigError(webhookDispatchErrorKindConfigWebhookURL, "Feishu Webhook URL required")
	}
	payload := map[string]interface{}{
		"msg_type": "text",
		"content": map[string]interface{}{
			"text": renderWebhookPlainText(event),
		},
	}
	if secret := firstConfigString(config, "secret"); secret != "" {
		timestamp := strconv.FormatInt(event.Timestamp.Unix(), 10)
		payload["timestamp"] = timestamp
		payload["sign"] = signFeishuWebhook(timestamp, secret)
	}
	return targetURL, payload, nil, nil
}

func buildDiscordWebhookRequest(config map[string]interface{}, event SystemWebhookEvent) (string, map[string]interface{}, map[string]string, error) {
	targetURL := firstConfigString(config, "webhook_url", "url")
	if targetURL == "" {
		return "", nil, nil, newWebhookDispatchConfigError(webhookDispatchErrorKindConfigWebhookURL, "Discord Webhook URL required")
	}
	if apiBase := firstConfigString(config, "api_base", "apiBase"); apiBase != "" {
		rewrittenURL, err := rewriteWebhookURLBase(targetURL, apiBase)
		if err != nil {
			return "", nil, nil, newWebhookDispatchConfigError(webhookDispatchErrorKindConfigDiscordAPIBase, "invalid Discord API base")
		}
		targetURL = rewrittenURL
	}
	embed := map[string]interface{}{
		"title":       event.Title,
		"description": event.Message,
		"timestamp":   event.Timestamp.Format(time.RFC3339),
		"fields":      discordWebhookFields(event.Fields),
	}
	if color := firstConfigString(config, "color", "embed_color", "embedColor"); color != "" {
		if value, ok := parseWebhookColor(color); ok {
			embed["color"] = value
		}
	}
	payload := map[string]interface{}{
		"embeds": []map[string]interface{}{embed},
	}
	if username := firstConfigString(config, "username"); username != "" {
		payload["username"] = username
	}
	if avatarURL := firstConfigString(config, "avatar_url", "avatarUrl"); avatarURL != "" {
		payload["avatar_url"] = avatarURL
	}
	return targetURL, payload, nil, nil
}

func buildBarkWebhookRequest(config map[string]interface{}, event SystemWebhookEvent) (string, map[string]interface{}, map[string]string, error) {
	serverURL, deviceKey, err := parseBarkWebhookTarget(config)
	if err != nil {
		return "", nil, nil, err
	}
	if serverURL == "" || deviceKey == "" {
		return "", nil, nil, newWebhookDispatchConfigError(webhookDispatchErrorKindConfigBarkTarget, "Bark target required")
	}
	targetURL, err := barkPushEndpoint(serverURL, deviceKey)
	if err != nil {
		return "", nil, nil, err
	}
	payload := map[string]interface{}{
		"device_key": deviceKey,
		"title":      event.Title,
		"body":       event.Message,
		"group":      barkNotificationGroup(config, event.Type),
	}
	for _, key := range []string{"subtitle", "sound", "level", "icon", "url", "copy"} {
		if value := firstConfigString(config, key); value != "" {
			payload[key] = value
		}
	}
	if badge := firstConfigString(config, "badge"); badge != "" {
		if value, err := strconv.Atoi(badge); err == nil {
			payload["badge"] = value
		} else {
			payload["badge"] = badge
		}
	}
	if barkConfigBool(config, "auto_copy", "autoCopy") {
		payload["autoCopy"] = "1"
	}
	if barkConfigBool(config, "is_archive", "isArchive") {
		payload["isArchive"] = "1"
	}
	return targetURL, payload, nil, nil
}

func barkNotificationGroup(config map[string]interface{}, eventType string) string {
	group := ""
	switch {
	case strings.HasPrefix(eventType, "auth."), strings.HasPrefix(eventType, "session."):
		group = firstConfigString(config, "group_map_security")
	case strings.HasPrefix(eventType, "payment."), strings.HasPrefix(eventType, "order."),
		strings.HasPrefix(eventType, "payout."), strings.HasPrefix(eventType, "refund."),
		strings.HasPrefix(eventType, "reconciliation."):
		group = firstConfigString(config, "group_map_payment")
	case strings.HasPrefix(eventType, "system."), strings.HasPrefix(eventType, "audit."),
		strings.HasPrefix(eventType, "storage."), strings.HasPrefix(eventType, "version."):
		group = firstConfigString(config, "group_map_system")
	}
	if group != "" {
		return group
	}
	if defaultGroup := firstConfigString(config, "group"); defaultGroup != "" {
		return defaultGroup
	}
	return "HexLM"
}

func barkConfigBool(config map[string]interface{}, keys ...string) bool {
	return configBool(config, keys...)
}

func configBool(config map[string]interface{}, keys ...string) bool {
	for _, key := range keys {
		switch value := config[key].(type) {
		case bool:
			if value {
				return true
			}
		case string:
			switch strings.ToLower(strings.TrimSpace(value)) {
			case "1", "true", "yes", "on":
				return true
			}
		}
	}
	return false
}

func applyWebhookMessageTemplate(config map[string]interface{}, event SystemWebhookEvent) SystemWebhookEvent {
	if !barkConfigBool(config, webhookTemplateEnabledKey, "templateEnabled") {
		return event
	}

	template := firstConfigString(config, webhookTemplateKeyForEvent(event.Type), webhookTemplateGeneralKey)
	if strings.TrimSpace(template) == "" {
		return event
	}

	rendered := renderWebhookMessageTemplate(template, event)
	rendered = strings.TrimSpace(strings.ReplaceAll(rendered, "\r\n", "\n"))
	if rendered == "" {
		return event
	}

	lines := strings.Split(rendered, "\n")
	nextEvent := event
	if title := strings.TrimSpace(lines[0]); title != "" {
		nextEvent.Title = title
	}
	if len(lines) > 1 {
		if message := strings.TrimSpace(strings.Join(lines[1:], "\n")); message != "" {
			nextEvent.Message = message
		}
	}
	return nextEvent
}

func webhookTemplateKeyForEvent(eventType string) string {
	if eventType == "system.webhook_test" {
		return webhookTemplateTestKey
	}
	switch {
	case strings.HasPrefix(eventType, "auth."), strings.HasPrefix(eventType, "session."):
		return webhookTemplateSecurityKey
	case strings.HasPrefix(eventType, "payment."), strings.HasPrefix(eventType, "order."),
		strings.HasPrefix(eventType, "payout."), strings.HasPrefix(eventType, "refund."),
		strings.HasPrefix(eventType, "reconciliation."):
		return webhookTemplatePaymentKey
	case strings.HasPrefix(eventType, "system."), strings.HasPrefix(eventType, "storage."),
		strings.HasPrefix(eventType, "version."):
		return webhookTemplateSystemKey
	case strings.HasPrefix(eventType, "audit."):
		return webhookTemplateAuditKey
	default:
		return webhookTemplateGeneralKey
	}
}

func renderWebhookMessageTemplate(template string, event SystemWebhookEvent) string {
	timestamp := ""
	if !event.Timestamp.IsZero() {
		timestamp = event.Timestamp.UTC().Format(time.RFC3339)
	}
	replacer := strings.NewReplacer(
		"{{title}}", event.Title,
		"{{message}}", event.Message,
		"{{level}}", event.Level,
		"{{event_type}}", event.Type,
		"{{time}}", timestamp,
		"{{source}}", event.Source,
		"{{provider}}", event.Fields["provider"],
		"{{app_name}}", event.Fields["app_name"],
		"{{user_name}}", event.Fields["user_name"],
		"{{order_no}}", event.Fields["order_no"],
		"{{amount}}", event.Fields["amount"],
		"{{ip}}", event.Fields["ip"],
	)
	rendered := replacer.Replace(template)
	for key, value := range event.Fields {
		rendered = strings.ReplaceAll(rendered, "{{fields."+key+"}}", value)
	}
	return rendered
}

func parseBarkWebhookTarget(config map[string]interface{}) (string, string, error) {
	if barkURL := firstConfigString(config, "bark_url", "barkUrl"); barkURL != "" {
		serverURL, deviceKey, err := splitBarkURL(barkURL)
		if err != nil {
			return "", "", err
		}
		return serverURL, deviceKey, nil
	}
	return firstConfigString(config, "server_url", "url"), firstConfigString(config, "device_key", "key"), nil
}

func splitBarkURL(rawURL string) (string, string, error) {
	parsedURL, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsedURL.Scheme == "" || parsedURL.Host == "" {
		return "", "", newWebhookDispatchConfigError(webhookDispatchErrorKindConfigBarkTarget, "invalid Bark URL")
	}
	segments := strings.Split(strings.Trim(parsedURL.EscapedPath(), "/"), "/")
	if len(segments) == 0 || segments[0] == "" {
		return parsedURL.Scheme + "://" + parsedURL.Host, "", nil
	}
	deviceKey, err := url.PathUnescape(segments[0])
	if err != nil || strings.TrimSpace(deviceKey) == "" || strings.EqualFold(deviceKey, "push") {
		return "", "", newWebhookDispatchConfigError(webhookDispatchErrorKindConfigBarkTarget, "invalid Bark device key")
	}
	parsedURL.Path = ""
	parsedURL.RawPath = ""
	parsedURL.RawQuery = ""
	parsedURL.Fragment = ""
	return parsedURL.String(), deviceKey, nil
}

func barkPushEndpoint(serverURL string, deviceKey string) (string, error) {
	parsedURL, err := url.Parse(strings.TrimSpace(serverURL))
	if err != nil || parsedURL.Scheme == "" || parsedURL.Host == "" {
		return "", newWebhookDispatchConfigError(webhookDispatchErrorKindConfigBarkTarget, "invalid Bark server URL")
	}
	path := strings.TrimRight(parsedURL.Path, "/")
	devicePath := "/" + strings.Trim(url.PathEscape(deviceKey), "/")
	if deviceIndex := strings.Index(path+"/", devicePath+"/"); deviceIndex >= 0 {
		parsedURL.Path = path[:deviceIndex]
	} else if strings.HasSuffix(path, "/push") {
		parsedURL.Path = strings.TrimSuffix(path, "/push")
	}
	parsedURL.Path = strings.TrimRight(parsedURL.Path, "/") + "/push"
	parsedURL.RawQuery = ""
	parsedURL.Fragment = ""
	return parsedURL.String(), nil
}

func buildSlackWebhookRequest(config map[string]interface{}, event SystemWebhookEvent) (string, map[string]interface{}, map[string]string, error) {
	targetURL := firstConfigString(config, "webhook_url", "url")
	if targetURL == "" {
		return "", nil, nil, newWebhookDispatchConfigError(webhookDispatchErrorKindConfigWebhookURL, "Slack Webhook URL required")
	}
	payload := map[string]interface{}{
		"text": renderWebhookPlainText(event),
		"attachments": []map[string]interface{}{
			{
				"color":  firstNonEmptyConfigString(config, webhookLevelColor(event.Level), "color", "attachment_color", "attachmentColor"),
				"title":  event.Title,
				"text":   event.Message,
				"fields": slackWebhookFields(event.Fields),
			},
		},
	}
	if channel := firstConfigString(config, "channel"); channel != "" {
		payload["channel"] = channel
	}
	if username := firstConfigString(config, "username"); username != "" {
		payload["username"] = username
	}
	if iconEmoji := firstConfigString(config, "icon_emoji", "iconEmoji"); iconEmoji != "" {
		payload["icon_emoji"] = iconEmoji
	}
	if iconURL := firstConfigString(config, "icon_url", "iconUrl"); iconURL != "" {
		payload["icon_url"] = iconURL
	}
	return targetURL, payload, nil, nil
}

func buildTeamsWebhookRequest(config map[string]interface{}, event SystemWebhookEvent) (string, map[string]interface{}, map[string]string, error) {
	targetURL := firstConfigString(config, "webhook_url", "url")
	if targetURL == "" {
		return "", nil, nil, newWebhookDispatchConfigError(webhookDispatchErrorKindConfigWebhookURL, "Teams Webhook URL required")
	}
	return targetURL, map[string]interface{}{
		"@type":      "MessageCard",
		"@context":   "https://schema.org/extensions",
		"themeColor": strings.TrimPrefix(webhookLevelColor(event.Level), "#"),
		"summary":    event.Title,
		"title":      event.Title,
		"text":       renderWebhookMarkdown(event),
	}, nil, nil
}

func buildMatrixWebhookRequest(config map[string]interface{}, event SystemWebhookEvent) (string, map[string]interface{}, map[string]string, error) {
	homeserverURL := firstConfigString(config, "homeserver_url", "server_url")
	roomID := firstConfigString(config, "room_id")
	accessToken := firstConfigString(config, "access_token", "token")
	if homeserverURL == "" || roomID == "" || accessToken == "" {
		return "", nil, nil, newWebhookDispatchConfigError(webhookDispatchErrorKindConfigMatrixCredentials, "Matrix credentials required")
	}
	txnID := firstConfigString(config, "txn_id", "transaction_id")
	if txnID == "" {
		txnID = "hexlm-" + strconv.FormatInt(event.Timestamp.UnixNano(), 10)
	}
	targetURL := strings.TrimRight(homeserverURL, "/") +
		"/_matrix/client/v3/rooms/" + url.PathEscape(roomID) +
		"/send/m.room.message/" + url.PathEscape(txnID)
	return targetURL, map[string]interface{}{
		"msgtype":        "m.notice",
		"body":           renderWebhookPlainText(event),
		"format":         "org.matrix.custom.html",
		"formatted_body": renderWebhookHTML(event),
	}, map[string]string{"Authorization": "Bearer " + accessToken}, nil
}

func parseWebhookConfig(raw string) (map[string]interface{}, error) {
	var config map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &config); err != nil {
		return nil, newWebhookDispatchError(
			webhookDispatchErrorKindConfigParse,
			fmt.Errorf("%w: parse config: %w", ErrWebhookDispatchConfig, err),
		)
	}
	if config == nil {
		config = map[string]interface{}{}
	}
	return config, nil
}

func firstConfigString(config map[string]interface{}, keys ...string) string {
	for _, key := range keys {
		if value, ok := config[key].(string); ok && value != "" {
			return value
		}
	}
	return ""
}

func readWebhookHeaders(config map[string]interface{}) map[string]string { // NOSONAR: header filtering stays in one provider-neutral boundary.
	headers := map[string]string{}
	raw, ok := config["headers"].(map[string]interface{})
	if ok {
		for key, value := range raw {
			if text, ok := value.(string); ok && key != "" {
				headers[key] = text
			}
		}
	}
	if rawText := firstConfigString(config, "headers_json", "headersJson"); rawText != "" {
		var textHeaders map[string]string
		if err := json.Unmarshal([]byte(rawText), &textHeaders); err == nil {
			for key, value := range textHeaders {
				if key != "" {
					headers[key] = value
				}
			}
		}
	}
	if len(headers) == 0 {
		return nil
	}
	return headers
}

func firstNonEmptyConfigString(config map[string]interface{}, fallback string, keys ...string) string {
	if value := firstConfigString(config, keys...); value != "" {
		return value
	}
	return fallback
}

func rewriteWebhookURLBase(rawURL string, rawBase string) (string, error) {
	parsedURL, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsedURL.Scheme == "" || parsedURL.Host == "" {
		return "", err
	}
	parsedBase, err := url.Parse(strings.TrimSpace(rawBase))
	if err != nil || parsedBase.Scheme == "" || parsedBase.Host == "" {
		return "", err
	}
	basePath := strings.TrimRight(parsedBase.EscapedPath(), "/")
	targetPath := parsedURL.EscapedPath()
	parsedURL.Scheme = parsedBase.Scheme
	parsedURL.Host = parsedBase.Host
	if basePath != "" {
		escapedPath := basePath + "/" + strings.TrimLeft(targetPath, "/")
		decodedPath, unescapeErr := url.PathUnescape(escapedPath)
		if unescapeErr != nil {
			return "", unescapeErr
		}
		parsedURL.Path = decodedPath
		parsedURL.RawPath = escapedPath
	}
	return parsedURL.String(), nil
}

func parseWebhookColor(raw string) (int64, bool) {
	color := strings.TrimSpace(raw)
	color = strings.TrimPrefix(color, "#")
	if len(color) != 6 {
		return 0, false
	}
	value, err := strconv.ParseInt(color, 16, 64)
	return value, err == nil
}

func signDingTalkWebhookURL(targetURL, secret string, timestamp time.Time) (string, error) {
	parsedURL, err := url.Parse(targetURL)
	if err != nil {
		return "", newWebhookDispatchConfigError(webhookDispatchErrorKindConfigWebhookURL, "invalid DingTalk Webhook URL")
	}
	timestampMillis := strconv.FormatInt(timestamp.UnixMilli(), 10)
	message := timestampMillis + "\n" + secret
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(message))
	signature := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	query := parsedURL.Query()
	query.Set("timestamp", timestampMillis)
	query.Set("sign", signature)
	parsedURL.RawQuery = query.Encode()
	return parsedURL.String(), nil
}

func signFeishuWebhook(timestamp, secret string) string {
	message := timestamp + "\n" + secret
	mac := hmac.New(sha256.New, []byte(message))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func renderWebhookMarkdown(event SystemWebhookEvent) string {
	parts := []string{
		fmt.Sprintf("### %s", event.Title),
		fmt.Sprintf("**Level:** %s", event.Level),
		event.Message,
	}
	for key, value := range event.Fields {
		parts = append(parts, fmt.Sprintf("- %s: %s", key, value))
	}
	return strings.Join(parts, "\n")
}

func renderWebhookHTML(event SystemWebhookEvent) string {
	parts := []string{
		"<h3>" + html.EscapeString(event.Title) + "</h3>",
		"<p><strong>Level:</strong> " + html.EscapeString(event.Level) + "</p>",
		"<p>" + html.EscapeString(event.Message) + "</p>",
	}
	for key, value := range event.Fields {
		parts = append(parts, "<p><strong>"+html.EscapeString(key)+":</strong> "+html.EscapeString(value)+"</p>")
	}
	return strings.Join(parts, "\n")
}

func renderWebhookPlainText(event SystemWebhookEvent) string {
	parts := []string{event.Title}
	if event.Level != "" {
		parts = append(parts, "Level: "+event.Level)
	}
	if event.Message != "" {
		parts = append(parts, event.Message)
	}
	for key, value := range event.Fields {
		parts = append(parts, key+": "+value)
	}
	return strings.Join(parts, "\n")
}

func discordWebhookFields(fields map[string]string) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(fields))
	for key, value := range fields {
		out = append(out, map[string]interface{}{
			"name":   key,
			"value":  value,
			"inline": true,
		})
	}
	return out
}

func slackWebhookFields(fields map[string]string) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(fields))
	for key, value := range fields {
		out = append(out, map[string]interface{}{
			"title": key,
			"value": value,
			"short": true,
		})
	}
	return out
}

func webhookLevelColor(level string) string {
	switch level {
	case models.WebhookLevelCritical:
		return "#ef4444"
	case models.WebhookLevelWarning:
		return "#f59e0b"
	default:
		return "#22c55e"
	}
}

func readWebhookResponseExcerpt(body io.Reader) string {
	data, _ := io.ReadAll(io.LimitReader(body, webhookResponseExcerptLimit))
	return string(data)
}

func requestSummary(req *http.Request, provider string) string {
	if req == nil || req.URL == nil {
		return ""
	}
	return req.Method + " " + req.URL.Scheme + "://" + req.URL.Host + sanitizedWebhookSummaryPath(req.URL, provider)
}

func sanitizeWebhookRequestSummary(summary string) string {
	method, rawURL, ok := strings.Cut(summary, " ")
	if !ok || method == "" || rawURL == "" {
		return summary
	}
	parsedURL, err := url.Parse(rawURL)
	if err != nil || parsedURL.Scheme == "" || parsedURL.Host == "" {
		return summary
	}
	provider := ""
	if strings.HasPrefix(parsedURL.Path, "/bot") && strings.HasSuffix(parsedURL.Path, "/sendMessage") {
		provider = models.WebhookProviderTelegram
	}
	return method + " " + parsedURL.Scheme + "://" + parsedURL.Host + sanitizedWebhookSummaryPath(parsedURL, provider)
}

func sanitizedWebhookSummaryPath(rawURL *url.URL, provider string) string {
	if rawURL == nil {
		return ""
	}
	if rawURL.Path == "" || rawURL.Path == "/" {
		return rawURL.Path
	}
	if provider == models.WebhookProviderTelegram {
		segments := strings.Split(rawURL.EscapedPath(), "/")
		for index, segment := range segments {
			if strings.HasPrefix(segment, "bot") && len(segment) > len("bot") {
				segments[index] = "bot****"
			}
		}
		return strings.Join(segments, "/")
	}
	return "/****"
}
