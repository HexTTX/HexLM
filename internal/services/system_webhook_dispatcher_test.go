package services

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func TestSystemWebhookDispatcherSendsGenericPayload(t *testing.T) {
	var receivedPath string
	var receivedBody map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedPath = r.URL.Path
		require.Contains(t, r.Header.Get("Content-Type"), "application/json")
		require.NoError(t, json.NewDecoder(r.Body).Decode(&receivedBody))
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	dispatcher := NewSystemWebhookDispatcher(&http.Client{})
	result, err := dispatcher.Dispatch(models.WebhookChannel{
		Provider:   models.WebhookProviderGeneric,
		ConfigJSON: `{"url":"` + server.URL + `/notify","headers":{"X-Hex":"yes"}}`,
	}, SystemWebhookEvent{
		Type:    "system.alert",
		Level:   models.WebhookLevelCritical,
		Title:   "CPU High",
		Message: "CPU usage exceeded threshold",
		Fields:  map[string]string{"host": "node-1"},
	})

	require.NoError(t, err)
	require.True(t, result.Success)
	require.Equal(t, http.StatusAccepted, result.StatusCode)
	require.Equal(t, "/notify", receivedPath)
	require.Equal(t, "system.alert", receivedBody["event_type"])
	require.Equal(t, "critical", receivedBody["level"])
	require.Equal(t, "CPU High", receivedBody["title"])
	require.Contains(t, result.ResponseBodyExcerpt, "ok")
}

func TestSystemWebhookDispatcherAppliesCustomMessageTemplate(t *testing.T) {
	var receivedBody map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, json.NewDecoder(r.Body).Decode(&receivedBody))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`ok`))
	}))
	defer server.Close()

	dispatcher := NewSystemWebhookDispatcher(&http.Client{})
	result, err := dispatcher.Dispatch(models.WebhookChannel{
		Provider: models.WebhookProviderGeneric,
		ConfigJSON: `{
			"url":"` + server.URL + `/notify",
			"template_enabled":"true",
			"template_general":"General {{title}}",
			"template_security":"安全 {{title}}\n事件：{{event_type}}\n级别：{{level}}\n账号：{{fields.username}}\n时间：{{time}}"
		}`,
	}, SystemWebhookEvent{
		Type:      "auth.admin_login_failed",
		Level:     models.WebhookLevelWarning,
		Title:     "Admin Login Failed",
		Message:   "Too many failed admin login attempts.",
		Fields:    map[string]string{"username": "root"},
		Timestamp: time.Date(2026, 7, 3, 8, 30, 0, 0, time.UTC),
	})

	require.NoError(t, err)
	require.True(t, result.Success)
	require.Equal(t, "安全 Admin Login Failed", receivedBody["title"])
	require.Equal(t, "事件：auth.admin_login_failed\n级别：warning\n账号：root\n时间：2026-07-03T08:30:00Z", receivedBody["message"])
}

func TestSystemWebhookDispatcherIgnoresCustomMessageTemplateWhenDisabled(t *testing.T) {
	var receivedBody map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, json.NewDecoder(r.Body).Decode(&receivedBody))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`ok`))
	}))
	defer server.Close()

	dispatcher := NewSystemWebhookDispatcher(&http.Client{})
	result, err := dispatcher.Dispatch(models.WebhookChannel{
		Provider: models.WebhookProviderGeneric,
		ConfigJSON: `{
			"url":"` + server.URL + `/notify",
			"template_enabled":"",
			"template_general":"Custom {{title}}"
		}`,
	}, SystemWebhookEvent{
		Type:    "system.alert",
		Level:   models.WebhookLevelWarning,
		Title:   "Default Title",
		Message: "Default Message",
	})

	require.NoError(t, err)
	require.True(t, result.Success)
	require.Equal(t, "Default Title", receivedBody["title"])
	require.Equal(t, "Default Message", receivedBody["message"])
}

