// Package delivery sends mail and text messages through an owner's own email and SMS services.
// It sits below the api package so that services-level and terminal code can send as well; the
// target safety checks it relies on live in the services package.
package delivery

import (
	"errors"
	"net/smtp"

	"hexlm/internal/services"
)

// ErrEmailConfigIncomplete reports that an email service lacks its host, port, account or password.
var ErrEmailConfigIncomplete = errors.New("邮件配置不完整")

// ErrSMSConfigIncomplete reports that an SMS service lacks a setting its provider requires.
var ErrSMSConfigIncomplete = errors.New("短信配置不完整")

// smsHTTPClient carries the Tencent and Juhe calls. It refuses unsafe URLs, redirects and
// resolved addresses; tests replace it to stub the providers.
var smsHTTPClient = services.NewSafeSystemDeliveryHTTPClient()

// SMSConfig is the provider settings of one SMS service.
type SMSConfig struct {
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

// Sender sends through an owner's own mail and SMS services. Its function fields are the network
// calls; tests replace them.
type Sender struct {
	SMTP    func(addr string, auth smtp.Auth, from string, to []string, msg []byte) error
	Aliyun  func(accessKey, secretKey, signName, templateID, phone, code string) (string, error)
	Tencent func(config SMSConfig, phone, code string) (string, error)
	Juhe    func(config SMSConfig, phone, code string) (string, error)
}

// NewSender returns a Sender that makes the real network calls.
func NewSender() *Sender {
	return &Sender{
		SMTP:    sendSMTPMail,
		Aliyun:  sendAliyunSMS,
		Tencent: sendTencentSMS,
		Juhe:    sendJuheSMS,
	}
}
