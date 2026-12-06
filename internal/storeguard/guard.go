// Package storeguard keeps the per-source limits of the buyer pages: orders and payment starts
// per minute, and order lookups that find nothing per ten minutes. A
// source past half of the order or lookup limit answers a picture check first, and a full limit
// is refused until its window ends.
package storeguard

import (
	"context"
	"fmt"
	"net/netip"
	"sync"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/config"
	"hexlm/internal/kit"
	"hexlm/internal/termauth"

	"go.uber.org/zap"
)

const (
	orderWindow       = time.Minute
	payWindow         = time.Minute
	quoteWindow       = time.Minute
	couponOrderWindow = 15 * time.Minute
	lookupWindow      = 10 * time.Minute
	// seenTTL is how long an order a source found stays open to it without a check, so the order
	// page can keep asking while the buyer pays.
	seenTTL = time.Hour
	// downRetry is when a source refused because the counts cannot be kept may try again.
	downRetry = time.Minute
)

// Seen keeps the orders each source has found.
type Seen interface {
	Set(ctx context.Context, key string, value any, expiration time.Duration) error
	Exists(ctx context.Context, key string) (bool, error)
}

// Options wires a Guard. Zero values take the configuration and the process-wide stores.
type Options struct {
	Counter Counter
	Seen    func() Seen
	Human   termauth.HumanCheck
	Limits  func() config.StoreRateLimits
	Now     func() time.Time
}

// Verdict says whether a buyer request goes on. A refused one carries what its answer needs.
type Verdict struct {
	// Status is STATUS_SUCCESS to go on, STATUS_RATE_LIMITED or STATUS_HUMAN_CHECK_FAILED.
	Status termv1.Status
	// RetryAfter is when a rate limited source may try again.
	RetryAfter time.Time
	// HumanID and HumanImage are a new question for a source that has to answer one.
	HumanID    string
	HumanImage []byte
}

// Passed reports whether the request goes on.
func (v Verdict) Passed() bool { return v.Status == termv1.Status_STATUS_SUCCESS }

// PageStep is what the order page address does before it answers.
type PageStep int

const (
	// PageCheck looks the order up and reports what it found.
	PageCheck PageStep = iota
	// PageShow answers the page without a lookup: the source found this order before.
	PageShow
	// PageDefer answers the page without a lookup; the order API asks the question.
	PageDefer
	// PageFull answers the page as rate limited; the order API says until when.
	PageFull
)

type reservedWindow struct {
	count int
	ends  time.Time
}

// Guard applies the limits.
//
// Concurrency: Safe for concurrent use.
type Guard struct {
	opts          Options
	mu            sync.Mutex
	inAppReserved map[string]reservedWindow
}

// New builds a Guard.
func New(opts Options) *Guard {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Limits == nil {
		opts.Limits = config.GetStoreRateLimits
	}
	if opts.Seen == nil {
		opts.Seen = func() Seen {
			if manager := kit.GlobalCacheManager(); manager != nil {
				return manager
			}
			return nil
		}
	}
	if opts.Human == nil {
		opts.Human = termauth.NewImageHumanCheck(func() termauth.Cache {
			if manager := kit.GlobalCacheManager(); manager != nil {
				return manager
			}
			return nil
		})
	}
	if opts.Counter == nil {
		opts.Counter = sharedCounter{}
	}
	return &Guard{opts: opts, inAppReserved: map[string]reservedWindow{}}
}

var (
	defaultMu    sync.Mutex
	defaultGuard *Guard
)

// Default returns the process-wide Guard, built on first use.
func Default() *Guard {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	if defaultGuard == nil {
		defaultGuard = New(Options{})
	}
	return defaultGuard
}

// SetDefault replaces the process-wide Guard; nil builds a new one on next use.
func SetDefault(g *Guard) {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	defaultGuard = g
}

// Source names what a limit counts against: an IPv4 address, or the /64 an IPv6 address is in,
// since one subscriber is handed a whole /64.
func Source(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	addr = addr.Unmap()
	if addr.Is6() {
		prefix, _ := addr.Prefix(64)
		return prefix.String()
	}
	return addr.String()
}

type limit struct {
	kind   string
	window time.Duration
	max    int
}

func (g *Guard) limitOf(kind, ip string) limit {
	limits := g.opts.Limits()
	l := limit{kind: kind}
	switch kind {
	case "order":
		l.window, l.max = orderWindow, limits.OrderPerMinute
	case "pay":
		l.window, l.max = payWindow, limits.PayPerMinute
	case "quote":
		l.window, l.max = quoteWindow, limits.PayPerMinute
	case "coupon_order":
		l.window, l.max = couponOrderWindow, limits.OrderPerMinute
	default:
		l.window, l.max = lookupWindow, limits.LookupMissPer10Minutes
	}
	if addr, err := netip.ParseAddr(ip); err == nil {
		for _, exit := range limits.SharedExits {
			if exit.Contains(addr.Unmap()) {
				l.max *= limits.SharedExitMultiplier
				break
			}
		}
	}
	return l
}

