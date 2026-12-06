package termauth

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"
	"hexlm/internal/termserver"
	"hexlm/internal/termsession"
)

// contactKind reads a login name as an email address when it has an "@", else as a phone number.
func contactKind(name string) kit.ContactKind {
	if strings.Contains(name, "@") {
		return kit.ContactEmail
	}
	return kit.ContactPhone
}

// signupKinds returns the account kinds sign-up is open for on the line now, with the line's
// sign-up policy: the switch lets identities be created, the policy offers account sign-up, the
// line takes account sign-ins, and the owner has a sending service enabled on the kind's channel.
// It is empty when account sign-up is closed.
func (a *attempt) signupKinds() ([]string, models.SignupPolicy, error) {
	if a.app.OAuthSignup != models.OAuthSignupFull || !lineAllows(a.app, loginModeAccount) {
		return nil, models.SignupPolicy{}, nil
	}
	policy, err := services.NewLinePolicyService(a.f.opts.DB).GetSignupPolicy(a.app.AppID)
	if err != nil || (policy.SignupMode != models.SignupModeAccount && policy.SignupMode != models.SignupModeMixed) {
		return nil, policy, err
	}
	channels, err := services.NewSenderConfigService(a.f.opts.DB).EnabledChannels(a.app.UserID)
	if err != nil {
		return nil, policy, err
	}
	var kinds []string
	for _, kind := range strings.Split(policy.AccountKinds, ",") {
		kind = strings.TrimSpace(kind)
		if (kind == string(kit.ContactEmail) || kind == string(kit.ContactPhone)) && channels[services.CodeChannel(kit.ContactKind(kind))] {
			kinds = append(kinds, kind)
		}
	}
	return kinds, policy, nil
}

// recoverKinds returns the kinds a forgotten password can be recovered through: the channels the
// owner has a sending service enabled on. The sign-up switch plays no part.
func (a *attempt) recoverKinds() ([]string, error) {
	channels, err := services.NewSenderConfigService(a.f.opts.DB).EnabledChannels(a.app.UserID)
	if err != nil {
		return nil, err
	}
	var kinds []string
	for _, kind := range []kit.ContactKind{kit.ContactEmail, kit.ContactPhone} {
		if channels[services.CodeChannel(kind)] {
			kinds = append(kinds, string(kind))
		}
	}
	return kinds, nil
}

// askHuman answers a code request that brought no right answer with a new question. A sign-up
// request also learns the kinds it may use and the owner's agreement link.
func (a *attempt) askHuman(kinds []string, agreementURL string) termserver.Outcome {
	id, image, err := a.f.opts.HumanCheck.Ask(a.ctx)
	if err != nil {
		return internalError("code request could not draw a human check", err)
	}
	return termserver.Outcome{Status: termv1.Status_STATUS_HUMAN_CHECK_FAILED, Reject: &termv1.RejectPayload{
		HumanId: id, HumanImage: image, AccountKinds: kinds, AgreementUrl: agreementURL,
	}}
}

