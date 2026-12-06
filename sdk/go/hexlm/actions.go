package hexlm

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
)

type opIDKey struct{}

// WithOpID makes the write action sent with ctx use opID, so a host that keeps it across restarts
// gets the first outcome again instead of a second run. Without it each call gets a fresh one.
func WithOpID(ctx context.Context, opID string) context.Context {
	return context.WithValue(ctx, opIDKey{}, opID)
}

func opIDFor(ctx context.Context) string {
	if id, ok := ctx.Value(opIDKey{}).(string); ok && id != "" {
		return id
	}
	raw := make([]byte, 16)
	_, _ = rand.Read(raw)
	return hex.EncodeToString(raw)
}

// write sends an action that changes something, under one OpID across all its retries.
func (c *Client) write(ctx context.Context, plain *termv1.DailyPlain) (*termv1.DailyResult, error) {
	plain.OpId = opIDFor(ctx)
	return c.Do(ctx, plain)
}

// Redeem puts a card's entitlement onto the identity and returns the snapshot after it.
func (c *Client) Redeem(ctx context.Context, card string) (*termv1.RightsSnapshot, error) {
	out, err := c.write(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_REDEEM,
		Body: &termv1.DailyPlain_Redeem{Redeem: &termv1.RedeemReq{CardCode: card}}})
	if err != nil {
		return nil, err
	}
	return out.GetRightsSnapshot(), nil
}

// SpendCoins takes amount off the coin balance and returns the balance left.
func (c *Client) SpendCoins(ctx context.Context, amount int64) (int64, error) {
	out, err := c.write(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_COIN_SPEND,
		Body: &termv1.DailyPlain_CoinSpend{CoinSpend: &termv1.CoinSpendReq{Amount: amount}}})
	return out.GetCoinSpend().GetCoinBalance(), err
}

// ChangePassword changes the password of an account identity.
func (c *Client) ChangePassword(ctx context.Context, oldPassword, newPassword string) error {
	_, err := c.write(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_CHANGE_PASS,
		Body: &termv1.DailyPlain_ChangePass{ChangePass: &termv1.ChangePassReq{OldPass: oldPassword, NewPass: newPassword}}})
	return err
}

// SetPromoOptOut turns marketing messages off, or back on, and returns the switch as it stands.
func (c *Client) SetPromoOptOut(ctx context.Context, optOut bool) (bool, error) {
	out, err := c.write(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_PROMO_OPT_OUT,
		Body: &termv1.DailyPlain_PromoOptOut{PromoOptOut: &termv1.PromoOptOutReq{OptOut: optOut}}})
	return out.GetPromoOptOut().GetPromoOptOut(), err
}

// Unfreeze ends the running freeze early and returns how much of it went unused.
func (c *Client) Unfreeze(ctx context.Context) (time.Duration, error) {
	out, err := c.write(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_UNFREEZE,
		Body: &termv1.DailyPlain_Unfreeze{Unfreeze: &termv1.UnfreezeReq{}}})
	return time.Duration(out.GetUnfreeze().GetUnusedMs()) * time.Millisecond, err // #nosec G115 -- a span of days
}

// CheckMessages takes the messages the server holds now, handing each to OnMessage; the SDK
// already does this after each new session and whenever a heartbeat says one is waiting.
func (c *Client) CheckMessages(ctx context.Context) {
	c.fetchMessages(ctx)
}

// BindOAuth adds a third-party key to the signed-in identity, polling like SignInOAuth.
func (c *Client) BindOAuth(ctx context.Context, providerID string, h OAuthHandlers) error {
	ctx = WithOpID(ctx, opIDFor(ctx))
	req := &termv1.OAuthBindReq{ProviderId: providerID}
	return c.pollOAuth(ctx, providerID, h,
		func() error {
			_, err := c.write(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_OAUTH_BIND,
				Body: &termv1.DailyPlain_OauthBind{OauthBind: req}})
			return err
		},
		func(ticket string) { req.AuthTicket = ticket },
		func() bool { return false })
}

