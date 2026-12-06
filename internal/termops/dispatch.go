// Package termops runs the actions of daily terminal requests. It reads the action a request
// names, keeps every action that changes something idempotent by its OpID, and hands the result
// back for the pipeline to seal under the session's keys.
package termops

import (
	"context"
	"encoding/json"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"github.com/HexTTX/HexLM/sdk/go/termwire"
	"hexlm/config"
	"hexlm/internal/kit"
	"hexlm/internal/oauthlogin"
	"hexlm/internal/services"
	"hexlm/internal/termserver"

	"go.uber.org/zap"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"
)

const (
	// opIDMaxLength bounds the key space a client can make the server keep.
	opIDMaxLength = 64
	// opClaimTTL bounds how long an in-flight mark outlives a process that died mid-action.
	opClaimTTL = 30 * time.Second
	// opRetry is how far ahead a request that has to wait is told to come back.
	opRetry        = 2 * time.Second
	opKeyPrefix    = "term:op:"
	opCacheEntries = 10_000
)

// Passwords checks an account password, or the card number of a card identity, behind the account
// gate first authentication uses, so guessing inside a stolen session is as slow as guessing at
// the login.
type Passwords interface {
	CheckPassword(ctx context.Context, identity *services.Identity, password, source string, now time.Time) termserver.Outcome
	CheckNativeProof(ctx context.Context, identity *services.Identity, proof, source string, now time.Time) termserver.Outcome
}

// Cache holds the OpID records.
type Cache interface {
	SetNX(ctx context.Context, key string, value any, expiration time.Duration) (bool, error)
	Set(ctx context.Context, key string, value any, expiration time.Duration) error
	Get(ctx context.Context, key string, dest any) error
	Delete(ctx context.Context, key string) error
}

// Options wires a Dispatcher.
type Options struct {
	DB *gorm.DB
	// Cache holds the OpID records. Nil uses the shared cache when Redis is on, and otherwise a
	// memory cache of its own capped at 10,000 records, so they never crowd out sessions and
	// replay entries.
	Cache     Cache
	Passwords Passwords
	// Tickets keeps third-party tickets for in-session binding; it must be the store the callback
	// settles, so nil uses the process-wide cache rather than the private one.
	Tickets *oauthlogin.Tickets
}

// Dispatcher runs daily actions.
//
// Concurrency: Safe for concurrent use; OpID records serialize retries of one action.
type Dispatcher struct {
	opts    Options
	private Cache
}

// New builds a Dispatcher.
func New(opts Options) *Dispatcher {
	d := &Dispatcher{opts: opts}
	if opts.Cache == nil && !config.IsRedisEnabled() {
		d.private = kit.NewMemoryCacheWithMax(opCacheEntries)
	}
	if d.opts.Tickets == nil {
		d.opts.Tickets = oauthlogin.NewTickets(nil)
	}
	return d
}

func (d *Dispatcher) cache() Cache {
	switch {
	case d.opts.Cache != nil:
		return d.opts.Cache
	case d.private != nil:
		return d.private
	}
	if manager := kit.GlobalCacheManager(); manager != nil {
		return manager
	}
	return nil
}

// call is one action on its way through.
type call struct {
	ctx   context.Context
	req   *termserver.DailyRequest
	plain *termv1.DailyPlain
	// snapshot is the rights snapshot the action worked out, if it did, so the response does not
	// work it out again.
	snapshot *termv1.RightsSnapshot
}

type action struct {
	// matches reports whether the request carries this action's fields.
	matches func(*termv1.DailyPlain) bool
	run     func(*Dispatcher, *call) termserver.Outcome
	// readOnly actions change nothing, so they need no OpID: an exact resend of the frame is
	// caught by the sequence check, and running a read twice is harmless.
	readOnly bool
	// unkeyed actions write but are never deduplicated, so they carry no OpID either: a resent
	// telemetry batch is meant to count again.
	unkeyed bool
}

