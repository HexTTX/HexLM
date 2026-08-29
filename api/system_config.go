/******************************************************************************
 *  File: api/system_config.go
 *  Description: HTTP API handlers for system / configuration, providing aliyunSMSSender and related types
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

package api

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"

	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	dysmsapi "github.com/alibabacloud-go/dysmsapi-20170525/v5/client"
	"github.com/alibabacloud-go/tea/tea"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"
)

var smtpSendMail = sendSystemDeliverySMTPMail

var errEmailConfigIncomplete = errors.New("邮件配置不完整")
var errSMSConfigIncomplete = errors.New("短信配置不完整")

const systemConfigSendFailureFormat = "发送失败: %v"

type aliyunSMSSender func(accessKey, secretKey, signName, templateID, phone, code string) (string, error)
type tencentSMSSender func(config smsProviderConfig, phone, code string) (string, error)
type juheSMSSender func(config smsProviderConfig, phone, code string) (string, error)

var sendAliyunSMSMessage aliyunSMSSender = sendAliyunSMSMessageViaAPI
var sendTencentSMSMessage tencentSMSSender = sendTencentSMSMessageViaAPI
var sendJuheSMSMessage juheSMSSender = sendJuheSMSMessageViaAPI
var smsHTTPClient = services.NewSafeSystemDeliveryHTTPClient()

type smsProviderConfig struct {
	Provider    string
	AccessKey   string
	SecretKey   string
	SignName    string
	TemplateID  string
	AppID       string
	Region      string
	Endpoint    string
	TemplateVar string
}

// GetSystemConfigs 获取系统配置（按类别）
func GetSystemConfigs(c *gin.Context) {
	category := c.Query("category") // email, sms, general

	configs, err := serviceProvider().SystemConfig().ListByCategory(category)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取配置失败"})
		return
	}

	// 转换为 map 格式方便前端使用
	result := make(map[string]interface{})
	for _, cfg := range configs {
		// 敏感字段脱敏
		value := cfg.Value
		if cfg.Encrypted || models.IsSensitiveSystemConfigKey(cfg.Key) {
			value = maskSystemConfigValue(value)
		}
		result[cfg.Key] = gin.H{
			"value":     value,
			"category":  cfg.Category,
			"encrypted": cfg.Encrypted,
		}
	}

	c.JSON(http.StatusOK, result)
}

func maskSystemConfigValue(value string) string {
	if value == "" {
		return ""
	}
	return "****"
}

// UpdateSystemConfigRequest 更新系统配置请求
type UpdateSystemConfigRequest struct {
	Configs map[string]string `json:"configs" binding:"required"`
}

// UpdateSystemConfigs 批量更新系统配置
func UpdateSystemConfigs(c *gin.Context) {
	if !requireSystemDeliverySuperAdmin(c) {
		return
	}

	category := c.Param("category") // email, sms

	var req UpdateSystemConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	if err := serviceProvider().SystemConfig().SaveCategoryConfigs(category, req.Configs); err != nil {
		if errors.Is(err, services.ErrInvalidSystemConfigCategory) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "无效的配置类别"})
			return
		}
		if errors.Is(err, services.ErrUnsafeSystemDeliveryTarget) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "投递目标不安全或格式无效"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存配置失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		Module:   "system_config",
		Action:   "update",
		TargetID: category,
		Detail:   "更新系统配置: " + category,
	})

	c.JSON(http.StatusOK, gin.H{"message": "配置已保存"})
}

// TestEmailRequest 测试邮件请求
type TestEmailRequest struct {
	To string `json:"to" binding:"required,email"`
}

// TestEmail 测试邮件发送
func TestEmail(c *gin.Context) {
	if !requireSystemDeliverySuperAdmin(c) {
		return
	}

	var req TestEmailRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入有效的邮箱地址"})
		return
	}

	subject := "HexLM 邮件配置测试"
	body := "这是一封测试邮件，如果您收到此邮件，说明邮件配置正确。"

	if err := sendEmailMessage(req.To, subject, body); err != nil {
		if errors.Is(err, errEmailConfigIncomplete) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf(systemConfigSendFailureFormat, err)})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		Module: "system_config",
		Action: "test_email",
		Detail: "测试邮件发送",
	})

	c.JSON(http.StatusOK, gin.H{"message": "测试邮件已发送"})
}

// TestSMSRequest 测试短信请求
type TestSMSRequest struct {
	Phone string `json:"phone" binding:"required"`
}

// TestSMS 测试短信发送
func TestSMS(c *gin.Context) {
	if !requireSystemDeliverySuperAdmin(c) {
		return
	}

	var req TestSMSRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入有效的手机号"})
		return
	}

	configs := getConfigsByCategory("sms")
	if !isSupportedSMSProvider(configs[models.ConfigSMSProvider]) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "不支持的短信服务商"})
		return
	}

	_, err := sendSMSWithMessageID(configs, req.Phone, "123456")
	if err != nil {
		if errors.Is(err, errSMSConfigIncomplete) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf(systemConfigSendFailureFormat, err)})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		Module: "system_config",
		Action: "test_sms",
		Detail: "测试短信发送",
	})

	c.JSON(http.StatusOK, gin.H{"message": "测试短信已发送"})
}

// getConfigsByCategory 获取指定类别的配置
func getConfigsByCategory(category string) map[string]string {
	return serviceProvider().SystemConfig().MapByCategory(category)
}

// GetConfigValue 获取单个配置值（内部使用）
func GetConfigValue(key string) string {
	return serviceProvider().SystemConfig().GetValue(key)
}

func sendEmailMessage(to, subject, body string) error {
	configs := getConfigsByCategory("email")

	host := configs[models.ConfigEmailSMTPHost]
	port := configs[models.ConfigEmailSMTPPort]
	username := configs[models.ConfigEmailUsername]
	password := configs[models.ConfigEmailPassword]
	fromName := configs[models.ConfigEmailFromName]
	if fromName == "" {
		fromName = "HexLM"
	}

	if host == "" || port == "" || username == "" || password == "" {
		return errEmailConfigIncomplete
	}
	if err := services.ValidateSystemDeliverySMTPHost(host); err != nil {
		return err
	}
	if err := services.ValidateSystemDeliverySMTPPort(port); err != nil {
		return err
	}
	smtpHost := normalizeSystemDeliverySMTPHost(host)

	msg := fmt.Sprintf("From: %s <%s>\r\nTo: %s\r\nSubject: %s\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s",
		fromName, username, to, subject, body)
	auth := smtp.PlainAuth("", username, password, smtpHost)
	addr := net.JoinHostPort(smtpHost, port)

	return smtpSendMail(addr, auth, username, []string{to}, []byte(msg))
}

func normalizeSystemDeliverySMTPHost(host string) string {
	if !strings.HasPrefix(host, "[") || !strings.HasSuffix(host, "]") {
		return host
	}

	address := strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	if _, err := netip.ParseAddr(address); err != nil {
		return host
	}
	return address
}

func requireSystemDeliverySuperAdmin(c *gin.Context) bool {
	userID, err := getUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "登录已过期，请重新登录"})
		return false
	}
	if err := serviceProvider().AdminAccount().RequireSuperAdmin(userID); err != nil {
		if errors.Is(err, services.ErrAdminAccountForbidden) {
			c.JSON(http.StatusForbidden, gin.H{"error": "无权操作系统投递配置"})
			return false
		}
		kit.Logger.Error("验证系统投递配置权限失败", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "验证权限失败"})
		return false
	}
	return true
}

func sendSystemDeliverySMTPMail(addr string, auth smtp.Auth, from string, recipients []string, message []byte) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	connection, err := services.DialSystemDeliveryContext(context.Background(), "tcp", addr)
	if err != nil {
		return err
	}
	client, err := smtp.NewClient(connection, host)
	if err != nil {
		_ = connection.Close()
		return err
	}
	defer func() { _ = client.Close() }()
	if err := configureSystemDeliverySMTP(client, host, auth); err != nil {
		return err
	}
	if err := sendSystemDeliverySMTPRecipients(client, from, recipients); err != nil {
		return err
	}
	if err := writeSystemDeliverySMTPMessage(client, message); err != nil {
		return err
	}
	return client.Quit()
}

func configureSystemDeliverySMTP(client *smtp.Client, host string, auth smtp.Auth) error {
	if ok, _ := client.Extension("STARTTLS"); ok {
		if err := client.StartTLS(&tls.Config{ServerName: host}); err != nil {
			return err
		}
	}
	if auth == nil {
		return nil
	}
	if ok, _ := client.Extension("AUTH"); !ok {
		return errors.New("smtp: server doesn't support AUTH")
	}
	return client.Auth(auth)
}

func sendSystemDeliverySMTPRecipients(client *smtp.Client, from string, recipients []string) error {
	if err := client.Mail(from); err != nil {
		return err
	}
	for _, recipient := range recipients {
		if err := client.Rcpt(recipient); err != nil {
			return err
		}
	}
	return nil
}

func writeSystemDeliverySMTPMessage(client *smtp.Client, message []byte) error {
	writer, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := writer.Write(message); err != nil {
		_ = writer.Close()
		return err
	}
	return writer.Close()
}

// ========== 短信发送实现（占位，需要根据实际 SDK 实现）==========

func sendAliyunSMSMessageViaAPI(accessKey, secretKey, signName, templateID, phone, code string) (string, error) {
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

func sendSMSWithMessageID(configs map[string]string, phone, code string) (string, error) {
	config := smsProviderConfigFromMap(configs)
	if err := validateSMSProviderConfig(config); err != nil {
		return "", err
	}

	switch config.Provider {
	case models.SMSProviderAliyun:
		return sendAliyunSMSMessage(config.AccessKey, config.SecretKey, config.SignName, config.TemplateID, phone, code)
	case models.SMSProviderTencent:
		return sendTencentSMSMessage(config, phone, code)
	case models.SMSProviderJuhe:
		return sendJuheSMSMessage(config, phone, code)
	default:
		return "", fmt.Errorf("不支持的短信服务商")
	}
}

func smsProviderConfigFromMap(configs map[string]string) smsProviderConfig {
	return smsProviderConfig{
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

func validateSMSProviderConfig(config smsProviderConfig) error {
	switch config.Provider {
	case models.SMSProviderAliyun:
		if config.AccessKey == "" || config.SecretKey == "" || config.SignName == "" || config.TemplateID == "" {
			return errSMSConfigIncomplete
		}
	case models.SMSProviderTencent:
		if config.AccessKey == "" || config.SecretKey == "" || config.SignName == "" || config.TemplateID == "" || config.AppID == "" {
			return errSMSConfigIncomplete
		}
	case models.SMSProviderJuhe:
		if config.AccessKey == "" || config.TemplateID == "" {
			return errSMSConfigIncomplete
		}
	default:
		return fmt.Errorf("不支持的短信服务商")
	}
	return nil
}

func isSupportedSMSProvider(provider string) bool {
	switch provider {
	case models.SMSProviderAliyun, models.SMSProviderTencent, models.SMSProviderJuhe:
		return true
	default:
		return false
	}
}

func sendTencentSMSMessageViaAPI(config smsProviderConfig, phone, code string) (string, error) {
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
	requestURL, host := tencentSMSURLAndHost(endpoint)

	payload := map[string]interface{}{
		"PhoneNumberSet":   []string{normalizeTencentSMSPhone(phone)},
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

func sendJuheSMSMessageViaAPI(config smsProviderConfig, phone, code string) (string, error) {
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

func normalizeTencentSMSPhone(phone string) string {
	phone = strings.TrimSpace(phone)
	if strings.HasPrefix(phone, "+") {
		return phone
	}
	return "+86" + phone
}

func tencentSMSURLAndHost(endpoint string) (string, string) {
	if strings.HasPrefix(endpoint, "http://") || strings.HasPrefix(endpoint, "https://") {
		parsed, err := url.Parse(endpoint)
		if err == nil && parsed.Host != "" {
			return endpoint, parsed.Host
		}
	}
	return "https://" + endpoint, endpoint
}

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

func mustParseUnix(value string) int64 {
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return time.Now().Unix()
	}
	return parsed
}
