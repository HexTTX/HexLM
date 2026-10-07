package termauth_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/kit"
	"hexlm/internal/services"
	"hexlm/internal/termauth"

	"github.com/stretchr/testify/require"
)

// fakeHuman asks one question whose right answer is "right".
type fakeHuman struct{}

func (fakeHuman) Ask(context.Context) (string, []byte, error) { return "q1", []byte("png"), nil }

func (fakeHuman) Check(_ context.Context, proof string) (bool, error) {
	return proof == "q1:right", nil
}

// inbox keeps the codes that would have gone out.
type inbox struct {
	mu   sync.Mutex
	jobs []termauth.CodeJob
}

func (b *inbox) Deliver(job termauth.CodeJob) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.jobs = append(b.jobs, job)
}

func (b *inbox) count() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.jobs)
}

func (b *inbox) last(t *testing.T) termauth.CodeJob {
	t.Helper()
	b.mu.Lock()
	defer b.mu.Unlock()
	require.NotEmpty(t, b.jobs)
	return b.jobs[len(b.jobs)-1]
}

// newSignupHarness opens account sign-up on the line for email and phone, with a one-hour gift and
// both of the owner's sending services enabled.
func newSignupHarness(t *testing.T) (*harness, *inbox) {
	box := &inbox{}
	h := newHarness(t, func(h *harness) {
		h.app.OAuthSignup = models.OAuthSignupFull
		h.human, h.codes = fakeHuman{}, box
	})
	require.NoError(t, h.db.Create(&models.SignupPolicy{
		AppID: lineID, SignupMode: models.SignupModeAccount, ScanIssuers: "wechat", AccountKinds: "email,phone",
		AgreementURL: "https://example.com/terms", GiftEnabled: true, GiftMinutes: 60,
	}).Error)
	h.addSender(models.SenderChannelEmail, models.SenderProviderSMTP)
	h.addSender(models.SenderChannelSMS, models.SMSProviderAliyun)
	return h, box
}

func (h *harness) addSender(channel, provider string) {
	h.t.Helper()
	secret, err := kit.EncryptKey("secret")
	require.NoError(h.t, err)
	require.NoError(h.t, h.db.Create(&models.SenderConfig{
		ID: channel + "-sender", UserID: h.app.UserID, Channel: channel, Provider: provider, Name: channel, Secret: secret, Enabled: true,
	}).Error)
}

func askIdentity(intent termv1.AcctIntent, name, proof string) *termv1.IdentityPlain {
	return &termv1.IdentityPlain{Mode: &termv1.IdentityPlain_Account{Account: &termv1.AccountIdentity{
		UserName: name, AcctIntent: intent, HumanProof: proof,
	}}}
}

func codeIdentity(intent termv1.AcctIntent, name, code, pass, device string) *termv1.IdentityPlain {
	return &termv1.IdentityPlain{Mode: &termv1.IdentityPlain_Account{Account: &termv1.AccountIdentity{
		UserName: name, AcctIntent: intent, VerifyCode: code, UserPass: pass, DeviceId: device,
	}}}
}

func (h *harness) ask(intent termv1.AcctIntent, name, proof string) *termv1.RejectPayload {
	h.t.Helper()
	result, _ := h.signIn(h.wireVersion(), askIdentity(intent, name, proof))
	require.NotNil(h.t, result.Reject, "status %v", result.Status)
	h.lastStatus = result.Status
	return result.Reject
}

