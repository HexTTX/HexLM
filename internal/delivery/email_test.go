package delivery

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"net/smtp"
	"strings"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func TestEmailRejectsUnsafeHostBeforeSMTPAuthentication(t *testing.T) {
	configs := map[string]string{
		models.ConfigEmailSMTPHost: "127.0.0.1", models.ConfigEmailSMTPPort: "2525",
		models.ConfigEmailUsername: "sender@example.com", models.ConfigEmailPassword: "smtp-password",
	}

	called := false
	sender := NewSender()
	sender.SMTP = func(string, smtp.Auth, string, []string, []byte) error {
		called = true
		return nil
	}

	err := sender.Email(configs, "recipient@example.com", "subject", "body")
	require.Error(t, err)
	require.False(t, called, "unsafe SMTP host must not receive authentication")
}

func TestEmailNormalizesBracketedIPv6SMTPHost(t *testing.T) {
	configs := map[string]string{
		models.ConfigEmailSMTPHost: "[2001:4860:4860::8888]", models.ConfigEmailSMTPPort: "587",
		models.ConfigEmailUsername: "sender@example.com", models.ConfigEmailPassword: "smtp-password",
	}

	var deliveredAddr string
	var deliveredAuth smtp.Auth
	sender := NewSender()
	sender.SMTP = func(addr string, auth smtp.Auth, _ string, _ []string, _ []byte) error {
		deliveredAddr = addr
		deliveredAuth = auth
		return nil
	}

	err := sender.Email(configs, "recipient@example.com", "subject", "body")
	require.NoError(t, err)
	require.Equal(t, "[2001:4860:4860::8888]:587", deliveredAddr)
	require.NotNil(t, deliveredAuth)
	_, _, err = deliveredAuth.Start(&smtp.ServerInfo{Name: "2001:4860:4860::8888", TLS: true})
	require.NoError(t, err)
}

func generateTestSMTPCertificate(t *testing.T, dnsName string) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: dnsName},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{dnsName},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)
	cert, err := x509.ParseCertificate(der)
	require.NoError(t, err)
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pool
}

func TestSendSMTPMailSupportsImplicitTLSOnPort465(t *testing.T) {
	const smtpHost = "smtp.example.test"
	serverCert, roots := generateTestSMTPCertificate(t, smtpHost)
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		Certificates: []tls.Certificate{serverCert},
		MinVersion:   tls.VersionTLS12,
	})
	require.NoError(t, err)
	defer func() { _ = listener.Close() }()

	received := make(chan string, 1)
	serverErr := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			serverErr <- err
			return
		}
		defer func() { _ = conn.Close() }()
		reader := bufio.NewReader(conn)
		write := func(line string) error {
			_, err := conn.Write([]byte(line + "\r\n"))
			return err
		}
		if err := write("220 smtp.example.test ESMTP"); err != nil {
			serverErr <- err
			return
		}
		var body strings.Builder
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				serverErr <- err
				return
			}
			cmd := strings.TrimSpace(line)
			switch {
			case strings.HasPrefix(cmd, "EHLO "):
				_ = write("250-smtp.example.test")
				_ = write("250 AUTH PLAIN")
			case strings.HasPrefix(cmd, "AUTH PLAIN "):
				_ = write("235 Authentication succeeded")
			case strings.HasPrefix(cmd, "MAIL FROM:"):
				_ = write("250 OK")
			case strings.HasPrefix(cmd, "RCPT TO:"):
				_ = write("250 OK")
			case cmd == "DATA":
				_ = write("354 End data with <CR><LF>.<CR><LF>")
				for {
					dataLine, err := reader.ReadString('\n')
					if err != nil {
						serverErr <- err
						return
					}
					if strings.TrimRight(dataLine, "\r\n") == "." {
						break
					}
					body.WriteString(dataLine)
				}
				_ = write("250 Queued")
			case cmd == "QUIT":
				_ = write("221 Bye")
				received <- body.String()
				serverErr <- nil
				return
			default:
				_ = write("500 unexpected command: " + cmd)
			}
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	dial := func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, listener.Addr().String())
	}
	auth := smtp.PlainAuth("", "sender@example.test", "secret", smtpHost)
	err = sendSMTPMailWithDialer(ctx, dial, net.JoinHostPort(smtpHost, "465"), auth,
		"sender@example.test", []string{"buyer@example.test"}, []byte("Subject: hi\r\n\r\nhello over smtps"),
		&tls.Config{ServerName: smtpHost, RootCAs: roots, MinVersion: tls.VersionTLS12})
	require.NoError(t, err)
	require.NoError(t, <-serverErr)
	require.Contains(t, <-received, "hello over smtps")
}

func TestSendSMTPMailRespectsDeadlineOnSilentServer(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = listener.Close() }()

	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		<-time.After(time.Second)
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	dial := func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, listener.Addr().String())
	}
	err = sendSMTPMailWithDialer(ctx, dial, "smtp.example.test:465", nil,
		"sender@example.test", []string{"buyer@example.test"}, []byte("hello"), nil)
	require.Error(t, err)
}