func TestSystemWebhookDispatcherBuildsProviderPayloads(t *testing.T) {
	tests := []struct {
		name                   string
		provider               string
		config                 string
		wantPath               string
		wantPathContains       []string
		wantQueryContains      []string
		wantQueryNotContains   []string
		wantContains           []string
		wantSummaryContains    string
		wantSummaryNotContains []string
	}{
		{
			name:                   "telegram",
			provider:               models.WebhookProviderTelegram,
			config:                 `{"api_base":"{server}","bot_token":"bot-token","chat_id":"10086","topic_id":"12345"}`,
			wantPath:               "/botbot-token/sendMessage",
			wantContains:           []string{`"chat_id":"10086"`, `"message_thread_id":12345`, `"parse_mode":"Markdown"`},
			wantSummaryContains:    "/bot****/sendMessage",
			wantSummaryNotContains: []string{"bot-token"},
		},
		{
			name:                 "dingtalk",
			provider:             models.WebhookProviderDingTalk,
			config:               `{"webhook_url":"{server}/dingtalk","secret":"sign-secret","keyword":"HexLM"}`,
			wantPath:             "/dingtalk",
			wantQueryContains:    []string{"timestamp=", "sign="},
			wantQueryNotContains: []string{"sign-secret"},
			wantContains:         []string{`"msgtype":"markdown"`, `"markdown"`, `"title":"Disk Full"`, `"text":"`, "HexLM"},
		},
		{
			name:         "wecom",
			provider:     models.WebhookProviderWeCom,
			config:       `{"webhook_url":"{server}/wecom"}`,
			wantPath:     "/wecom",
			wantContains: []string{`"msgtype":"markdown"`},
		},
		{
			name:         "feishu",
			provider:     models.WebhookProviderFeishu,
			config:       `{"webhook_url":"{server}/feishu","secret":"sign-secret"}`,
			wantPath:     "/feishu",
			wantContains: []string{`"msg_type":"text"`, `"timestamp":"`, `"sign":"`},
		},
		{
			name:         "discord",
			provider:     models.WebhookProviderDiscord,
			config:       `{"webhook_url":"{server}/discord","username":"HexLM","avatar_url":"https://example.test/avatar.png"}`,
			wantPath:     "/discord",
			wantContains: []string{`"username":"HexLM"`, `"avatar_url":"https://example.test/avatar.png"`, `"embeds"`},
		},
		{
			name:         "slack",
			provider:     models.WebhookProviderSlack,
			config:       `{"webhook_url":"{server}/slack","channel":"#ops","username":"HexLM"}`,
			wantPath:     "/slack",
			wantContains: []string{`"channel":"#ops"`, `"username":"HexLM"`, `"attachments"`},
		},
		{
			name:         "teams",
			provider:     models.WebhookProviderTeams,
			config:       `{"webhook_url":"{server}/teams"}`,
			wantPath:     "/teams",
			wantContains: []string{`"@type":"MessageCard"`, `"themeColor"`},
		},
		{
			name:     "matrix",
			provider: models.WebhookProviderMatrix,
			config:   `{"homeserver_url":"{server}","room_id":"!room:example","access_token":"token"}`,
			wantPathContains: []string{
				"/_matrix/client/v3/rooms/",
				"/send/m.room.message/hexlm-",
			},
			wantContains: []string{`"msgtype":"m.notice"`, `"body"`},
		},
		{
			name:         "packagist",
			provider:     models.WebhookProviderPackagist,
			config:       `{"webhook_url":"{server}/packagist"}`,
			wantPath:     "/packagist",
			wantContains: []string{`"repository"`, `"event_type":"storage.warning"`},
		},
		{
			name:         "gogs",
			provider:     models.WebhookProviderGogs,
			config:       `{"webhook_url":"{server}/gogs","secret":"sign-secret"}`,
			wantPath:     "/gogs",
			wantContains: []string{`"ref":"refs/heads/main"`, `"repository"`},
		},
		{
			name:                   "bark",
			provider:               models.WebhookProviderBark,
			config:                 `{"server_url":"{server}","device_key":"device-key"}`,
			wantPath:               "/push",
			wantContains:           []string{`"device_key":"device-key"`, `"title":"Disk Full"`, `"body":"Disk usage exceeded threshold"`},
			wantSummaryContains:    "/****",
			wantSummaryNotContains: []string{"device-key"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var receivedPath string
			var receivedQuery string
			var receivedBody string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				receivedPath = r.URL.Path
				receivedQuery = r.URL.RawQuery
				body, err := io.ReadAll(r.Body)
				require.NoError(t, err)
				receivedBody = string(body)
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`ok`))
			}))
			defer server.Close()

			dispatcher := NewSystemWebhookDispatcher(&http.Client{})
			result, err := dispatcher.Dispatch(models.WebhookChannel{
				Provider:   tt.provider,
				ConfigJSON: strings.ReplaceAll(tt.config, "{server}", server.URL),
			}, SystemWebhookEvent{
				Type:    "storage.warning",
				Level:   models.WebhookLevelWarning,
				Title:   "Disk Full",
				Message: "Disk usage exceeded threshold",
			})

			require.NoError(t, err)
			require.True(t, result.Success)
			if tt.wantPath != "" {
				require.Equal(t, tt.wantPath, receivedPath)
			}
			for _, fragment := range tt.wantPathContains {
				require.Contains(t, receivedPath, fragment)
			}
			for _, fragment := range tt.wantQueryContains {
				require.Contains(t, receivedQuery, fragment)
			}
			for _, fragment := range tt.wantQueryNotContains {
				require.NotContains(t, receivedQuery, fragment)
			}
			for _, fragment := range tt.wantContains {
				require.Contains(t, receivedBody, fragment)
			}
			if tt.wantSummaryContains != "" {
				require.Contains(t, result.RequestSummary, tt.wantSummaryContains)
			}
			for _, fragment := range tt.wantSummaryNotContains {
				require.NotContains(t, result.RequestSummary, fragment)
			}
		})
	}
}

