package delivery

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/netip"
	"net/smtp"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/services"
)

// Email sends one plain-text mail through the SMTP service that configs describes: the key/value
// form services.SenderConfigService.DeliveryConfigs returns, keyed by the models.ConfigEmail*
// constants.
//
// Returns ErrEmailConfigIncomplete when a required setting is empty. An unsafe host or port is
// rejected before any connection is made, so the credentials never reach it.
func (s *Sender) Email(configs map[string]string, to, subject, body string) error {
	host := configs[models.ConfigEmailSMTPHost]
	port := configs[models.ConfigEmailSMTPPort]
	username := configs[models.ConfigEmailUsername]
	password := configs[models.ConfigEmailPassword]
	fromName := configs[models.ConfigEmailFromName]
	if fromName == "" {
		fromName = "HexLM"
	}

	if host == "" || port == "" || username == "" || password == "" {
		return ErrEmailConfigIncomplete
	}
	if err := services.ValidateSystemDeliverySMTPHost(host); err != nil {
		return err
	}
	if err := services.ValidateSystemDeliverySMTPPort(port); err != nil {
		return err
	}
	smtpHost := normalizeSMTPHost(host)

	// Headers carry only ASCII: a sender name or subject in Chinese goes as an RFC 2047 encoded word,
	// which mailboxes show as written; raw UTF-8 headers come out garbled in many of them.
	msg := fmt.Sprintf("From: %s <%s>\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n%s",
		mime.BEncoding.Encode("UTF-8", fromName), username, to, mime.BEncoding.Encode("UTF-8", subject), body)
	auth := smtp.PlainAuth("", username, password, smtpHost)
	addr := net.JoinHostPort(smtpHost, port)

	return s.SMTP(addr, auth, username, []string{to}, []byte(msg))
}

// normalizeSMTPHost strips the brackets from an IPv6 literal so that PlainAuth compares the bare
// address with the server name; any other host is returned as it is.
func normalizeSMTPHost(host string) string {
	if !strings.HasPrefix(host, "[") || !strings.HasSuffix(host, "]") {
		return host
	}

	address := strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	if _, err := netip.ParseAddr(address); err != nil {
		return host
	}
	return address
}

// defaultSMTPTimeout bounds the full SMTP dial, TLS handshake and mail transaction so an
// unresponsive or mismatched-TLS server cannot stall the caller indefinitely.
const defaultSMTPTimeout = 15 * time.Second

type smtpDialFunc func(ctx context.Context, network, addr string) (net.Conn, error)

// sendSMTPMail does what smtp.SendMail does, but dials through the delivery dialer so that a host
// resolving to an unsafe address is refused.
func sendSMTPMail(addr string, auth smtp.Auth, from string, recipients []string, message []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), defaultSMTPTimeout)
	defer cancel()
	return sendSMTPMailWithDialer(ctx, services.DialSystemDeliveryContext, addr, auth, from, recipients, message, nil)
}

func sendSMTPMailWithDialer(ctx context.Context, dial smtpDialFunc, addr string, auth smtp.Auth, from string, recipients []string, message []byte, tlsConfig *tls.Config) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	connection, err := dial(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	deadline := time.Now().Add(defaultSMTPTimeout)
	if ctxDeadline, ok := ctx.Deadline(); ok {
		deadline = ctxDeadline
	}
	_ = connection.SetDeadline(deadline)

	cfg := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	if tlsConfig != nil {
		cfg = tlsConfig.Clone()
		if cfg.ServerName == "" {
			cfg.ServerName = host
		}
		if cfg.MinVersion == 0 {
			cfg.MinVersion = tls.VersionTLS12
		}
	}

	// Port 465 speaks implicit TLS (SMTPS) from the first byte; calling smtp.NewClient on a raw
	// TCP socket waits forever for a plaintext 220 greeting that never arrives.
	implicitTLS := port == "465"
	if implicitTLS {
		tlsConn := tls.Client(connection, cfg)
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			_ = connection.Close()
			return err
		}
		connection = tlsConn
	}

	client, err := smtp.NewClient(connection, host)
	if err != nil {
		_ = connection.Close()
		return err
	}
	defer func() { _ = client.Close() }()
	if err := configureSMTP(client, auth, cfg, implicitTLS); err != nil {
		return err
	}
	if err := sendSMTPRecipients(client, from, recipients); err != nil {
		return err
	}
	if err := writeSMTPMessage(client, message); err != nil {
		return err
	}
	return client.Quit()
}

func configureSMTP(client *smtp.Client, auth smtp.Auth, tlsConfig *tls.Config, alreadyTLS bool) error {
	if !alreadyTLS {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(tlsConfig); err != nil {
				return err
			}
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

func sendSMTPRecipients(client *smtp.Client, from string, recipients []string) error {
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

func writeSMTPMessage(client *smtp.Client, message []byte) error {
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