func TestAccountSignUpAsksAHumanSendsACodeAndSignsIn(t *testing.T) {
	h, box := newSignupHarness(t)

	// An empty user name fetches the question and what the sign-up page needs.
	payload := h.ask(termv1.AcctIntent_ACCT_INTENT_SIGNUP_CODE, "", "")
	require.Equal(t, termv1.Status_STATUS_HUMAN_CHECK_FAILED, h.lastStatus)
	require.Equal(t, "q1", payload.GetHumanId())
	require.Equal(t, []byte("png"), payload.GetHumanImage())
	require.Equal(t, []string{"email", "phone"}, payload.GetAccountKinds())
	require.Equal(t, "https://example.com/terms", payload.GetAgreementUrl())

	// A wrong answer gets a new question and sends nothing.
	h.ask(termv1.AcctIntent_ACCT_INTENT_SIGNUP_CODE, "Amy@Example.com", "q1:wrong")
	require.Equal(t, termv1.Status_STATUS_HUMAN_CHECK_FAILED, h.lastStatus)
	require.Zero(t, box.count())

	payload = h.ask(termv1.AcctIntent_ACCT_INTENT_SIGNUP_CODE, "Amy@Example.com", "q1:right")
	require.Equal(t, termv1.Status_STATUS_VERIFY_CODE_SENT, h.lastStatus)
	require.EqualValues(t, h.now.Add(services.VerifyCodeResend).UnixMilli(), payload.GetRetryAfter())
	require.Equal(t, "https://example.com/terms", payload.GetAgreementUrl())
	job := box.last(t)
	require.Regexp(t, `^\d{6}$`, job.Code)
	require.Equal(t, "amy@example.com", job.Contact.Normalized)
	require.Equal(t, models.SenderChannelEmail, job.Channel)
	require.Equal(t, models.VerifyPurposeSignup, job.Purpose)
	require.Equal(t, "Line", job.AppName)
	var logged models.CodeSendLog
	require.NoError(t, h.db.Take(&logged).Error)
	require.Equal(t, models.CodeSendQueued, logged.Result)
	require.Equal(t, "a***@example.com", logged.ContactMasked)
	require.Equal(t, "email-sender", *logged.SenderConfigID)

	// Within the resend wait the answer names the same moment and nothing more goes out.
	payload = h.ask(termv1.AcctIntent_ACCT_INTENT_SIGNUP_CODE, "amy@example.com", "q1:right")
	require.Equal(t, termv1.Status_STATUS_VERIFY_CODE_SENT, h.lastStatus)
	require.EqualValues(t, h.now.Add(services.VerifyCodeResend).UnixMilli(), payload.GetRetryAfter())
	require.Equal(t, 1, box.count())

	result, _ := h.signIn(h.wireVersion(), codeIdentity(termv1.AcctIntent_ACCT_INTENT_SIGNUP, "amy@example.com", job.Code, "weak", "pc-1"))
	require.Equal(t, termv1.Status_STATUS_PASSWORD_REJECTED, result.Status, "the password is checked before the code is spent")
	result, _ = h.signIn(h.wireVersion(), codeIdentity(termv1.AcctIntent_ACCT_INTENT_SIGNUP, "amy@example.com", "000000", password, "pc-1"))
	require.Equal(t, termv1.Status_STATUS_VERIFY_CODE_INVALID, result.Status)

	boot := h.mustSignIn(codeIdentity(termv1.AcctIntent_ACCT_INTENT_SIGNUP, "amy@example.com", job.Code, password, "pc-1"))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, h.heartbeat(boot.Session))
	amy, err := services.NewIdentityService(h.db).FindByContact(lineID, kit.ContactEmail, "amy@example.com")
	require.NoError(t, err)
	require.NotNil(t, amy.Credential.ContactVerifiedAt, "the code proved the contact")
	require.True(t, amy.Entitlement.TrialGrant, "the sign-up gift is a free grant")
	require.NotNil(t, amy.Entitlement.ExpiresAt)
	require.WithinDuration(t, h.now.Add(time.Hour), *amy.Entitlement.ExpiresAt, time.Second)
	logs := h.loginLogs()
	require.Equal(t, "signup", logs[len(logs)-1].LoginMethod)
	require.Equal(t, "success", logs[len(logs)-1].Status)

	// The code is spent; and a password now signs the account in by its email.
	result, _ = h.signIn(h.wireVersion(), codeIdentity(termv1.AcctIntent_ACCT_INTENT_SIGNUP, "amy@example.com", job.Code, password, "pc-2"))
	require.Equal(t, termv1.Status_STATUS_VERIFY_CODE_INVALID, result.Status)
	h.mustSignIn(accountIdentity("amy@example.com", password, "pc-1"))

	// A registered contact still gets a code; signing up with it says the contact is taken.
	h.now = h.now.Add(services.VerifyCodeResend)
	h.ask(termv1.AcctIntent_ACCT_INTENT_SIGNUP_CODE, "amy@example.com", "q1:right")
	require.Equal(t, termv1.Status_STATUS_VERIFY_CODE_SENT, h.lastStatus)
	require.Equal(t, 2, box.count())
	result, _ = h.signIn(h.wireVersion(), codeIdentity(termv1.AcctIntent_ACCT_INTENT_SIGNUP, "amy@example.com", box.last(t).Code, password, "pc-2"))
	require.Equal(t, termv1.Status_STATUS_SUBJECT_TAKEN, result.Status)
}