func TestSystemWebhookDispatcherNormalizesBarkCopiedDeviceURL(t *testing.T) {
	var receivedPath string
	var receivedBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedPath = r.URL.Path
		require.Contains(t, r.Header.Get("Content-Type"), "application/json")
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		receivedBody = string(body)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`ok`))
	}))
	defer server.Close()

	dispatcher := NewSystemWebhookDispatcher(&http.Client{})
	result, err := dispatcher.Dispatch(models.WebhookChannel{
		Provider:   models.WebhookProviderBark,
		ConfigJSON: `{"server_url":"` + server.URL + `/device-key","device_key":"device-key"}`,
	}, SystemWebhookEvent{
		Type:    "system.webhook_test",
		Level:   models.WebhookLevelInfo,
		Title:   "HexLM Webhook Test",
		Message: "This is a test notification from HexLM.",
	})

	require.NoError(t, err)
	require.True(t, result.Success)
	require.Equal(t, "/push", receivedPath)
	require.Contains(t, receivedBody, `"device_key":"device-key"`)
	require.Contains(t, receivedBody, `"body":"This is a test notification from HexLM."`)
	require.NotContains(t, receivedBody, `"body":"device-key"`)
	require.NotContains(t, result.RequestSummary, "device-key")
}

func TestSystemWebhookDispatcherParsesBarkURL(t *testing.T) {
	var receivedPath string
	var receivedBody map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedPath = r.URL.Path
		require.NoError(t, json.NewDecoder(r.Body).Decode(&receivedBody))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`ok`))
	}))
	defer server.Close()

	dispatcher := NewSystemWebhookDispatcher(&http.Client{})
	result, err := dispatcher.Dispatch(models.WebhookChannel{
		Provider:   models.WebhookProviderBark,
		ConfigJSON: `{"bark_url":"` + server.URL + `/device-key/这里改成你自己的推送内容"}`,
	}, SystemWebhookEvent{
		Type:    "system.webhook_test",
		Level:   models.WebhookLevelInfo,
		Title:   "HexLM Webhook Test",
		Message: "This is a test notification from HexLM.",
	})

	require.NoError(t, err)
	require.True(t, result.Success)
	require.Equal(t, "/push", receivedPath)
	require.Equal(t, "device-key", receivedBody["device_key"])
	require.Equal(t, "HexLM Webhook Test", receivedBody["title"])
	require.Equal(t, "This is a test notification from HexLM.", receivedBody["body"])
}

