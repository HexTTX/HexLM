package delivery

import (
	"net/smtp"
	"testing"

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