func TestAccountSignUpPhonesAreMainlandNumbers(t *testing.T) {
	h, box := newSignupHarness(t)
	h.ask(termv1.AcctIntent_ACCT_INTENT_SIGNUP_CODE, "+86 138 0013 8000", "q1:right")
	require.Equal(t, termv1.Status_STATUS_VERIFY_CODE_SENT, h.lastStatus)
	job := box.last(t)
	require.Equal(t, models.SenderChannelSMS, job.Channel)
	require.Equal(t, "+8613800138000", job.Contact.Normalized)

	// Typed without the country code, it is the same number.
	h.mustSignIn(codeIdentity(termv1.AcctIntent_ACCT_INTENT_SIGNUP, "13800138000", job.Code, password, "pc-1"))
	h.mustSignIn(accountIdentity("+8613800138000", password, "pc-1"))

	result, _ := h.signIn(h.wireVersion(), askIdentity(termv1.AcctIntent_ACCT_INTENT_SIGNUP_CODE, "+1 415 555 0100", "q1:right"))
	require.Equal(t, termv1.Status_STATUS_FRAME_MALFORMED, result.Status, "only mainland numbers are taken")
}

func TestAccountSignUpIsClosedUnlessEveryPartIsOpen(t *testing.T) {
	h, box := newSignupHarness(t)
	closed := func(name string) {
		t.Helper()
		result, _ := h.signIn(h.wireVersion(), askIdentity(termv1.AcctIntent_ACCT_INTENT_SIGNUP_CODE, name, "q1:right"))
		require.Equal(t, termv1.Status_STATUS_SIGNUP_CLOSED, result.Status, name)
	}

	// The owner's SMS service is off: phones cannot sign up, email still can.
	require.NoError(t, h.db.Model(&models.SenderConfig{}).Where("channel = ?", models.SenderChannelSMS).Update("enabled", false).Error)
	closed("13800138000")
	require.Equal(t, []string{"email"}, h.ask(termv1.AcctIntent_ACCT_INTENT_SIGNUP_CODE, "", "").GetAccountKinds())

	// Scan sign-up only.
	require.NoError(t, h.db.Model(&models.SignupPolicy{}).Where("app_id = ?", lineID).Update("signup_mode", models.SignupModeScan).Error)
	closed("")
	closed("amy@example.com")

	// The switch lets nobody new in.
	require.NoError(t, h.db.Model(&models.SignupPolicy{}).Where("app_id = ?", lineID).Update("signup_mode", models.SignupModeMixed).Error)
	require.NoError(t, h.db.Model(&models.App{}).Where("app_id = ?", lineID).Update("oauth_signup", models.OAuthSignupBindOnly).Error)
	closed("amy@example.com")
	require.Zero(t, box.count())
}

