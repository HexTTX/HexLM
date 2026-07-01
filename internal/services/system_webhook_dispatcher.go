package services

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"hexlm/database/models"
)

var (
	ErrWebhookDispatchConfig = errors.New("invalid webhook dispatch config")
	ErrWebhookDispatchFailed = errors.New("webhook dispatch failed")
)

const webhookResponseExcerptLimit = 512

type SystemWebhookEvent struct {
	Type      string            `json:"event_type"`
	Level     string            `json:"level"`
	Title     string            `json:"title"`
	Message   string            `json:"message"`
	Fields    map[string]string `json:"fields,omitempty"`
	Timestamp time.Time         `json:"timestamp"`
	Source    string            `json:"source,omitempty"`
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
		client = &http.Client{Timeout: 5 * time.Second}
	}
	return &SystemWebhookDispatcher{client: client}
}

func (d *SystemWebhookDispatcher) Dispatch(channel models.WebhookChannel, event SystemWebhookEvent) (SystemWebhookDispatchResult, error) {
	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now()
	}
	targetURL, payload, headers, err := buildSystemWebhookRequest(channel.Provider, channel.ConfigJSON, event)
	if err != nil {
		return SystemWebhookDispatchResult{}, err
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return SystemWebhookDispatchResult{}, fmt.Errorf("%w: marshal payload: %v", ErrWebhookDispatchConfig, err)
	}
	req, err := http.NewRequest(http.MethodPost, targetURL, bytes.NewReader(body))
	if err != nil {
		return SystemWebhookDispatchResult{}, fmt.Errorf("%w: build request: %v", ErrWebhookDispatchConfig, err)
	}
	req.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		req.Header.Set(key, value)
	}

	resp, err := d.client.Do(req)
	if err != nil {
		return SystemWebhookDispatchResult{RequestSummary: requestSummary(req)}, fmt.Errorf("%w: %v", ErrWebhookDispatchFailed, err)
	}
	defer resp.Body.Close()

	excerpt := readWebhookResponseExcerpt(resp.Body)
	result := SystemWebhookDispatchResult{
		Success:             resp.StatusCode < http.StatusBadRequest,
		StatusCode:          resp.StatusCode,
		RequestSummary:      requestSummary(req),
		ResponseBodyExcerpt: excerpt,
	}
	if !result.Success {
		return result, fmt.Errorf("%w: status %d", ErrWebhookDispatchFailed, resp.StatusCode)
	}
	return result, nil
}

func buildSystemWebhookRequest(provider, configJSON string, event SystemWebhookEvent) (string, map[string]interface{}, map[string]string, error) {
	config, err := parseWebhookConfig(configJSON)
	if err != nil {
		return "", nil, nil, err
	}
	switch provider {
	case models.WebhookProviderGeneric:
		return buildGenericWebhookRequest(config, event)
	case models.WebhookProviderTelegram:
		return buildTelegramWebhookRequest(config, event)
	case models.WebhookProviderDingTalk:
		return buildMarkdownRobotRequest(config, event, "markdown")
	case models.WebhookProviderWeCom:
		return buildMarkdownRobotRequest(config, event, "markdown")
	case models.WebhookProviderFeishu:
		return buildFeishuWebhookRequest(config, event)
	case models.WebhookProviderDiscord:
		return buildDiscordWebhookRequest(config, event)
	case models.WebhookProviderBark:
		return buildBarkWebhookRequest(config, event)
	default:
		return "", nil, nil, ErrInvalidWebhookProvider
	}
}

func buildGenericWebhookRequest(config map[string]interface{}, event SystemWebhookEvent) (string, map[string]interface{}, map[string]string, error) {
	targetURL := firstConfigString(config, "url", "webhook_url")
	if targetURL == "" {
		return "", nil, nil, fmt.Errorf("%w: generic url is required", ErrWebhookDispatchConfig)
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
		return "", nil, nil, fmt.Errorf("%w: telegram bot_token and chat_id are required", ErrWebhookDispatchConfig)
	}
	targetURL := strings.TrimRight(apiBase, "/") + "/bot" + botToken + "/sendMessage"
	return targetURL, map[string]interface{}{
		"chat_id":    chatID,
		"text":       renderWebhookMarkdown(event),
		"parse_mode": "Markdown",
	}, nil, nil
}