// actions are the actions this server knows. Every one that changes something needs an OpID,
// except the telemetry batch, which is never deduplicated.
var actions = map[termv1.Action]action{
	termv1.Action_ACTION_REDEEM:        {matches: func(p *termv1.DailyPlain) bool { return p.GetRedeem() != nil }, run: (*Dispatcher).redeem},
	termv1.Action_ACTION_COIN_SPEND:    {matches: func(p *termv1.DailyPlain) bool { return p.GetCoinSpend() != nil }, run: (*Dispatcher).coinSpend},
	termv1.Action_ACTION_CHANGE_PASS:   {matches: func(p *termv1.DailyPlain) bool { return p.GetChangePass() != nil }, run: (*Dispatcher).changePass},
	termv1.Action_ACTION_PROMO_OPT_OUT: {matches: func(p *termv1.DailyPlain) bool { return p.GetPromoOptOut() != nil }, run: (*Dispatcher).promoOptOut},
	termv1.Action_ACTION_UNFREEZE:      {matches: func(p *termv1.DailyPlain) bool { return p.GetUnfreeze() != nil }, run: (*Dispatcher).unfreeze},
	termv1.Action_ACTION_MSG_FETCH:     {matches: func(p *termv1.DailyPlain) bool { return p.GetMsgFetch() != nil }, run: (*Dispatcher).msgFetch, readOnly: true},
	termv1.Action_ACTION_OAUTH_BIND:    {matches: func(p *termv1.DailyPlain) bool { return p.GetOauthBind() != nil }, run: (*Dispatcher).oauthBind},
	termv1.Action_ACTION_OAUTH_UNBIND:  {matches: func(p *termv1.DailyPlain) bool { return p.GetOauthUnbind() != nil }, run: (*Dispatcher).oauthUnbind},
	termv1.Action_ACTION_OAUTH_LIST:    {matches: func(p *termv1.DailyPlain) bool { return p.GetOauthList() != nil }, run: (*Dispatcher).oauthList, readOnly: true},
	// Ending an ended session changes nothing, so it needs no OpID either.
	termv1.Action_ACTION_SESSION_END:     {matches: func(p *termv1.DailyPlain) bool { return p.GetSessionEnd() != nil }, run: (*Dispatcher).sessionEnd, readOnly: true},
	termv1.Action_ACTION_VAR_FETCH:       {matches: func(p *termv1.DailyPlain) bool { return p.GetVarFetch() != nil }, run: (*Dispatcher).varFetch, readOnly: true},
	termv1.Action_ACTION_VAR_STORE:       {matches: func(p *termv1.DailyPlain) bool { return p.GetVarStore() != nil }, run: (*Dispatcher).varStore},
	termv1.Action_ACTION_VAR_DELETE:      {matches: func(p *termv1.DailyPlain) bool { return p.GetVarDelete() != nil }, run: (*Dispatcher).varDelete},
	termv1.Action_ACTION_LINK_FETCH:      {matches: func(p *termv1.DailyPlain) bool { return p.GetLinkFetch() != nil }, run: (*Dispatcher).linkFetch, readOnly: true},
	termv1.Action_ACTION_CRED_STORE:      {matches: func(p *termv1.DailyPlain) bool { return p.GetCredStore() != nil }, run: (*Dispatcher).credStore},
	termv1.Action_ACTION_CRED_FETCH:      {matches: func(p *termv1.DailyPlain) bool { return p.GetCredFetch() != nil }, run: (*Dispatcher).credFetch, readOnly: true},
	termv1.Action_ACTION_TELEMETRY_BATCH: {matches: func(p *termv1.DailyPlain) bool { return p.GetTelemetry() != nil }, run: (*Dispatcher).telemetry, unkeyed: true},
	termv1.Action_ACTION_RELEASE_CHECK:   {matches: func(p *termv1.DailyPlain) bool { return p.GetReleaseCheck() != nil }, run: (*Dispatcher).releaseCheck, readOnly: true},
	termv1.Action_ACTION_PRICE_LIST:      {matches: func(p *termv1.DailyPlain) bool { return p.GetPriceList() != nil }, run: (*Dispatcher).priceList, readOnly: true},
	termv1.Action_ACTION_BUY_IN_APP:      {matches: func(p *termv1.DailyPlain) bool { return p.GetBuyInApp() != nil }, run: (*Dispatcher).buyInApp},
	termv1.Action_ACTION_ORDER_STATE:     {matches: func(p *termv1.DailyPlain) bool { return p.GetOrderState() != nil }, run: (*Dispatcher).orderState, readOnly: true},
	termv1.Action_ACTION_INVITE_INFO:     {matches: func(p *termv1.DailyPlain) bool { return p.GetInviteInfo() != nil }, run: (*Dispatcher).inviteInfo, readOnly: true},
	// One appeal per record: a resend gets the one already filed, so it needs no OpID.
	termv1.Action_ACTION_APPEAL_SUBMIT: {matches: func(p *termv1.DailyPlain) bool { return p.GetAppealSubmit() != nil }, run: (*Dispatcher).appealSubmit, unkeyed: true},
	termv1.Action_ACTION_FUNC_TICKET:   {matches: func(p *termv1.DailyPlain) bool { return p.GetFuncTicket() != nil }, run: (*Dispatcher).funcTicket, readOnly: true},
	// Signing an address changes nothing; the upload itself lands later, at the transfer endpoint.
	termv1.Action_ACTION_DATA_PRESIGN: {matches: func(p *termv1.DailyPlain) bool { return p.GetDataPresign() != nil }, run: (*Dispatcher).dataPresign, readOnly: true},
	termv1.Action_ACTION_DATA_LIST:    {matches: func(p *termv1.DailyPlain) bool { return p.GetDataList() != nil }, run: (*Dispatcher).dataList, readOnly: true},
	termv1.Action_ACTION_DATA_DELETE:  {matches: func(p *termv1.DailyPlain) bool { return p.GetDataDelete() != nil }, run: (*Dispatcher).dataDelete},
	termv1.Action_ACTION_ATTEST:       {matches: func(p *termv1.DailyPlain) bool { return p.GetAttest() != nil }, run: (*Dispatcher).attest, readOnly: true},
}