func TestSystemWebhookDispatcherNormalizesBarkCopiedMessageURL(t *testing.T) {
	var receivedPath string
	var receivedBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedPath = r.URL.EscapedPath()
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		receivedBody = string(body)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`ok`))
	}))
	defer server.Close()

	dispatcher := NewSystemWebhookDispatcher(&http.Client{})
	result, err := dispatcher.Dispatch(models.WebhookChannel{
		Provider:   models.WebhookProviderBark,
		ConfigJSON: `{"server_url":"` + server.URL + `/device-key/HexLM%20Webhook%20Test","device_key":"device-key"}`,
	}, SystemWebhookEvent{
		Type:    "system.webhook_test",
		Level:   models.WebhookLevelInfo,
		Title:   "HexLM Webhook Test",
		Message: "This is a test notification from HexLM.",
	})

	require.NoError(t, err)
	require.True(t, result.Success)
	require.Equal(t, "/push", receivedPath)
	require.Contains(t, receivedBody, `"device_key":"device-key"`)
	require.Contains(t, receivedBody, `"title":"HexLM Webhook Test"`)
	require.Contains(t, receivedBody, `"body":"This is a test notification from HexLM."`)
	require.NotContains(t, receivedBody, `"body":"device-key"`)
	require.NotContains(t, receivedBody, `"body":"HexLM Webhook Test"`)
}

func TestSystemWebhookDispatcherBarkTestTemplateDoesNotExposeDeviceKey(t *testing.T) {
	var receivedBody map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Contains(t, r.Header.Get("Content-Type"), "application/json")
		require.NoError(t, json.NewDecoder(r.Body).Decode(&receivedBody))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`ok`))
	}))
	defer server.Close()

	dispatcher := NewSystemWebhookDispatcher(&http.Client{})
	result, err := dispatcher.Dispatch(models.WebhookChannel{
		Provider: models.WebhookProviderBark,
		ConfigJSON: `{
			"server_url":"` + server.URL + `",
			"device_key":"device-key",
			"template_enabled":"true",
			"template_test":"HexLM Webhook Test\n渠道：{{provider}}\n内容：{{message}}"
		}`,
	}, SystemWebhookEvent{
		Type:    "system.webhook_test",
		Level:   models.WebhookLevelInfo,
		Title:   "HexLM Webhook Test",
		Message: "This is a test notification from HexLM.",
		Fields:  map[string]string{"provider": "Bark"},
	})

	require.NoError(t, err)
	require.True(t, result.Success)
	require.Equal(t, "device-key", receivedBody["device_key"])
	require.Equal(t, "HexLM Webhook Test", receivedBody["title"])
	require.Equal(t, "渠道：Bark\n内容：This is a test notification from HexLM.", receivedBody["body"])
	require.NotContains(t, receivedBody["body"], "device-key")
	require.NotContains(t, receivedBody["body"], "Device Key")
}