// UnbindOAuth removes a provider's key. nativeProof is the identity's own password or card,
// showing it can still sign in without the key; empty for an identity with neither.
func (c *Client) UnbindOAuth(ctx context.Context, providerID, nativeProof string) error {
	_, err := c.write(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_OAUTH_UNBIND,
		Body: &termv1.DailyPlain_OauthUnbind{OauthUnbind: &termv1.OAuthUnbindReq{ProviderId: providerID, NativeProof: nativeProof}}})
	return err
}

// OAuthBindings lists the third-party keys of the identity.
func (c *Client) OAuthBindings(ctx context.Context) ([]*termv1.OAuthBindingInfo, error) {
	out, err := c.Do(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_OAUTH_LIST,
		Body: &termv1.DailyPlain_OauthList{OauthList: &termv1.OAuthListReq{}}})
	return out.GetOauthList().GetBindings(), err
}

// FetchVars reads cloud variables; a line key wins over a user key of the same name.
func (c *Client) FetchVars(ctx context.Context, keys ...string) (map[string]string, error) {
	out, err := c.Do(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_VAR_FETCH,
		Body: &termv1.DailyPlain_VarFetch{VarFetch: &termv1.VarFetchReq{Keys: keys}}})
	return out.GetVarFetch().GetValues(), err
}

// StoreVar writes a cloud variable of the identity.
func (c *Client) StoreVar(ctx context.Context, key, value string) error {
	_, err := c.write(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_VAR_STORE,
		Body: &termv1.DailyPlain_VarStore{VarStore: &termv1.VarStoreReq{Key: key, Value: value}}})
	return err
}

// DeleteVar removes a cloud variable of the identity.
func (c *Client) DeleteVar(ctx context.Context, key string) error {
	_, err := c.write(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_VAR_DELETE,
		Body: &termv1.DailyPlain_VarDelete{VarDelete: &termv1.VarDeleteReq{Key: key}}})
	return err
}

// FetchLink reads a hosted link.
func (c *Client) FetchLink(ctx context.Context, key string) (string, error) {
	out, err := c.Do(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_LINK_FETCH,
		Body: &termv1.DailyPlain_LinkFetch{LinkFetch: &termv1.LinkFetchReq{Key: key}}})
	return out.GetLinkFetch().GetUrl(), err
}

// StoreCred keeps a set of credential fields under key; empty fields delete it.
func (c *Client) StoreCred(ctx context.Context, key string, fields map[string]string) error {
	_, err := c.write(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_CRED_STORE,
		Body: &termv1.DailyPlain_CredStore{CredStore: &termv1.CredStoreReq{Key: key, Fields: fields}}})
	return err
}

// FetchCred reads the credential fields kept under key.
func (c *Client) FetchCred(ctx context.Context, key string) (map[string]string, error) {
	out, err := c.Do(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_CRED_FETCH,
		Body: &termv1.DailyPlain_CredFetch{CredFetch: &termv1.CredFetchReq{Key: key}}})
	return out.GetCredFetch().GetFields(), err
}

// CheckRelease asks for the newest build this terminal can install; nil when there is none. Check
// it with VerifyRelease before offering it.
func (c *Client) CheckRelease(ctx context.Context) (*termv1.ReleaseOffer, error) {
	out, err := c.Do(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_RELEASE_CHECK,
		Body: &termv1.DailyPlain_ReleaseCheck{ReleaseCheck: &termv1.ReleaseCheckReq{}}})
	if err != nil || out.GetReleaseCheck().GetLatestVersionId() == "" {
		return nil, err
	}
	return out.GetReleaseCheck(), nil
}

// PriceList reads what the line sells in the app and the wallets it takes.
func (c *Client) PriceList(ctx context.Context) (*termv1.PriceListResp, error) {
	out, err := c.Do(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_PRICE_LIST,
		Body: &termv1.DailyPlain_PriceList{PriceList: &termv1.PriceListReq{}}})
	return out.GetPriceList(), err
}

// BuyInApp opens an order. PayParam is what the host shows as a QR code for the wallet to scan.
func (c *Client) BuyInApp(ctx context.Context, req *termv1.BuyInAppReq) (*termv1.BuyInAppResp, error) {
	out, err := c.write(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_BUY_IN_APP,
		Body: &termv1.DailyPlain_BuyInApp{BuyInApp: req}})
	return out.GetBuyInApp(), err
}

