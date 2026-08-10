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

var ErrShopRecoveryDeliveryInvalid = errors.New("invalid shop recovery delivery")

const shopRecoveryOrderAccessScope = "order_id = ? AND app_id = ?"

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
	if m == nil || m.db == nil || delivery == nil || !IsShopOrderMailNotificationEvent(delivery.EventType) {
		return ErrShopRecoveryDeliveryInvalid
	}
	if delivery.EventType != ShopRecoveryNotificationEvent {
		return m.sendOrderStatus(ctx, delivery)
	}
	var access models.ShopOrderAccess
	if err := m.db.WithContext(ctx).Where(shopRecoveryOrderAccessScope, delivery.OrderID, delivery.AppID).First(&access).Error; err != nil {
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

func (m *ShopRecoveryMailer) sendOrderStatus(ctx context.Context, delivery *models.ShopNotificationDelivery) error {
	var access models.ShopOrderAccess
	if err := m.db.WithContext(ctx).Where(shopRecoveryOrderAccessScope, delivery.OrderID, delivery.AppID).First(&access).Error; err != nil {
		return err
	}
	var order models.Order
	if err := m.db.WithContext(ctx).Where(shopRecoveryOrderAccessScope, delivery.OrderID, delivery.AppID).First(&order).Error; err != nil {
		return err
	}
	if !shopNotificationMatchesOrderState(delivery.EventType, order.Status) {
		return nil
	}
	var app models.App
	if err := m.db.WithContext(ctx).Where("app_id = ?", delivery.AppID).First(&app).Error; err != nil {
		return err
	}
	recipient, err := NewShopOrderSecurityService(m.db).DecryptOrderEmail(&access)
	if err != nil {
		return err
	}
	subject, body, ok := shopOrderNotificationMessage(delivery.EventType, &order, &app)
	if !ok {
		return ErrShopRecoveryDeliveryInvalid
	}
	config := NewSystemConfigService(m.db).MapByCategory("email")
	host := strings.TrimSpace(config[models.ConfigEmailSMTPHost])
	port := strings.TrimSpace(config[models.ConfigEmailSMTPPort])
	username := strings.TrimSpace(config[models.ConfigEmailUsername])
	password := config[models.ConfigEmailPassword]
	fromName := strings.TrimSpace(config[models.ConfigEmailFromName])
	if host == "" || port == "" || username == "" || password == "" {
		return errors.New("shop notification email configuration is incomplete")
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
	message := fmt.Sprintf("From: %s <%s>\r\nTo: %s\r\nSubject: %s\r\nMessage-ID: %s\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s", fromName, username, recipient, subject, delivery.MessageID, body)
	return m.sendMail(ctx, net.JoinHostPort(host, port), host, username, password, recipient, []byte(message))
}

func shopNotificationMatchesOrderState(eventType, status string) bool {
	switch eventType {
	case ShopDeliveryNotificationEvent:
		return status == models.OrderStatusDelivered || status == models.OrderStatusCompleted
	case ShopRefundedNotificationEvent:
		return status == models.OrderStatusRefunded
	case ShopRefundFailedNotificationEvent:
		return status == models.OrderStatusRefundFailed
	default:
		return false
	}
}

func shopOrderNotificationMessage(eventType string, order *models.Order, app *models.App) (string, string, bool) {
	if order == nil || app == nil {
		return "", "", false
	}
	entry := "请返回 HexLM 在线商城查询订单。"
	if app.ShopKey != nil && strings.TrimSpace(*app.ShopKey) != "" {
		entry = "商城查询入口：/shop/" + strings.TrimSpace(*app.ShopKey)
	}
	productName := strings.TrimSpace(order.ProductName)
	if productName == "" {
		productName = "订单商品"
	}
	switch eventType {
	case ShopDeliveryNotificationEvent:
		return "HexLM 订单已发货", fmt.Sprintf("您的订单 %s 已完成发货。\n商品：%s\n%s\n邮件可能因重试重复送达，请以订单状态为准。\n", order.OrderNo, productName, entry), true
	case ShopRefundedNotificationEvent:
		return "HexLM 订单退款完成", fmt.Sprintf("您的订单 %s 已完成退款。\n商品：%s\n%s\n邮件可能因重试重复送达，请以订单状态为准。\n", order.OrderNo, productName, entry), true
	case ShopRefundFailedNotificationEvent:
		return "HexLM 订单退款需要处理", fmt.Sprintf("您的订单 %s 的退款暂未完成，系统将保留处理记录。\n商品：%s\n%s\n", order.OrderNo, productName, entry), true
	default:
		return "", "", false
	}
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