func reject(status termv1.Status) termserver.Outcome {
	return termserver.Outcome{Status: status}
}

func retryAt(status termv1.Status, at time.Time) termserver.Outcome {
	return termserver.Outcome{Status: status, Reject: &termv1.RejectPayload{RetryAfter: termserver.UnixMilli(at)}}
}

func internalError(message string, err error) termserver.Outcome {
	if kit.Logger != nil {
		kit.Logger.Error(message, zap.Error(err))
	}
	return reject(termv1.Status_STATUS_INTERNAL_ERROR)
}

// Dispatch implements termserver.Dispatcher. An action the server does not know, or one whose
// fields do not match it, is refused rather than guessed at. The acknowledgement a request carries
// is settled first, whatever becomes of the action; a successful answer then carries the message
// that is due and the rights snapshot when it changed, both worked out afresh even when the result
// is replayed from an earlier run.
func (d *Dispatcher) Dispatch(ctx context.Context, req *termserver.DailyRequest) termserver.Outcome {
	var plain termv1.DailyPlain
	if err := proto.Unmarshal(req.Plaintext, &plain); err != nil {
		return reject(termv1.Status_STATUS_FRAME_MALFORMED)
	}
	act, ok := actions[plain.GetAction()]
	if !ok || !act.matches(&plain) {
		return reject(termv1.Status_STATUS_FRAME_MALFORMED)
	}
	keyed := !act.readOnly && !act.unkeyed
	if opID := plain.GetOpId(); keyed && (opID == "" || len(opID) > opIDMaxLength) {
		return reject(termv1.Status_STATUS_FRAME_MALFORMED)
	}
	c := &call{ctx: ctx, req: req, plain: &plain}
	d.ack(c)
	var outcome termserver.Outcome
	if !keyed {
		outcome = act.run(d, c)
	} else {
		outcome = d.once(c, func() termserver.Outcome { return act.run(d, c) })
	}
	return d.attach(c, outcome)
}

