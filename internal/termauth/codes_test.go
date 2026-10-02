package termauth

import (
	"mime"
	netmail "net/mail"
	"net/smtp"
	"strings"
	"testing"

	"hexlm/database/models"
	"hexlm/internal/delivery"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
)

func TestCodesGoOutAsAShortMailOrTheOwnersSMSTemplate(t *testing.T) {
	var mail, phone, code string
	sender := delivery.NewSender()
	sender.SMTP = func(_ string, _ smtp.Auth, _ string, _ []string, msg []byte) error {
		mail = string(msg)
		return nil
	}
	sender.Aliyun = func(_, _, _, _, to, sent string) (string, error) {
		phone, code = to, sent
		return "biz-1", nil
	}

	emailContact, err := services.NewCodeContact(kit.ContactEmail, "amy@example.com")
	require.NoError(t, err)
	err = sendCode(sender, CodeJob{
		AppName: "绘图工坊", Purpose: models.VerifyPurposeRecover, Contact: emailContact, Code: "123456", Channel: models.SenderChannelEmail,
		Settings: map[string]string{
			models.ConfigEmailSMTPHost: "smtp.example.com", models.ConfigEmailSMTPPort: "465",
			models.ConfigEmailUsername: "noreply@example.com", models.ConfigEmailPassword: "secret",
		},
	})
	require.NoError(t, err)
	message, err := netmail.ReadMessage(strings.NewReader(mail))
	require.NoError(t, err)
	subject, err := new(mime.WordDecoder).DecodeHeader(message.Header.Get("Subject"))
	require.NoError(t, err)
	require.Equal(t, "绘图工坊验证码", subject, "the subject arrives as written")
	require.NotContains(t, message.Header.Get("Subject"), "绘图", "the header itself is plain ASCII")
	require.Contains(t, mail, "你正在找回绘图工坊的口令，验证码 123456，10 分钟内有效。")

	phoneContact, err := services.NewCodeContact(kit.ContactPhone, "+86 138 0013 8000")
	require.NoError(t, err)
	err = sendCode(sender, CodeJob{
		AppName: "绘图工坊", Purpose: models.VerifyPurposeSignup, Contact: phoneContact, Code: "654321", Channel: models.SenderChannelSMS,
		Settings: map[string]string{
			models.ConfigSMSProvider: models.SMSProviderAliyun, models.ConfigSMSAccessKey: "ak", models.ConfigSMSSecretKey: "sk",
			models.ConfigSMSSignName: "绘图工坊", models.ConfigSMSTemplateID: "SMS_1",
		},
	})
	require.NoError(t, err)
	require.Equal(t, "13800138000", phone, "mainland SMS services take the number without +86")
	require.Equal(t, "654321", code)
}

func TestSignUpMailNamesTheSoftware(t *testing.T) {
	body := codeMailBody(CodeJob{AppName: "Line", Purpose: models.VerifyPurposeSignup, Code: "111222"})
	require.True(t, strings.HasPrefix(body, "你正在注册Line，验证码 111222"))
}