// window returns the key of the source's count in the window holding now, and when it ends.
func (g *Guard) window(l limit, ip string) (string, time.Time) {
	start := g.opts.Now().Truncate(l.window)
	return fmt.Sprintf("store:rate:%s:%s:%d", l.kind, Source(ip), start.Unix()), start.Add(l.window)
}

func refused(until time.Time) Verdict {
	return Verdict{Status: termv1.Status_STATUS_RATE_LIMITED, RetryAfter: until}
}

func (g *Guard) down(what string, err error) Verdict {
	if kit.Logger != nil {
		kit.Logger.Error("store guard unavailable", zap.String("what", what), zap.Error(err))
	}
	return refused(g.opts.Now().Add(downRetry))
}

// gateAtomic checks a window cap with a human check past half and reserves a slot atomically
// before the caller executes database work, preventing concurrent bursts from bypassing the cap.
func (g *Guard) gateAtomic(ctx context.Context, kind, ip, proof string) Verdict {
	l := g.limitOf(kind, ip)
	key, ends := g.window(l, ip)
	n, err := g.opts.Counter.Count(ctx, key)
	if err != nil {
		return g.down("count "+kind, err)
	}
	if n >= l.max {
		return refused(ends)
	}
	proved := false
	if n*2 >= l.max {
		verdict := g.check(ctx, proof)
		if !verdict.Passed() {
			return verdict
		}
		proved = true
	}
	after, err := g.opts.Counter.Add(ctx, key, l.window+time.Minute)
	if err != nil {
		return g.down("count "+kind, err)
	}
	if after > l.max {
		return refused(ends)
	}
	if !proved && (after-1)*2 >= l.max {
		// Concurrent unproved requests raced past half the limit between Count and Add.
		return g.check(ctx, proof)
	}
	return Verdict{}
}

// check lets a right answer through and gives anything else a new question.
func (g *Guard) check(ctx context.Context, proof string) Verdict {
	if proof != "" {
		passed, err := g.opts.Human.Check(ctx, proof)
		if err != nil {
			return g.down("check answer", err)
		}
		if passed {
			return Verdict{}
		}
	}
	id, image, err := g.opts.Human.Ask(ctx)
	if err != nil {
		return g.down("ask question", err)
	}
	return Verdict{Status: termv1.Status_STATUS_HUMAN_CHECK_FAILED, HumanID: id, HumanImage: image}
}

func (g *Guard) add(ctx context.Context, kind, ip string) (int, limit, time.Time, error) {
	l := g.limitOf(kind, ip)
	key, ends := g.window(l, ip)
	n, err := g.opts.Counter.Add(ctx, key, l.window+time.Minute)
	return n, l, ends, err
}

func (g *Guard) markInAppReserved(key string, ends time.Time) {
	now := g.opts.Now()
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.inAppReserved == nil {
		g.inAppReserved = map[string]reservedWindow{}
	}
	if len(g.inAppReserved) >= 1024 {
		for k, entry := range g.inAppReserved {
			if !now.Before(entry.ends) {
				delete(g.inAppReserved, k)
			}
		}
	}
	entry := g.inAppReserved[key]
	entry.count++
	entry.ends = ends
	g.inAppReserved[key] = entry
}

func (g *Guard) consumeInAppReserved(key string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	entry, ok := g.inAppReserved[key]
	if !ok || entry.count <= 0 {
		return false
	}
	entry.count--
	if entry.count == 0 {
		delete(g.inAppReserved, key)
	} else {
		g.inAppReserved[key] = entry
	}
	return true
}

// Quote throttles store quote calls per source to prevent coupon enumeration, asking a human
// check past half the limit and refusing at the limit.
func (g *Guard) Quote(ctx context.Context, ip, proof string) Verdict {
	return g.gateAtomic(ctx, "quote", ip, proof)
}

// Order atomically reserves an order slot before an order is placed; proof answers a question
// asked before.
func (g *Guard) Order(ctx context.Context, ip, proof string) Verdict {
	return g.gateAtomic(ctx, "order", ip, proof)
}

// CouponOrder bounds coupon-bearing orders from one source across the payment window so a single
// IP cannot hoard a coupon's TotalLimit with unpaid orders across consecutive minutes.
func (g *Guard) CouponOrder(ctx context.Context, ip string) Verdict {
	n, l, ends, err := g.add(ctx, "coupon_order", ip)
	if err != nil {
		return g.down("count coupon order", err)
	}
	if n > l.max {
		return refused(ends)
	}
	return Verdict{}
}