// OrderState reads an order; the host asks at its own pace while the user pays.
func (c *Client) OrderState(ctx context.Context, purchaseID string) (*termv1.OrderStateResp, error) {
	out, err := c.Do(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_ORDER_STATE,
		Body: &termv1.DailyPlain_OrderState{OrderState: &termv1.OrderStateReq{PurchaseId: purchaseID}}})
	return out.GetOrderState(), err
}

// InviteInfo reads the identity's invite code and what it brought in.
func (c *Client) InviteInfo(ctx context.Context) (*termv1.InviteInfoResp, error) {
	out, err := c.Do(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_INVITE_INFO,
		Body: &termv1.DailyPlain_InviteInfo{InviteInfo: &termv1.InviteInfoReq{}}})
	return out.GetInviteInfo(), err
}

// SubmitAppeal appeals the enforcement record a notice named; sending it again returns the
// appeal already filed.
func (c *Client) SubmitAppeal(ctx context.Context, recordID, reason string) (*termv1.AppealSubmitResp, error) {
	out, err := c.Do(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_APPEAL_SUBMIT,
		Body: &termv1.DailyPlain_AppealSubmit{AppealSubmit: &termv1.AppealSubmitReq{RecordId: recordID, Reason: reason}}})
	return out.GetAppealSubmit(), err
}

// FuncTicket gets a short-lived credential to call one of the line's cloud functions directly;
// the host calls the function with it.
func (c *Client) FuncTicket(ctx context.Context, functionID string) (*termv1.FuncTicketResp, error) {
	out, err := c.Do(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_FUNC_TICKET,
		Body: &termv1.DailyPlain_FuncTicket{FuncTicket: &termv1.FuncTicketReq{FunctionId: functionID}}})
	return out.GetFuncTicket(), err
}

// DataList lists the identity's hosted files with its usage and quota.
func (c *Client) DataList(ctx context.Context) (*termv1.DataListResp, error) {
	out, err := c.Do(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_DATA_LIST,
		Body: &termv1.DailyPlain_DataList{DataList: &termv1.DataListReq{}}})
	return out.GetDataList(), err
}

// DataDelete removes the hosted file kept under key.
func (c *Client) DataDelete(ctx context.Context, key string) error {
	_, err := c.write(ctx, &termv1.DailyPlain{Action: termv1.Action_ACTION_DATA_DELETE,
		Body: &termv1.DailyPlain_DataDelete{DataDelete: &termv1.DataDeleteReq{Key: key}}})
	return err
}

// Attestation is a verified server-signed EntitlementLease returned by Client.Attest.
type Attestation struct {
	Lease    []byte
	LeaseSig []byte
	Claims   *termv1.EntitlementLease
}

// Attest requests a fresh server-signed EntitlementLease bound to hostNonce, verifies its Ed25519
// signature, software/version binding, echoed hostNonce, and expiry, caches it on the client, and
// returns the verified attestation.
func (c *Client) Attest(ctx context.Context, hostNonce []byte) (*Attestation, error) {
	out, err := c.Do(ctx, &termv1.DailyPlain{
		Action: termv1.Action_ACTION_ATTEST,
		Body:   &termv1.DailyPlain_Attest{Attest: &termv1.AttestReq{HostNonce: hostNonce}},
	})
	if err != nil {
		return nil, err
	}
	resp := out.GetAttest()
	if resp == nil {
		return nil, errors.New("hexlm: attest response missing payload")
	}
	claims, err := c.verifyLease(resp.GetLease(), resp.GetLeaseSig(), true, hostNonce, true)
	if err != nil {
		return nil, err
	}
	leaseCopy := bytes.Clone(resp.GetLease())
	sigCopy := bytes.Clone(resp.GetLeaseSig())
	c.mu.Lock()
	c.lease = bytes.Clone(leaseCopy)
	c.leaseSig = bytes.Clone(sigCopy)
	if claims.GetRights() != nil {
		c.rights = claims.GetRights()
	}
	c.mu.Unlock()
	return &Attestation{
		Lease:    leaseCopy,
		LeaseSig: sigCopy,
		Claims:   claims,
	}, nil
}
