package delivery

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/services"

	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	dysmsapi "github.com/alibabacloud-go/dysmsapi-20170525/v5/client"
	"github.com/alibabacloud-go/tea/tea"
)

// SMS sends a verification code through the SMS service that configs describes, keyed by the
// models.ConfigSMS* constants, and returns the provider's message ID.
//
// Returns ErrSMSConfigIncomplete when the provider lacks a required setting; an unknown provider
// is rejected as well. Neither case reaches the network.
func (s *Sender) SMS(configs map[string]string, phone, code string) (string, error) {
	config := smsConfigFromMap(configs)
	if err := validateSMSConfig(config); err != nil {
		return "", err
	}

	switch config.Provider {
	case models.SMSProviderAliyun:
		return s.Aliyun(config.AccessKey, config.SecretKey, config.SignName, config.TemplateID, phone, code)
	case models.SMSProviderTencent:
		return s.Tencent(config, phone, code)
	case models.SMSProviderJuhe:
		return s.Juhe(config, phone, code)
	default:
		return "", fmt.Errorf("不支持的短信服务商")
	}
}

func smsConfigFromMap(configs map[string]string) SMSConfig {
	return SMSConfig{
		Provider:    configs[models.ConfigSMSProvider],
		AccessKey:   configs[models.ConfigSMSAccessKey],
		SecretKey:   configs[models.ConfigSMSSecretKey],
		SignName:    configs[models.ConfigSMSSignName],
		TemplateID:  configs[models.ConfigSMSTemplateID],
		AppID:       configs[models.ConfigSMSAppID],
		Region:      configs[models.ConfigSMSRegion],
		Endpoint:    configs[models.ConfigSMSEndpoint],
		TemplateVar: configs[models.ConfigSMSTemplateVar],
	}
}

func validateSMSConfig(config SMSConfig) error {
	switch config.Provider {
	case models.SMSProviderAliyun:
		if config.AccessKey == "" || config.SecretKey == "" || config.SignName == "" || config.TemplateID == "" {
			return ErrSMSConfigIncomplete
		}
	case models.SMSProviderTencent:
		if config.AccessKey == "" || config.SecretKey == "" || config.SignName == "" || config.TemplateID == "" || config.AppID == "" {
			return ErrSMSConfigIncomplete
		}
	case models.SMSProviderJuhe:
		if config.AccessKey == "" || config.TemplateID == "" {
			return ErrSMSConfigIncomplete
		}
	default:
		return fmt.Errorf("不支持的短信服务商")
	}
	return nil
}

// sendAliyunSMS sends through the Aliyun SMS SDK, whose endpoint is fixed.
func sendAliyunSMS(accessKey, secretKey, signName, templateID, phone, code string) (string, error) {
	client, err := dysmsapi.NewClient(&openapi.Config{
		AccessKeyId:     tea.String(accessKey),
		AccessKeySecret: tea.String(secretKey),
		Endpoint:        tea.String("dysmsapi.aliyuncs.com"),
	})
	if err != nil {
		return "", err
	}

	request := &dysmsapi.SendSmsRequest{
		PhoneNumbers:  tea.String(phone),
		SignName:      tea.String(signName),
		TemplateCode:  tea.String(templateID),
		TemplateParam: tea.String(fmt.Sprintf(`{"code":"%s"}`, code)),
	}
	response, err := client.SendSms(request)
	if err != nil {
		return "", err
	}
	if response == nil || response.Body == nil {
		return "", fmt.Errorf("阿里云短信服务返回空响应")
	}
	if tea.StringValue(response.Body.Code) != "OK" {
		message := tea.StringValue(response.Body.Message)
		if message == "" {
			message = "阿里云短信发送失败"
		}
		return "", fmt.Errorf("%s: %s", tea.StringValue(response.Body.Code), message)
	}

	return tea.StringValue(response.Body.BizId), nil
}