// requestCode asks for a sign-up or recovery code. With an empty user name it only fetches a
// question of the human check. A code goes out only after a right answer, under the daily cap and
// the resend wait. It answers 36 alike whether the contact is registered, unknown or unverified,
// and logs every request that passed the human check, so neither the answer nor the cap tells
// them apart.
func (a *attempt) requestCode(identity *termv1.AccountIdentity, purpose string) termserver.Outcome {
	var kinds []string
	agreementURL := ""
	if purpose == models.VerifyPurposeSignup {
		open, policy, err := a.signupKinds()
		if err != nil {
			return internalError("code request could not read the sign-up settings", err)
		}
		kinds, agreementURL = open, policy.AgreementURL
	} else {
		if !lineAllows(a.app, loginModeAccount) {
			return reject(termv1.Status_STATUS_AUTH_FAILED)
		}
		open, err := a.recoverKinds()
		if err != nil {
			return internalError("code request could not read the sending services", err)
		}
		kinds = open
	}
	if len(kinds) == 0 {
		return reject(termv1.Status_STATUS_SIGNUP_CLOSED)
	}
	askKinds := kinds
	if purpose != models.VerifyPurposeSignup {
		askKinds = nil
	}
	name := strings.TrimSpace(identity.GetUserName())
	if name == "" {
		return a.askHuman(askKinds, agreementURL)
	}
	kind := contactKind(name)
	if !slices.Contains(kinds, string(kind)) {
		return reject(termv1.Status_STATUS_SIGNUP_CLOSED)
	}
	contact, err := services.NewCodeContact(kind, name)
	if err != nil {
		return reject(termv1.Status_STATUS_FRAME_MALFORMED)
	}
	passed, err := a.f.opts.HumanCheck.Check(a.ctx, identity.GetHumanProof())
	if err != nil {
		return internalError("code request could not check the human check", err)
	}
	if !passed {
		return a.askHuman(askKinds, agreementURL)
	}

	release, ok := a.f.admission.enterLookup(a.app.AppID)
	if !ok {
		return retryAt(termv1.Status_STATUS_BOOTSTRAP_ADMIT_FULL, a.f.admission.retryAt(a.now, false))
	}
	defer release()
	codes := services.NewVerifyCodeService(a.f.opts.DB).WithContext(a.ctx)
	request := services.CodeRequest{App: a.app, Purpose: purpose, Contact: contact, Now: a.now}
	next, capped, err := codes.Gate(request)
	if err != nil {
		return internalError("code request could not read the send log", err)
	}
	if capped {
		return retryAt(termv1.Status_STATUS_RATE_LIMITED, next)
	}
	if !next.IsZero() {
		return codeSent(next, agreementURL)
	}
	// A replayed frame must not send again; the nonce is recorded like an accepted sign-in's.
	err = services.NewBootNonceService(a.f.opts.DB).WithContext(a.ctx).Record(a.app.AppID, a.nonceHash, a.now)
	if errors.Is(err, services.ErrBootNonceSeen) {
		return reject(termv1.Status_STATUS_REPLAYED)
	}
	if err != nil {
		return internalError("code request could not record its nonce", err)
	}
	resend := a.now.Add(services.VerifyCodeResend)

	if purpose == models.VerifyPurposeRecover {
		found, err := services.NewIdentityService(a.f.opts.DB).WithContext(a.ctx).FindByContact(a.app.AppID, kind, contact.Normalized)
		if err != nil && !errors.Is(err, services.ErrEndUserNotFound) {
			return internalError("code request could not look a contact up", err)
		}
		if found == nil || found.EndUser.Mode != models.EndUserModeAccount || found.Credential.ContactVerifiedAt == nil {
			if err := codes.Skip(request); err != nil {
				return internalError("code request could not log a skipped request", err)
			}
			return codeSent(resend, agreementURL)
		}
	}
	channel := services.CodeChannel(kind)
	sender, settings, err := services.NewSenderConfigService(a.f.opts.DB).EnabledSender(a.app.UserID, channel)
	if err != nil {
		return internalError("code request could not read the sending service", err)
	}
	if sender == nil {
		// The owner turned the channel off a moment ago.
		return reject(termv1.Status_STATUS_SIGNUP_CLOSED)
	}
	code, logID, err := codes.Issue(request, sender.ID)
	if err != nil {
		return internalError("code request could not write a code", err)
	}
	a.f.opts.Codes.Deliver(CodeJob{
		LogID: logID, AppName: a.app.Name, Purpose: purpose, Contact: contact, Code: code, Channel: channel, Settings: settings,
	})
	return codeSent(resend, agreementURL)
}

// codeSent accepts a code request; next is the earliest moment the contact may ask again.
func codeSent(next time.Time, agreementURL string) termserver.Outcome {
	return termserver.Outcome{Status: termv1.Status_STATUS_VERIFY_CODE_SENT, Reject: &termv1.RejectPayload{
		RetryAfter: termserver.UnixMilli(next), AgreementUrl: agreementURL,
	}}
}

