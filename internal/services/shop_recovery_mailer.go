package services

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/smtp"
	"strings"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
)

const (
	ShopRecoveryNotificationEvent    = "order.recovery"
	ShopRecoveryNotificationTemplate = "shop-order-recovery"
)

var ErrShopRecoveryDeliveryInvalid = errors.New("invalid shop recovery delivery")

// ShopRecoveryMailer owns the narrow plaintext-email boundary for recovery
// messages. The public API only creates durable tasks; this worker decrypts a
// recipient immediately before SMTP dispatch.
type ShopRecoveryMailer struct {
	db       *gorm.DB
	sendMail func(context.Context, string, string, string, string, string, []byte) error
}

func NewShopRecoveryMailer(db ...*gorm.DB) *ShopRecoveryMailer {
	return &ShopRecoveryMailer{
		db:       selectServiceDB(db...),
		sendMail: sendShopRecoverySMTPMail,
	}
}

func (m *ShopRecoveryMailer) Send(ctx context.Context, delivery *models.ShopNotificationDelivery) error {
	if m == nil || m.db == nil || delivery == nil || delivery.EventType != ShopRecoveryNotificationEvent {
		return ErrShopRecoveryDeliveryInvalid
	}
	var access models.ShopOrderAccess
	if err := m.db.WithContext(ctx).Where("order_id = ? AND app_id = ?", delivery.OrderID, delivery.AppID).First(&access).Error; err != nil {
		return err
	}
	// A newer request has superseded this task, or a successful reset consumed
	// it. Treat it as a safe no-op so stale generations never reach SMTP.
	if access.RecoveryGenerationID != delivery.GenerationID || access.RecoveryCodeConsumedAt != nil || access.RecoveryCodeExpiresAt == nil || !time.Now().UTC().Before(access.RecoveryCodeExpiresAt.UTC()) {
		return nil
	}
	security := NewShopOrderSecurityService(m.db)
	recipient, err := security.DecryptOrderEmail(&access)
	if err != nil {
		return err
	}
	code, err := security.RecoveryCode(&access)
	if err != nil {
		return err
	}
	configs := NewSystemConfigService(m.db).MapByCategory("email")
	host := strings.TrimSpace(configs[models.ConfigEmailSMTPHost])
	port := strings.TrimSpace(configs[models.ConfigEmailSMTPPort])
	username := strings.TrimSpace(configs[models.ConfigEmailUsername])
	password := configs[models.ConfigEmailPassword]
	fromName := strings.TrimSpace(configs[models.ConfigEmailFromName])
	if host == "" || port == "" || username == "" || password == "" {
		return errors.New("shop recovery email configuration is incomplete")
	}
	if fromName == "" {
		fromName = "HexLM"
	}
	if err := ValidateSystemDeliverySMTPHost(host); err != nil {
		return err
	}
	if err := ValidateSystemDeliverySMTPPort(port); err != nil {
		return err
	}
	host = normalizeShopRecoverySMTPHost(host)
	message := fmt.Sprintf("From: %s <%s>\r\nTo: %s\r\nSubject: HexLM 订单查询密码重置验证码\r\nMessage-ID: %s\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n您的订单查询密码重置验证码为：%s\n验证码将在 10 分钟后失效。\n如非本人操作，请忽略此邮件。\n", fromName, username, recipient, delivery.MessageID, code)
	return m.sendMail(ctx, net.JoinHostPort(host, port), host, username, password, recipient, []byte(message))
}

func normalizeShopRecoverySMTPHost(host string) string {
	if !strings.HasPrefix(host, "[") || !strings.HasSuffix(host, "]") {
		return host
	}
	address := strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	if _, err := netip.ParseAddr(address); err != nil {
		return host
	}
	return address
}

func sendShopRecoverySMTPMail(ctx context.Context, addr, host, username, password, recipient string, message []byte) error {
	connection, err := DialSystemDeliveryContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	client, err := smtp.NewClient(connection, host)
	if err != nil {
		_ = connection.Close()
		return err
	}
	defer func() { _ = client.Close() }()
	if ok, _ := client.Extension("STARTTLS"); ok {
		if err := client.StartTLS(&tls.Config{ServerName: host}); err != nil {
			return err
		}
	}
	if ok, _ := client.Extension("AUTH"); !ok {
		return errors.New("smtp: server does not support AUTH")
	}
	if err := client.Auth(smtp.PlainAuth("", username, password, host)); err != nil {
		return err
	}
	if err := client.Mail(username); err != nil {
		return err
	}
	if recipient == "" {
		return ErrShopRecoveryDeliveryInvalid
	}
	if err := client.Rcpt(recipient); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := writer.Write(message); err != nil {
		_ = writer.Close()
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	return client.Quit()
}