// sendTencentSMS calls the Tencent Cloud SendSms API with a TC3-HMAC-SHA256 signed request.
func sendTencentSMS(config SMSConfig, phone, code string) (string, error) {
	region := config.Region
	if region == "" {
		region = "ap-guangzhou"
	}
	endpoint := config.Endpoint
	if endpoint == "" {
		endpoint = "sms.tencentcloudapi.com"
	}
	endpoint, err := services.NormalizeSystemDeliverySMSEndpoint(models.SMSProviderTencent, endpoint)
	if err != nil {
		return "", err
	}
	requestURL, host := tencentURLAndHost(endpoint)

	payload := map[string]interface{}{
		"PhoneNumberSet":   []string{normalizeTencentPhone(phone)},
		"SmsSdkAppId":      config.AppID,
		"SignName":         config.SignName,
		"TemplateId":       config.TemplateID,
		"TemplateParamSet": []string{code},
	}
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	request, err := http.NewRequest(http.MethodPost, requestURL, bytes.NewReader(payloadBytes))
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/json; charset=utf-8")
	request.Header.Set("Host", host)
	request.Header.Set("X-TC-Action", "SendSms")
	request.Header.Set("X-TC-Version", "2021-01-11")
	request.Header.Set("X-TC-Region", region)
	request.Header.Set("X-TC-Timestamp", fmt.Sprintf("%d", time.Now().Unix()))
	request.Header.Set("Authorization", tencentCloudAuthorization(request, payloadBytes, config.AccessKey, config.SecretKey))

	response, err := smsHTTPClient.Do(request)
	if err != nil {
		return "", err
	}
	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		return "", err
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return "", fmt.Errorf("腾讯云短信 HTTP %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed struct {
		Response struct {
			RequestID     string `json:"RequestId"`
			SendStatusSet []struct {
				SerialNo       string `json:"SerialNo"`
				Code           string `json:"Code"`
				Message        string `json:"Message"`
				Fee            int    `json:"Fee"`
				PhoneNumber    string `json:"PhoneNumber"`
				SessionContext string `json:"SessionContext"`
			} `json:"SendStatusSet"`
			Error *struct {
				Code    string `json:"Code"`
				Message string `json:"Message"`
			} `json:"Error"`
		} `json:"Response"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", err
	}
	if parsed.Response.Error != nil {
		return "", fmt.Errorf("%s: %s", parsed.Response.Error.Code, parsed.Response.Error.Message)
	}
	if len(parsed.Response.SendStatusSet) == 0 {
		return parsed.Response.RequestID, nil
	}
	status := parsed.Response.SendStatusSet[0]
	if !strings.EqualFold(status.Code, "Ok") {
		return "", fmt.Errorf("%s: %s", status.Code, status.Message)
	}
	if status.SerialNo != "" {
		return status.SerialNo, nil
	}
	return parsed.Response.RequestID, nil
}

// sendJuheSMS posts a template message to the Juhe SMS API.
func sendJuheSMS(config SMSConfig, phone, code string) (string, error) {
	endpoint := config.Endpoint
	if endpoint == "" {
		endpoint = "https://v.juhe.cn/sms/send"
	}
	endpoint, err := services.NormalizeSystemDeliverySMSEndpoint(models.SMSProviderJuhe, endpoint)
	if err != nil {
		return "", err
	}
	templateVar := config.TemplateVar
	if templateVar == "" {
		templateVar = "#code#"
	}

	form := url.Values{}
	form.Set("mobile", phone)
	form.Set("tpl_id", config.TemplateID)
	form.Set("tpl_value", templateVar+"="+code)
	form.Set("key", config.AccessKey)

	response, err := smsHTTPClient.PostForm(endpoint, form)
	if err != nil {
		return "", err
	}
	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		return "", err
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return "", fmt.Errorf("聚合数据短信 HTTP %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed struct {
		ErrorCode int    `json:"error_code"`
		Reason    string `json:"reason"`
		Result    struct {
			SID   string `json:"sid"`
			Fee   int    `json:"fee"`
			Count int    `json:"count"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", err
	}
	if parsed.ErrorCode != 0 {
		if parsed.Reason == "" {
			parsed.Reason = "聚合数据短信发送失败"
		}
		return "", fmt.Errorf("%d: %s", parsed.ErrorCode, parsed.Reason)
	}
	return parsed.Result.SID, nil
}

// normalizeTencentPhone adds the mainland China country code to a number that has none, since
// Tencent Cloud expects E.164 numbers.
func normalizeTencentPhone(phone string) string {
	phone = strings.TrimSpace(phone)
	if strings.HasPrefix(phone, "+") {
		return phone
	}
	return "+86" + phone
}

// tencentURLAndHost returns the request URL and the host the signature covers.
func tencentURLAndHost(endpoint string) (string, string) {
	if strings.HasPrefix(endpoint, "http://") || strings.HasPrefix(endpoint, "https://") {
		parsed, err := url.Parse(endpoint)
		if err == nil && parsed.Host != "" {
			return endpoint, parsed.Host
		}
	}
	return "https://" + endpoint, endpoint
}

// tencentCloudAuthorization builds the TC3-HMAC-SHA256 Authorization header over the request's
// content type, host and payload.
func tencentCloudAuthorization(request *http.Request, payload []byte, accessKey, secretKey string) string {
	const algorithm = "TC3-HMAC-SHA256"
	const service = "sms"
	timestamp := request.Header.Get("X-TC-Timestamp")
	date := time.Unix(mustParseUnix(timestamp), 0).UTC().Format("2006-01-02")

	canonicalHeaders := "content-type:" + request.Header.Get("Content-Type") + "\n" +
		"host:" + request.Header.Get("Host") + "\n"
	signedHeaders := "content-type;host"
	hashedPayload := sha256Hex(payload)
	canonicalRequest := strings.Join([]string{
		request.Method,
		"/",
		"",
		canonicalHeaders,
		signedHeaders,
		hashedPayload,
	}, "\n")

	credentialScope := date + "/" + service + "/tc3_request"
	stringToSign := strings.Join([]string{
		algorithm,
		timestamp,
		credentialScope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")

	secretDate := hmacSHA256([]byte("TC3"+secretKey), date)
	secretService := hmacSHA256(secretDate, service)
	secretSigning := hmacSHA256(secretService, "tc3_request")
	signature := hex.EncodeToString(hmacSHA256(secretSigning, stringToSign))

	return fmt.Sprintf("%s Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		algorithm,
		accessKey,
		credentialScope,
		signedHeaders,
		signature,
	)
}

func sha256Hex(data []byte) string {
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}

// mustParseUnix reads a Unix timestamp, falling back to the current time when it is malformed.
func mustParseUnix(value string) int64 {
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return time.Now().Unix()
	}
	return parsed
}
