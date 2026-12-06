package hexlm

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termclient"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
)

func isHTTPServerURL(serverURL string) bool {
	return len(serverURL) >= 7 && strings.EqualFold(serverURL[:7], "http://")
}

func isLoopbackHost(host string) bool {
	h := strings.ToLower(host)
	return h == "localhost" || h == "127.0.0.1" || h == "::1"
}

// validateRejectURL validates URLs carried inside unauthenticated RejectPayload frames so a
// spoofed refusal cannot hand the host a dangerous scheme or control-character payload.
func validateRejectURL(raw, serverURL, field string, allowEmpty bool) error {
	if raw == "" {
		if allowEmpty {
			return nil
		}
		return fmt.Errorf("hexlm: server rejection carried an empty %s", field)
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < 0x20 || raw[i] == 0x7f {
			return fmt.Errorf("hexlm: server rejection %s contains control characters", field)
		}
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("hexlm: server rejection %s is not a valid URL: %w", field, err)
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "https" && scheme != "http" {
		return fmt.Errorf("hexlm: server rejection %s uses disallowed scheme %q", field, parsed.Scheme)
	}
	if parsed.Host == "" || parsed.User != nil || strings.ContainsRune(parsed.Host, '\\') {
		return fmt.Errorf("hexlm: server rejection %s has invalid authority", field)
	}
	host := parsed.Hostname()
	if host == "" {
		return fmt.Errorf("hexlm: server rejection %s has no host", field)
	}
	if scheme == "http" && !isLoopbackHost(host) && !isHTTPServerURL(serverURL) {
		return fmt.Errorf("hexlm: server rejection %s requires https", field)
	}
	return nil
}

// SignInOptions are what any sign-in may add to its identity.
type SignInOptions struct {
	// RebindConfirm is the user's consent to take the slot of the oldest device when the device
	// quota is full; ask before setting it, after a sign-in failed with 30.
	RebindConfirm bool
	// RebindCode is a rebind card, which also confirms the switch.
	RebindCode string
	// DeviceLabel names the device for the console; empty uses the system's name and AppVersion.
	DeviceLabel string
	// InviteCode is whose invitation a new identity came through; it is read when the sign-in
	// creates one, and a wrong code never stops it.
	InviteCode string
}

func (o SignInOptions) apply(plain *termv1.IdentityPlain) *termv1.IdentityPlain {
	plain.RebindConfirm, plain.RebindCode, plain.DeviceLabel = o.RebindConfirm, o.RebindCode, o.DeviceLabel
	return plain
}

// SignInAccount signs in with a user name, an email address or a phone number, and a password.
func (c *Client) SignInAccount(ctx context.Context, userName, password string, opts SignInOptions) error {
	return c.SignIn(ctx, opts.apply(&termv1.IdentityPlain{Mode: &termv1.IdentityPlain_Account{
		Account: &termv1.AccountIdentity{UserName: userName, UserPass: password}}}))
}

// SignInCard signs in with a card; a valid card the server has never seen opens a new identity.
func (c *Client) SignInCard(ctx context.Context, card string, opts SignInOptions) error {
	return c.SignIn(ctx, opts.apply(&termv1.IdentityPlain{Mode: &termv1.IdentityPlain_OneCard{
		OneCard: &termv1.OneCardIdentity{CardNumber: card}}}))
}

// SignInDog signs in with the hardware key behind Config.Dog.
func (c *Client) SignInDog(ctx context.Context, opts SignInOptions) error {
	return c.SignIn(ctx, opts.apply(&termv1.IdentityPlain{Mode: &termv1.IdentityPlain_HardKey{
		HardKey: &termv1.HardKeyIdentity{}}}))
}

// HumanAnswer answers the picture check: the check's ID and what the user read in the picture.
type HumanAnswer struct {
	ID   string
	Text string
}

// HumanCheck is the picture check the server wants answered before it sends a code. Show the
// picture, then ask for the code again with the answer.
type HumanCheck struct {
	ID    string
	Image []byte // PNG
	// AccountKinds lists the kinds of user name the line accepts, sent when none was given.
	AccountKinds []string
	// AgreementURL is the line's terms, to show as "signing up means you agree".
	AgreementURL string
}

func (h *HumanCheck) Error() string { return "hexlm: answer the picture check first" }

// CodeSent tells the host a code is on its way.
type CodeSent struct {
	// RetryAfter is the earliest time another code may be asked for.
	RetryAfter   time.Time
	AgreementURL string
}

// RequestSignUpCode asks for a code to open an account under userName. The first call usually
// gets a *HumanCheck back; answer it and call again.
func (c *Client) RequestSignUpCode(ctx context.Context, userName string, answer HumanAnswer) (*CodeSent, error) {
	return c.requestCode(ctx, termv1.AcctIntent_ACCT_INTENT_SIGNUP_CODE, userName, answer)
}

// RequestRecoverCode asks for a code to set a new password on the account under userName.
func (c *Client) RequestRecoverCode(ctx context.Context, userName string, answer HumanAnswer) (*CodeSent, error) {
	return c.requestCode(ctx, termv1.AcctIntent_ACCT_INTENT_RECOVER_CODE, userName, answer)
}

func (c *Client) requestCode(ctx context.Context, intent termv1.AcctIntent, userName string, answer HumanAnswer) (*CodeSent, error) {
	account := &termv1.AccountIdentity{UserName: userName, AcctIntent: intent}
	if answer.ID != "" {
		account.HumanProof = answer.ID + ":" + answer.Text
	}
	err := c.SignIn(ctx, &termv1.IdentityPlain{Mode: &termv1.IdentityPlain_Account{Account: account}})
	var refusal *StatusError
	if !errors.As(err, &refusal) {
		if err == nil {
			err = errors.New("hexlm: the server opened a session for a code request")
		}
		return nil, err
	}
	switch refusal.Status {
	case termv1.Status_STATUS_VERIFY_CODE_SENT:
		agreementURL := refusal.Reject.GetAgreementUrl()
		if err := validateRejectURL(agreementURL, c.cfg.ServerURL, "agreement_url", true); err != nil {
			return nil, err
		}
		return &CodeSent{RetryAfter: refusal.RetryAfter(), AgreementURL: agreementURL}, nil
	case termv1.Status_STATUS_HUMAN_CHECK_FAILED:
		agreementURL := refusal.Reject.GetAgreementUrl()
		if err := validateRejectURL(agreementURL, c.cfg.ServerURL, "agreement_url", true); err != nil {
			return nil, err
		}
		return nil, &HumanCheck{ID: refusal.Reject.GetHumanId(), Image: refusal.Reject.GetHumanImage(),
			AccountKinds: refusal.Reject.GetAccountKinds(), AgreementURL: agreementURL}
	}
	return nil, err
}

// SignUp opens the account with the code that was sent and signs it in.
func (c *Client) SignUp(ctx context.Context, userName, code, password string, opts SignInOptions) error {
	return c.SignIn(ctx, opts.apply(&termv1.IdentityPlain{Mode: &termv1.IdentityPlain_Account{Account: &termv1.AccountIdentity{
		UserName: userName, UserPass: password, AcctIntent: termv1.AcctIntent_ACCT_INTENT_SIGNUP, VerifyCode: code, InviteCode: opts.InviteCode}}}))
}

// Recover sets a new password with the code that was sent and signs in; the identity's other
// sessions end.
func (c *Client) Recover(ctx context.Context, userName, code, password string, opts SignInOptions) error {
	return c.SignIn(ctx, opts.apply(&termv1.IdentityPlain{Mode: &termv1.IdentityPlain_Account{Account: &termv1.AccountIdentity{
		UserName: userName, UserPass: password, AcctIntent: termv1.AcctIntent_ACCT_INTENT_RECOVER, VerifyCode: code}}}))
}

// Personal third-party providers, and the kind the server names enterprise single sign-on.
const (
	ProviderWechat = "wechat"
	ProviderQQ     = "qq"
	ProviderDouyin = "douyin"
	issuerOIDC     = "oidc"
)

// OAuthPrompt is what the host shows while a third-party sign-in waits for the user.
type OAuthPrompt struct {
	ProviderID string
	// URL is the provider's authorization page.
	URL string
	// Browser is set for enterprise single sign-on, which opens in the system browser; the
	// personal providers show their QR code in an embedded page.
	Browser      bool
	AgreementURL string
}

// OAuthHandlers are the host's part in a third-party sign-in.
type OAuthHandlers struct {
	// Show displays the authorization page once the server issued a ticket.
	Show func(OAuthPrompt)
	// ConfirmRebind asks the user whether to take the oldest device's slot when the device quota
	// turns out full after authorizing; nil declines.
	ConfirmRebind func() bool
}

// SignInOAuth signs in through a third-party provider: wechat, qq, douyin, or the ProviderID of
// an enterprise single sign-on listed in Config.SSO. It shows the authorization page through the
// handlers, then polls at the pace the server sets until the user authorized (success), the ticket
// expired (28), the provider refused (33), the identity provider could not be reached (31), or
// ctx ends.
func (c *Client) SignInOAuth(ctx context.Context, providerID string, h OAuthHandlers, opts SignInOptions) error {
	plain := opts.apply(&termv1.IdentityPlain{Mode: &termv1.IdentityPlain_Oauth{
		Oauth: &termv1.OAuthIdentity{ProviderId: providerID, InviteCode: opts.InviteCode}}})
	return c.pollOAuth(ctx, providerID, h,
		func() error { return c.SignIn(ctx, plain) },
		func(ticket string) { plain.GetOauth().AuthTicket = ticket },
		func() bool {
			if plain.RebindConfirm || h.ConfirmRebind == nil || !h.ConfirmRebind() {
				return false
			}
			plain.RebindConfirm = true
			return true
		})
}

// pollOAuth runs one third-party flow: try, and on 27 take the ticket, show the page once, and
// try again when the server says.
func (c *Client) pollOAuth(ctx context.Context, providerID string, h OAuthHandlers, try func() error, useTicket func(string), rebind func() bool) error {
	shown := false
	for {
		err := try()
		var refusal *StatusError
		if !errors.As(err, &refusal) {
			return err
		}
		switch refusal.Status {
		case termv1.Status_STATUS_AUTH_PENDING:
			if !refusal.Authenticated && !c.cfg.AllowUnauthenticatedRejects {
				return termclient.ErrVerify
			}
			if !shown {
				useTicket(refusal.Reject.GetAuthTicket())
				prompt, err := c.oauthPrompt(providerID, refusal.Reject)
				if err != nil {
					return err
				}
				if h.Show != nil {
					h.Show(prompt)
				}
				shown = true
			}
			wait := refusal.RetryAfter().Sub(c.now())
			if wait <= 0 || wait > 10*time.Second {
				wait = 2 * time.Second
			}
			if err := sleep(ctx, wait); err != nil {
				return err
			}
		case termv1.Status_STATUS_DEVICE_QUOTA_FULL:
			if !rebind() {
				return err
			}
		default:
			return err
		}
	}
}

// oauthPrompt builds the provider's authorization link from what 27 carried. The personal
// providers' addresses are fixed; an enterprise's comes from Config.SSO.
func (c *Client) oauthPrompt(providerID string, r *termv1.RejectPayload) (OAuthPrompt, error) {
	agreementURL := r.GetAgreementUrl()
	if err := validateRejectURL(agreementURL, c.cfg.ServerURL, "agreement_url", true); err != nil {
		return OAuthPrompt{}, err
	}
	redirectURI := r.GetRedirectUri()
	if err := validateRejectURL(redirectURI, c.cfg.ServerURL, "redirect_uri", false); err != nil {
		return OAuthPrompt{}, err
	}
	prompt := OAuthPrompt{ProviderID: providerID, AgreementURL: agreementURL}
	query := url.Values{"redirect_uri": {redirectURI}, "state": {r.GetState()}, "response_type": {"code"}}
	var base string
	switch r.GetIssuer() {
	case ProviderWechat:
		base = "https://open.weixin.qq.com/connect/qrconnect"
		query.Set("appid", r.GetAppId())
		query.Set("scope", "snsapi_login")
		prompt.URL = base + "?" + query.Encode() + "#wechat_redirect"
		return prompt, nil
	case ProviderQQ:
		base = "https://graph.qq.com/oauth2.0/authorize"
		query.Set("client_id", r.GetAppId())
	case ProviderDouyin:
		base = "https://open.douyin.com/platform/oauth/connect/"
		query.Set("client_key", r.GetAppId())
		query.Set("scope", "user_info")
	case issuerOIDC:
		base = c.cfg.SSO[providerID]
		if base == "" {
			return prompt, errors.New("hexlm: Config.SSO has no authorization endpoint for " + providerID)
		}
		query.Set("client_id", r.GetAppId())
		query.Set("scope", "openid")
		query.Set("nonce", r.GetNonce())
		query.Set("code_challenge", r.GetCodeChallenge())
		query.Set("code_challenge_method", "S256")
		prompt.Browser = true
	default:
		return prompt, errors.New("hexlm: the server named an unknown provider kind " + r.GetIssuer())
	}
	joiner := "?"
	if strings.Contains(base, "?") {
		joiner = "&"
	}
	prompt.URL = base + joiner + query.Encode()
	return prompt, nil
}