// codeFields reads the contact, the code, the new password and the device of a sign-up or
// recovery; a missing field or a contact that is no email or phone is a malformed frame.
func codeFields(identity *termv1.AccountIdentity) (services.CodeContact, string, string, string, bool) {
	name, code := strings.TrimSpace(identity.GetUserName()), strings.TrimSpace(identity.GetVerifyCode())
	password, deviceID := identity.GetUserPass(), strings.TrimSpace(identity.GetDeviceId())
	if name == "" || code == "" || password == "" || deviceID == "" {
		return services.CodeContact{}, "", "", "", false
	}
	contact, err := services.NewCodeContact(contactKind(name), name)
	if err != nil {
		return services.CodeContact{}, "", "", "", false
	}
	return contact, code, password, deviceID, true
}

// signUp opens an account with a code sent to its contact and signs the device in, like a login.
// A contact already registered answers 40: its owner received the code, so nobody else learns it.
func (a *attempt) signUp(identity *termv1.AccountIdentity) termserver.Outcome {
	kinds, _, err := a.signupKinds()
	if err != nil {
		return internalError("sign-up could not read the sign-up settings", err)
	}
	contact, code, password, deviceID, ok := codeFields(identity)
	if !ok {
		return reject(termv1.Status_STATUS_FRAME_MALFORMED)
	}
	a.log.LoginMethod = "signup"
	if !slices.Contains(kinds, string(contact.Kind)) {
		return a.fail(reject(termv1.Status_STATUS_SIGNUP_CLOSED), "signup_closed")
	}
	subject := nameSubject(contact.Normalized)
	if until, blocked := a.f.gate.wait(a.app.AppID, subject, a.req.Source, a.now); blocked {
		return a.fail(retryAt(termv1.Status_STATUS_AUTH_THROTTLED, until), "throttled")
	}
	if kit.ValidateAccountPassword(password) != nil {
		return reject(termv1.Status_STATUS_PASSWORD_REJECTED)
	}
	release, ok := a.f.admission.enterAccount(a.app.AppID)
	if !ok {
		return retryAt(termv1.Status_STATUS_BOOTSTRAP_ADMIT_FULL, a.f.admission.retryAt(a.now, false))
	}
	defer release()

	err = services.NewVerifyCodeService(a.f.opts.DB).WithContext(a.ctx).Check(a.app.AppID, models.VerifyPurposeSignup, contact.Digest, code, a.now)
	if errors.Is(err, services.ErrVerifyCodeInvalid) {
		a.f.gate.fail(a.app.AppID, subject, a.req.Source, a.now)
		return a.fail(reject(termv1.Status_STATUS_VERIFY_CODE_INVALID), "wrong_code")
	}
	if err != nil {
		return internalError("sign-up could not check a code", err)
	}
	var passwordHash string
	_, err = a.f.admission.hashForSource(a.ctx, a.req.Source, func() (bool, error) {
		var hashErr error
		passwordHash, hashErr = kit.HashUserPass(password)
		return true, hashErr
	})
	if errors.Is(err, errSourceArgon2Busy) {
		return retryAt(termv1.Status_STATUS_BOOTSTRAP_ADMIT_FULL, a.f.admission.retryAt(a.now, false))
	}
	if err != nil {
		return internalError("sign-up could not hash the password", err)
	}
	created, _, err := services.NewIdentityService(a.f.opts.DB).WithContext(a.ctx).SignUp(services.SignUpInput{
		App: a.app, Contact: contact, PasswordHash: passwordHash, InviteCode: identity.GetInviteCode(), Now: a.now,
	})
	if errors.Is(err, services.ErrEmailTaken) || errors.Is(err, services.ErrPhoneTaken) {
		return a.fail(reject(termv1.Status_STATUS_SUBJECT_TAKEN), "contact_taken")
	}
	if err != nil {
		return internalError("sign-up could not create the account", err)
	}
	a.f.gate.pass(a.app.AppID, subject, a.req.Source)
	a.log.UserID = created.EndUser.EndUserID
	return a.issue(created, deviceID)
}