// opRecord is what an OpID remembers: a keyed digest of the request, and once the action is done
// its outcome. Only the digest of the request is kept, never the request: it may carry a password.
type opRecord struct {
	Digest string `json:"digest"`
	Done   bool   `json:"done"`
	Status int32  `json:"status,omitempty"`
	Result []byte `json:"result,omitempty"`
}

// settled reports whether an outcome is the action's answer for good: success, or a business
// refusal. Throttling, a wrong password and internal errors are not; a retry runs again.
func settled(status termv1.Status) bool {
	return status == termv1.Status_STATUS_SUCCESS || termwire.CategoryOf(status) == termwire.CategoryBizLogic
}

// once runs an action at most once per OpID of the identity. A retry with the same request gets
// the first outcome; the same OpID with another request is refused, since answering it with the
// first outcome would be answering a question nobody asked.
func (d *Dispatcher) once(c *call, run func() termserver.Outcome) termserver.Outcome {
	cache := d.cache()
	if cache == nil {
		return retryAt(termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE, c.req.Now.Add(opRetry))
	}
	request := proto.CloneOf(c.plain)
	request.OpId, request.AckMsgId = "", ""
	canonical, err := proto.MarshalOptions{Deterministic: true}.Marshal(request)
	if err != nil {
		return internalError("daily action could not encode its request", err)
	}
	digest, err := kit.OpDigest(canonical)
	if err != nil {
		return internalError("daily action could not digest its request", err)
	}
	key := opKeyPrefix + c.req.Session.AppID + ":" + c.req.Session.EndUserID + ":" + c.plain.GetOpId()
	pending, _ := json.Marshal(opRecord{Digest: digest})
	claimed, err := cache.SetNX(c.ctx, key, string(pending), opClaimTTL)
	if err != nil {
		return retryAt(termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE, c.req.Now.Add(opRetry))
	}
	if !claimed {
		return d.replay(c, cache, key, digest)
	}

	outcome := run()
	if !settled(outcome.Status) {
		_ = cache.Delete(context.WithoutCancel(c.ctx), key)
		return outcome
	}
	done, _ := json.Marshal(opRecord{Digest: digest, Done: true, Status: int32(outcome.Status), Result: outcome.Result})
	if err := cache.Set(context.WithoutCancel(c.ctx), key, string(done), config.GetTerminalOpIDTTL()); err != nil && kit.Logger != nil {
		// Losing the record means a retry runs the action again; coins and cards are guarded in
		// storage as well, so only the switch and the password would change twice, harmlessly.
		kit.Logger.Warn("daily action could not remember its outcome", zap.Error(err))
	}
	return outcome
}

// replay answers a request whose OpID already has a record.
func (d *Dispatcher) replay(c *call, cache Cache, key, digest string) termserver.Outcome {
	var stored string
	if err := cache.Get(c.ctx, key, &stored); err != nil {
		// The record lapsed between the two reads, or the cache failed: try again shortly.
		return retryAt(termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE, c.req.Now.Add(opRetry))
	}
	var record opRecord
	if err := json.Unmarshal([]byte(stored), &record); err != nil {
		return internalError("daily action found a corrupt OpID record", err)
	}
	switch {
	case record.Digest != digest:
		return reject(termv1.Status_STATUS_OP_ID_CONFLICT)
	case !record.Done:
		// The first request is still running; a retry is answered once it ends.
		return retryAt(termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE, c.req.Now.Add(opRetry))
	}
	return termserver.Outcome{Status: termv1.Status(record.Status), Result: record.Result}
}
