package delivery

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (fn roundTripperFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return fn(request)
}

// stubSMSHTTPClient sends the provider calls to respond until the test ends.
func stubSMSHTTPClient(t *testing.T, respond roundTripperFunc) {
	t.Helper()
	old := smsHTTPClient
	smsHTTPClient = &http.Client{Transport: respond}
	t.Cleanup(func() { smsHTTPClient = old })
}

func okResponse(body string) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestSMSAdaptersRejectUnsafeTargetsBeforeOutboundRequest(t *testing.T) {
	tests := []struct {
		name string
		send func(SMSConfig) error
	}{
		{
			name: "tencent",
			send: func(config SMSConfig) error {
				_, err := sendTencentSMS(config, "13800000000", "123456")
				return err
			},
		},
		{
			name: "juhe",
			send: func(config SMSConfig) error {
				_, err := sendJuheSMS(config, "13800000000", "123456")
				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outboundCalled := false
			stubSMSHTTPClient(t, func(*http.Request) (*http.Response, error) {
				outboundCalled = true
				return okResponse(`{"error_code":0,"reason":"success","result":{"sid":"message-id"},"Response":{"RequestId":"message-id","SendStatusSet":[{"Code":"Ok"}]}}`), nil
			})

			err := tt.send(SMSConfig{
				Provider:   tt.name,
				AccessKey:  "sms-access-key",
				SecretKey:  "sms-secret-key",
				SignName:   "HexLM",
				TemplateID: "template-id",
				AppID:      "app-id",
				Endpoint:   "http://127.0.0.1:8080/sms",
			})

			require.Error(t, err)
			require.False(t, outboundCalled, "unsafe target must not receive SMS credentials")
		})
	}
}

func TestTencentSMSHTTPAdapterParsesSuccessAndFailure(t *testing.T) {
	var action string
	var authorization string
	stubSMSHTTPClient(t, func(request *http.Request) (*http.Response, error) {
		action = request.Header.Get("X-TC-Action")
		authorization = request.Header.Get("Authorization")
		return okResponse(`{"Response":{"RequestId":"req-1","SendStatusSet":[{"SerialNo":"serial-1","Code":"Ok","Message":"send success"}]}}`), nil
	})
	config := SMSConfig{
		Provider:   models.SMSProviderTencent,
		AccessKey:  "secret-id",
		SecretKey:  "secret-key",
		SignName:   "HexLM",
		TemplateID: "123456",
		AppID:      "1400000000",
		Endpoint:   "https://api.example.test/tencent",
	}

	messageID, err := sendTencentSMS(config, "13800000000", "123456")
	require.NoError(t, err)
	assert.Equal(t, "serial-1", messageID)
	assert.Equal(t, "SendSms", action)
	assert.Contains(t, authorization, "TC3-HMAC-SHA256")
	assert.Contains(t, authorization, "Credential=secret-id/")

	stubSMSHTTPClient(t, func(*http.Request) (*http.Response, error) {
		return okResponse(`{"Response":{"RequestId":"req-2","SendStatusSet":[{"Code":"FailedOperation.SignatureIncorrect","Message":"bad sign"}]}}`), nil
	})

	messageID, err = sendTencentSMS(config, "13800000000", "123456")
	require.Error(t, err)
	assert.Empty(t, messageID)
	assert.Contains(t, err.Error(), "FailedOperation.SignatureIncorrect")
}

func TestJuheSMSHTTPAdapterParsesSuccessAndFailure(t *testing.T) {
	var formTemplateValue string
	stubSMSHTTPClient(t, func(request *http.Request) (*http.Response, error) {
		require.NoError(t, request.ParseForm())
		formTemplateValue = request.FormValue("tpl_value")
		return okResponse(`{"error_code":0,"reason":"success","result":{"sid":"juhe-sid","fee":1,"count":1}}`), nil
	})
	config := SMSConfig{
		Provider:    models.SMSProviderJuhe,
		AccessKey:   "juhe-key",
		TemplateID:  "12345",
		Endpoint:    "https://api.example.test/juhe",
		TemplateVar: "#code#",
	}

	messageID, err := sendJuheSMS(config, "13800000000", "123456")
	require.NoError(t, err)
	assert.Equal(t, "juhe-sid", messageID)
	assert.Equal(t, "#code#=123456", formTemplateValue)

	stubSMSHTTPClient(t, func(*http.Request) (*http.Response, error) {
		return okResponse(`{"error_code":205401,"reason":"invalid template"}`), nil
	})

	messageID, err = sendJuheSMS(config, "13800000000", "123456")
	require.Error(t, err)
	assert.Empty(t, messageID)
	assert.Contains(t, err.Error(), "205401: invalid template")
}