func TestSystemWebhookDispatcherAppliesBarkNotificationOptions(t *testing.T) {
	var receivedPath string
	var receivedBody map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedPath = r.URL.Path
		require.Contains(t, r.Header.Get("Content-Type"), "application/json")
		require.NoError(t, json.NewDecoder(r.Body).Decode(&receivedBody))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`ok`))
	}))
	defer server.Close()

	dispatcher := NewSystemWebhookDispatcher(&http.Client{})
	result, err := dispatcher.Dispatch(models.WebhookChannel{
		Provider: models.WebhookProviderBark,
		ConfigJSON: `{
			"server_url":"` + server.URL + `",
			"device_key":"device-key",
			"group":"HexLM",
			"subtitle":"Security Alert",
			"sound":"alarm",
			"level":"timeSensitive",
			"icon":"https://example.test/icon.png",
			"url":"https://console.example.test/security",
			"copy":"incident-10086",
			"badge":"7",
			"auto_copy":"true",
			"is_archive":"true",
			"group_map_security":"HexLM Security",
			"group_map_payment":"HexLM Payment",
			"group_map_system":"HexLM Ops"
		}`,
	}, SystemWebhookEvent{
		Type:    "auth.admin_login_failed",
		Level:   models.WebhookLevelWarning,
		Title:   "Admin Login Failed",
		Message: "Too many failed admin login attempts.",
	})

	require.NoError(t, err)
	require.True(t, result.Success)
	require.Equal(t, "/push", receivedPath)
	require.Equal(t, "device-key", receivedBody["device_key"])
	require.Equal(t, "Admin Login Failed", receivedBody["title"])
	require.Equal(t, "Too many failed admin login attempts.", receivedBody["body"])
	require.Equal(t, "Security Alert", receivedBody["subtitle"])
	require.Equal(t, "HexLM Security", receivedBody["group"])
	require.Equal(t, "alarm", receivedBody["sound"])
	require.Equal(t, "timeSensitive", receivedBody["level"])
	require.Equal(t, "https://example.test/icon.png", receivedBody["icon"])
	require.Equal(t, "https://console.example.test/security", receivedBody["url"])
	require.Equal(t, "incident-10086", receivedBody["copy"])
	require.Equal(t, float64(7), receivedBody["badge"])
	require.Equal(t, "1", receivedBody["autoCopy"])
	require.Equal(t, "1", receivedBody["isArchive"])
	require.Equal(t, "device-key", receivedBody["device_key"])
	require.NotContains(t, receivedBody, "deviceKey")
}

func TestSystemWebhookDispatcherSendsMatrixWithPutAndTransactionID(t *testing.T) {
	var receivedMethod string
	var receivedPath string
	var receivedAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedMethod = r.Method
		receivedPath = r.URL.EscapedPath()
		receivedAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`ok`))
	}))
	defer server.Close()

	dispatcher := NewSystemWebhookDispatcher(&http.Client{})
	result, err := dispatcher.Dispatch(models.WebhookChannel{
		Provider:   models.WebhookProviderMatrix,
		ConfigJSON: `{"homeserver_url":"` + server.URL + `","room_id":"!room:example","access_token":"matrix-token"}`,
	}, SystemWebhookEvent{
		Type:      "system.webhook_test",
		Level:     models.WebhookLevelInfo,
		Title:     "HexLM Webhook Test",
		Message:   "This is a test notification from HexLM.",
		Timestamp: time.Date(2026, 7, 2, 12, 0, 0, 0, time.UTC),
	})

	require.NoError(t, err)
	require.True(t, result.Success)
	require.Equal(t, http.MethodPut, receivedMethod)
	require.Contains(t, receivedPath, "/_matrix/client/v3/rooms/")
	require.Contains(t, receivedPath, "/send/m.room.message/hexlm-")
	require.Equal(t, "Bearer matrix-token", receivedAuth)
}

func TestSystemWebhookDispatcherReportsErrors(t *testing.T) {
	dispatcher := NewSystemWebhookDispatcher(&http.Client{})

	_, err := dispatcher.Dispatch(models.WebhookChannel{
		Provider:   models.WebhookProviderGeneric,
		ConfigJSON: `{}`,
	}, SystemWebhookEvent{Title: "Missing URL"})
	require.ErrorIs(t, err, ErrWebhookDispatchConfig)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(strings.Repeat("x", 600)))
	}))
	defer server.Close()

	result, err := dispatcher.Dispatch(models.WebhookChannel{
		Provider:   models.WebhookProviderGeneric,
		ConfigJSON: `{"url":"` + server.URL + `"}`,
	}, SystemWebhookEvent{Title: "Server Error"})
	require.ErrorIs(t, err, ErrWebhookDispatchFailed)
	require.False(t, result.Success)
	require.Equal(t, http.StatusInternalServerError, result.StatusCode)
	require.Len(t, result.ResponseBodyExcerpt, webhookResponseExcerptLimit)
}
