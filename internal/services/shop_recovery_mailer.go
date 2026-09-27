/******************************************************************************
 *  File: internal/services/shop_recovery_mailer.go
 *  Description: Business service for shop / mailer, providing ShopRecoveryMailer
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-09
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
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/netip"
	"net/smtp"
	"strings"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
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
	var recipient, code string
	var active bool
	err := m.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var access models.ShopOrderAccess
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(shopRecoveryOrderAccessScope, delivery.OrderID, delivery.AppID).First(&access).Error; err != nil {
			return err
		}
		// The access row is locked while the generation check and plaintext
		// derivation are performed, so a stale delivery cannot pass a snapshot.
		if access.RecoveryGenerationID != delivery.GenerationID || access.RecoveryCodeConsumedAt != nil || access.RecoveryCodeExpiresAt == nil || !time.Now().UTC().Before(access.RecoveryCodeExpiresAt.UTC()) {
			return nil
		}
		security := NewShopOrderSecurityService(tx)
		var err error
		recipient, err = security.DecryptOrderEmail(&access)
		if err != nil {
			return err
		}
		code, err = security.RecoveryCode(&access)
		if err != nil {
			return err
		}
		active = true
		return nil
	})
	if err != nil || !active {
		return err
	}
	return m.sendConfiguredMail(ctx, delivery.AppID, recipient, "HexLM 订单查询密码重置验证码", delivery.MessageID, fmt.Sprintf("您的订单查询密码重置验证码为：%s\n验证码将在 10 分钟后失效。\n如非本人操作，请忽略此邮件。\n", code), "shop recovery")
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
	return m.sendConfiguredMail(ctx, delivery.AppID, recipient, subject, delivery.MessageID, body, "shop notification")
}

// sendConfiguredMail sends through the email service of the app's owner, who is the sender of
// the store's mail.
func (m *ShopRecoveryMailer) sendConfiguredMail(ctx context.Context, appID, recipient, subject, messageID, body, description string) error {
	// Only the owner column is read, so the app's key-decrypting hook does not run.
	var owners []string
	if err := m.db.WithContext(ctx).Model(&models.App{}).Where("app_id = ?", appID).Limit(1).Pluck("user_id", &owners).Error; err != nil {
		return fmt.Errorf("load app owner: %w", err)
	}
	if len(owners) == 0 {
		return fmt.Errorf("load app owner: %w", gorm.ErrRecordNotFound)
	}
	configs, err := NewSenderConfigService(m.db).DeliveryConfigs(owners[0], models.SenderChannelEmail)
	if err != nil {
		return fmt.Errorf("load email configuration: %w", err)
	}
	host := strings.TrimSpace(configs[models.ConfigEmailSMTPHost])
	port := strings.TrimSpace(configs[models.ConfigEmailSMTPPort])
	username := strings.TrimSpace(configs[models.ConfigEmailUsername])
	password := configs[models.ConfigEmailPassword]
	fromName := strings.TrimSpace(configs[models.ConfigEmailFromName])
	if host == "" || port == "" || username == "" || password == "" {
		return fmt.Errorf("%s email configuration is incomplete", description)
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
	fromHeader, sender, err := formatShopMailAddress(username, fromName, "sender")
	if err != nil {
		return err
	}
	_, recipientAddress, err := formatShopMailAddress(recipient, "", "recipient")
	if err != nil {
		return err
	}
	for field, value := range map[string]string{"Subject": subject, "Message-ID": messageID} {
		if strings.ContainsAny(value, "\r\n") || strings.TrimSpace(value) == "" {
			return fmt.Errorf("invalid SMTP %s header", field)
		}
	}
	host = normalizeShopRecoverySMTPHost(host)
	message := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMessage-ID: %s\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s", fromHeader, recipientAddress, subject, messageID, body)
	return m.sendMail(ctx, net.JoinHostPort(host, port), host, sender, password, recipientAddress, []byte(message))
}

func formatShopMailAddress(value, name, field string) (string, string, error) {
	if strings.ContainsAny(value, "\r\n") {
		return "", "", fmt.Errorf("invalid SMTP %s address", field)
	}
	parsed, err := mail.ParseAddress(strings.TrimSpace(value))
	if err != nil || parsed.Address == "" || strings.ContainsAny(parsed.Address, "\r\n") {
		return "", "", fmt.Errorf("invalid SMTP %s address", field)
	}
	if name != "" {
		if strings.ContainsAny(name, "\r\n") {
			return "", "", fmt.Errorf("invalid SMTP display name")
		}
		return (&mail.Address{Name: name, Address: parsed.Address}).String(), parsed.Address, nil
	}
	return parsed.Address, parsed.Address, nil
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
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		select {
		case <-ctx.Done():
			_ = connection.Close()
		case <-stop:
		}
	}()
	if deadline, ok := ctx.Deadline(); ok {
		_ = connection.SetDeadline(deadline)
	}
	client, err := smtp.NewClient(connection, host)
	if err != nil {
		_ = connection.Close()
		return err
	}
	defer func() { _ = client.Close() }()
	if err := ctx.Err(); err != nil {
		return err
	}
	if ok, _ := client.Extension("STARTTLS"); !ok {
		return errors.New("smtp: server does not support STARTTLS")
	}
	if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
		return smtpContextError(ctx, err)
	}
	if ok, _ := client.Extension("AUTH"); !ok {
		return errors.New("smtp: server does not support AUTH")
	}
	if err := client.Auth(smtp.PlainAuth("", username, password, host)); err != nil {
		return smtpContextError(ctx, err)
	}
	if err := client.Mail(username); err != nil {
		return smtpContextError(ctx, err)
	}
	if recipient == "" {
		return ErrShopRecoveryDeliveryInvalid
	}
	if err := client.Rcpt(recipient); err != nil {
		return smtpContextError(ctx, err)
	}
	writer, err := client.Data()
	if err != nil {
		return smtpContextError(ctx, err)
	}
	if _, err := writer.Write(message); err != nil {
		_ = writer.Close()
		return smtpContextError(ctx, err)
	}
	if err := writer.Close(); err != nil {
		return smtpContextError(ctx, err)
	}
	return smtpContextError(ctx, client.Quit())
}

func smtpContextError(ctx context.Context, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	return err
}