// Ordered counts an order the source placed.
func (g *Guard) Ordered(ctx context.Context, ip string) {
	if _, _, _, err := g.add(ctx, "order", ip); err != nil {
		g.down("count order", err)
	}
}

func inAppSource(appID, endUserID string) string {
	return "inapp:" + appID + ":" + endUserID
}

// InAppOrder atomically reserves an identity's in-app order against the per-minute order limit.
// The identity is known from its session, so no question is asked and no shared exit applies; only
// a full limit refuses (parameter registry StoreRate).
func (g *Guard) InAppOrder(ctx context.Context, appID, endUserID string) Verdict {
	source := inAppSource(appID, endUserID)
	l := g.limitOf("order", source)
	key, ends := g.window(l, source)
	n, err := g.opts.Counter.Add(ctx, key, l.window+time.Minute)
	if err != nil {
		return g.down("count in-app order", err)
	}
	if n > l.max {
		return refused(ends)
	}
	g.markInAppReserved(key, ends)
	return Verdict{}
}

// InAppOrdered counts an in-app order when the caller did not already reserve a slot through
// InAppOrder.
func (g *Guard) InAppOrdered(ctx context.Context, appID, endUserID string) {
	source := inAppSource(appID, endUserID)
	l := g.limitOf("order", source)
	key, _ := g.window(l, source)
	if g.consumeInAppReserved(key) {
		return
	}
	if _, _, _, err := g.add(ctx, "order", source); err != nil {
		g.down("count in-app order", err)
	}
}

// Pay counts a payment start and refuses it past the limit; it never asks a question.
func (g *Guard) Pay(ctx context.Context, ip string) Verdict {
	n, l, ends, err := g.add(ctx, "pay", ip)
	if err != nil {
		return g.down("count payment", err)
	}
	if n > l.max {
		return refused(ends)
	}
	return Verdict{}
}

func seenKey(ip, purchaseID string) string {
	return "store:seen:" + Source(ip) + ":" + purchaseID
}

func (g *Guard) seen(ctx context.Context, ip, purchaseID string) bool {
	store := g.opts.Seen()
	if store == nil {
		return false
	}
	found, err := store.Exists(ctx, seenKey(ip, purchaseID))
	return err == nil && found
}

// Lookup is asked before an order is read or paid by its address. An order the source found
// before goes through; otherwise an unseen lookup atomically reserves a slot against the miss
// limit before hitting storage.
func (g *Guard) Lookup(ctx context.Context, ip, purchaseID, proof string) Verdict {
	if g.seen(ctx, ip, purchaseID) {
		return Verdict{}
	}
	return g.gateAtomic(ctx, "lookup", ip, proof)
}

// Found remembers that the source found the order.
func (g *Guard) Found(ctx context.Context, ip, purchaseID string) {
	if store := g.opts.Seen(); store != nil {
		if err := store.Set(ctx, seenKey(ip, purchaseID), "1", seenTTL); err != nil && kit.Logger != nil {
			kit.Logger.Warn("store guard could not remember a found order", zap.Error(err))
		}
	}
}

// Missed counts a lookup that found nothing.
func (g *Guard) Missed(ctx context.Context, ip string) {
	if _, _, _, err := g.add(ctx, "lookup", ip); err != nil {
		g.down("count miss", err)
	}
}

// Ticket is asked before a payment ticket is looked up. Tickets cannot be guessed, so no
// question is asked; a full lookup limit still refuses.
func (g *Guard) Ticket(ctx context.Context, ip string) Verdict {
	l := g.limitOf("lookup", ip)
	key, ends := g.window(l, ip)
	n, err := g.opts.Counter.Count(ctx, key)
	if err != nil {
		return g.down("count lookup", err)
	}
	if n >= l.max {
		return refused(ends)
	}
	return Verdict{}
}

// OrderPage says what the order page address does before it answers. It cannot ask a question
// itself, so past half it leaves the lookup to the order API, which can.
func (g *Guard) OrderPage(ctx context.Context, ip, purchaseID string) PageStep {
	if g.seen(ctx, ip, purchaseID) {
		return PageShow
	}
	l := g.limitOf("lookup", ip)
	key, _ := g.window(l, ip)
	n, err := g.opts.Counter.Count(ctx, key)
	switch {
	case err != nil:
		g.down("count lookup", err)
		return PageFull
	case n >= l.max:
		return PageFull
	case n*2 >= l.max:
		return PageDefer
	}
	return PageCheck
}