// recover sets a new password with a code sent to the account's verified contact, ends every
// other device of the account, and signs this device in. The sign-up switch plays no part.
func (a *attempt) recover(identity *termv1.AccountIdentity) termserver.Outcome {
	contact, code, password, deviceID, ok := codeFields(identity)
	if !ok {
		return reject(termv1.Status_STATUS_FRAME_MALFORMED)
	}
	a.log.LoginMethod = "recover"
	if !lineAllows(a.app, loginModeAccount) {
		return a.fail(reject(termv1.Status_STATUS_AUTH_FAILED), "mode_closed")
	}
	identities := services.NewIdentityService(a.f.opts.DB).WithContext(a.ctx)
	found, err := identities.FindByContact(a.app.AppID, contact.Kind, contact.Normalized)
	if err != nil && !errors.Is(err, services.ErrEndUserNotFound) {
		return internalError("recovery could not look a contact up", err)
	}
	subject := nameSubject(contact.Normalized)
	if found != nil {
		subject = idSubject(found.EndUser.EndUserID)
	}
	if until, blocked := a.f.gate.wait(a.app.AppID, subject, a.req.Source, a.now); blocked {
		return a.fail(retryAt(termv1.Status_STATUS_AUTH_THROTTLED, until), "throttled")
	}
	if kit.ValidateAccountPassword(password) != nil {
		return reject(termv1.Status_STATUS_PASSWORD_REJECTED)
	}
	release, ok := a.f.admission.enterAccount(a.app.AppID)
	if !ok {
		return retryAt(termv1.Status_STATUS_BOOTSTRAP_ADMIT_FULL, a.f.admission.retryAt(a.now, false))
	}
	defer release()

	err = services.NewVerifyCodeService(a.f.opts.DB).WithContext(a.ctx).Check(a.app.AppID, models.VerifyPurposeRecover, contact.Digest, code, a.now)
	if err != nil && !errors.Is(err, services.ErrVerifyCodeInvalid) {
		return internalError("recovery could not check a code", err)
	}
	if err != nil || found == nil || found.EndUser.Mode != models.EndUserModeAccount || found.Credential.ContactVerifiedAt == nil {
		a.f.gate.fail(a.app.AppID, subject, a.req.Source, a.now)
		return a.fail(reject(termv1.Status_STATUS_VERIFY_CODE_INVALID), "wrong_code")
	}
	a.log.UserID = found.EndUser.EndUserID
	if found.Credential.OrganizationID != nil {
		// A shared enterprise password belongs to everyone on the seat list; only the owner resets it.
		return a.fail(reject(termv1.Status_STATUS_SHARED_CRED_LOCKED), "shared_credential")
	}
	var passwordHash string
	_, err = a.f.admission.hashForSource(a.ctx, a.req.Source, func() (bool, error) {
		var hashErr error
		passwordHash, hashErr = kit.HashUserPass(password)
		return true, hashErr
	})
	if errors.Is(err, errSourceArgon2Busy) {
		return retryAt(termv1.Status_STATUS_BOOTSTRAP_ADMIT_FULL, a.f.admission.retryAt(a.now, false))
	}
	if err != nil {
		return internalError("recovery could not hash the password", err)
	}
	err = identities.RecoverPasswordWithHash(a.app.AppID, found.EndUser.EndUserID, passwordHash, a.now)
	if err != nil {
		return internalError("recovery could not set the password", err)
	}
	// Whoever was signed in before loses the session with its chain, which RecoverPassword revoked.
	a.f.store().End(termsession.Match{AppIDs: []string{a.app.AppID}, EndUserID: found.EndUser.EndUserID}, termsession.EndDisconnected, a.now)
	a.f.gate.clear(a.app.AppID, subject, a.req.Source)
	return a.issue(found, deviceID)
}