func TestAccountRecoveryResetsThePasswordAndEndsOtherDevices(t *testing.T) {
	h, box := newSignupHarness(t)
	contact, err := services.NewCodeContact(kit.ContactEmail, "amy@example.com")
	require.NoError(t, err)
	app := h.app
	amy, _, err := services.NewIdentityService(h.db).SignUp(services.SignUpInput{App: &app, Contact: contact, Password: password, Now: h.now})
	require.NoError(t, err)
	_, err = services.NewIdentityService(h.db).CreateEndUser(services.CreateEndUserInput{
		AppID: lineID, Mode: models.EndUserModeAccount, Email: "carol@example.com", Password: password, Now: h.now,
	})
	require.NoError(t, err)
	old := h.mustSignIn(accountIdentity("amy@example.com", password, "pc-1"))
	oldChain := h.chainOf(old.Session.ID)

	// Unknown and unverified contacts answer the same and send nothing, but are logged.
	for _, name := range []string{"nobody@example.com", "carol@example.com"} {
		h.ask(termv1.AcctIntent_ACCT_INTENT_RECOVER_CODE, name, "q1:right")
		require.Equal(t, termv1.Status_STATUS_VERIFY_CODE_SENT, h.lastStatus, name)
	}
	require.Zero(t, box.count())
	var skipped int64
	require.NoError(t, h.db.Model(&models.CodeSendLog{}).Where("result = ?", models.CodeSendSkipped).Count(&skipped).Error)
	require.EqualValues(t, 2, skipped)

	// Recovery works while sign-up is switched off.
	require.NoError(t, h.db.Model(&models.App{}).Where("app_id = ?", lineID).Update("oauth_signup", models.OAuthSignupBindOnly).Error)
	h.ask(termv1.AcctIntent_ACCT_INTENT_RECOVER_CODE, "amy@example.com", "q1:right")
	require.Equal(t, termv1.Status_STATUS_VERIFY_CODE_SENT, h.lastStatus)
	job := box.last(t)
	require.Equal(t, models.VerifyPurposeRecover, job.Purpose)

	// A sign-up code does not recover, and a recovery code does not sign up.
	result, _ := h.signIn(h.wireVersion(), codeIdentity(termv1.AcctIntent_ACCT_INTENT_RECOVER, "amy@example.com", "000000", "New-Horse-42", "pc-2"))
	require.Equal(t, termv1.Status_STATUS_VERIFY_CODE_INVALID, result.Status)

	boot := h.mustSignIn(codeIdentity(termv1.AcctIntent_ACCT_INTENT_RECOVER, "amy@example.com", job.Code, "New-Horse-42", "pc-2"))
	logs := h.loginLogs()
	require.Equal(t, "recover", logs[len(logs)-1].LoginMethod)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, h.heartbeat(boot.Session))
	require.Equal(t, termv1.Status_STATUS_SESSION_EXPIRED, h.heartbeat(old.Session), "the device signed in before is ended")
	var chains []models.ReissueCredential
	require.NoError(t, h.db.Where("end_user_id = ?", amy.EndUser.EndUserID).Find(&chains).Error)
	require.Len(t, chains, 2)
	for _, chain := range chains {
		if chain.ChainID == oldChain.ChainID {
			require.NotNil(t, chain.RevokedAt, "and its chain cannot rebuild a session")
		} else {
			require.Nil(t, chain.RevokedAt, "the device that recovered keeps its chain")
		}
	}

	result, _ = h.signIn(h.wireVersion(), accountIdentity("amy@example.com", password, "pc-2"))
	require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, result.Status, "the old password is gone")
	h.mustSignIn(accountIdentity("amy@example.com", "New-Horse-42", "pc-2"))
}

func TestCodeRequestsStopAtTheDailyCapWhateverTheContact(t *testing.T) {
	h, box := newSignupHarness(t)
	// Start at the beginning of a business day, so the day does not turn during the test.
	h.now = biztime.GetBizDayStart(h.now).Add(time.Hour)
	for range 5 {
		h.ask(termv1.AcctIntent_ACCT_INTENT_RECOVER_CODE, "nobody@example.com", "q1:right")
		require.Equal(t, termv1.Status_STATUS_VERIFY_CODE_SENT, h.lastStatus)
		h.now = h.now.Add(services.VerifyCodeResend)
	}
	// Unknown contacts count like real ones, so the cap does not tell them apart.
	payload := h.ask(termv1.AcctIntent_ACCT_INTENT_SIGNUP_CODE, "nobody@example.com", "q1:right")
	require.Equal(t, termv1.Status_STATUS_RATE_LIMITED, h.lastStatus)
	require.EqualValues(t, biztime.GetBizDayStart(h.now).AddDate(0, 0, 1).UnixMilli(), payload.GetRetryAfter())
	require.Zero(t, box.count())

	// Another contact is not held back.
	h.ask(termv1.AcctIntent_ACCT_INTENT_SIGNUP_CODE, "amy@example.com", "q1:right")
	require.Equal(t, termv1.Status_STATUS_VERIFY_CODE_SENT, h.lastStatus)
}