func buildMarkdownRobotRequest(config map[string]interface{}, event SystemWebhookEvent, messageType string) (string, map[string]interface{}, map[string]string, error) {
	targetURL := firstConfigString(config, "webhook_url", "url")
	if targetURL == "" {
		return "", nil, nil, fmt.Errorf("%w: webhook_url is required", ErrWebhookDispatchConfig)
	}
	return targetURL, map[string]interface{}{
		"msgtype": messageType,
		messageType: map[string]interface{}{
			"title":   event.Title,
			"content": renderWebhookMarkdown(event),
		},
	}, nil, nil
}

func buildFeishuWebhookRequest(config map[string]interface{}, event SystemWebhookEvent) (string, map[string]interface{}, map[string]string, error) {
	targetURL := firstConfigString(config, "webhook_url", "url")
	if targetURL == "" {
		return "", nil, nil, fmt.Errorf("%w: feishu webhook_url is required", ErrWebhookDispatchConfig)
	}
	return targetURL, map[string]interface{}{
		"msg_type": "text",
		"content": map[string]interface{}{
			"text": renderWebhookPlainText(event),
		},
	}, nil, nil
}

func buildDiscordWebhookRequest(config map[string]interface{}, event SystemWebhookEvent) (string, map[string]interface{}, map[string]string, error) {
	targetURL := firstConfigString(config, "webhook_url", "url")
	if targetURL == "" {
		return "", nil, nil, fmt.Errorf("%w: discord webhook_url is required", ErrWebhookDispatchConfig)
	}
	payload := map[string]interface{}{
		"embeds": []map[string]interface{}{
			{
				"title":       event.Title,
				"description": event.Message,
				"timestamp":   event.Timestamp.Format(time.RFC3339),
				"fields":      discordWebhookFields(event.Fields),
			},
		},
	}
	if username := firstConfigString(config, "username"); username != "" {
		payload["username"] = username
	}
	return targetURL, payload, nil, nil
}

func buildBarkWebhookRequest(config map[string]interface{}, event SystemWebhookEvent) (string, map[string]interface{}, map[string]string, error) {
	serverURL := firstConfigString(config, "server_url", "url")
	deviceKey := firstConfigString(config, "device_key", "key")
	if serverURL == "" || deviceKey == "" {
		return "", nil, nil, fmt.Errorf("%w: bark server_url and device_key are required", ErrWebhookDispatchConfig)
	}
	targetURL := strings.TrimRight(serverURL, "/") + "/" + url.PathEscape(deviceKey)
	return targetURL, map[string]interface{}{
		"title": event.Title,
		"body":  event.Message,
		"group": "HexLM",
	}, nil, nil
}

func parseWebhookConfig(raw string) (map[string]interface{}, error) {
	var config map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &config); err != nil {
		return nil, fmt.Errorf("%w: parse config: %v", ErrWebhookDispatchConfig, err)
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

func readWebhookHeaders(config map[string]interface{}) map[string]string {
	raw, ok := config["headers"].(map[string]interface{})
	if !ok {
		return nil
	}
	headers := map[string]string{}
	for key, value := range raw {
		if text, ok := value.(string); ok && key != "" {
			headers[key] = text
		}
	}
	return headers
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

func readWebhookResponseExcerpt(body io.Reader) string {
	data, _ := io.ReadAll(io.LimitReader(body, webhookResponseExcerptLimit))
	return string(data)
}

func requestSummary(req *http.Request) string {
	if req == nil || req.URL == nil {
		return ""
	}
	return req.Method + " " + req.URL.Scheme + "://" + req.URL.Host + req.URL.Path
}
