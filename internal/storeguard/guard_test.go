package storeguard

import (
	"context"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/config"
	"hexlm/internal/kit"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

// guardNow sits at the start of a ten-minute window, so every window below starts with it.
var guardNow = time.Date(2026, 10, 3, 12, 0, 0, 0, time.UTC)

// fakeHuman asks numbered questions whose answer is "ok-<n>", each answerable once.
type fakeHuman struct {
	mu    sync.Mutex
	asked int
	open  map[string]bool
}

func (h *fakeHuman) Ask(context.Context) (string, []byte, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.asked++
	id := "q" + string(rune('0'+h.asked))
	if h.open == nil {
		h.open = map[string]bool{}
	}
	h.open[id] = true
	return id, []byte("png-" + id), nil
}

func (h *fakeHuman) Check(_ context.Context, proof string) (bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	id, answer, _ := strings.Cut(proof, ":")
	if !h.open[id] {
		return false, nil
	}
	delete(h.open, id)
	return answer == "ok-"+id, nil
}

type memorySeen struct {
	mu   sync.Mutex
	keys map[string]bool
}

func (s *memorySeen) Set(_ context.Context, key string, _ any, _ time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keys[key] = true
	return nil
}

func (s *memorySeen) Exists(_ context.Context, key string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.keys[key], nil
}

type guardFixture struct {
	*Guard
	now   time.Time
	human *fakeHuman
}

func newGuardFixture(t *testing.T, limits config.StoreRateLimits, counter func(now func() time.Time) Counter) *guardFixture {
	t.Helper()
	f := &guardFixture{now: guardNow, human: &fakeHuman{}}
	clock := func() time.Time { return f.now }
	seen := &memorySeen{keys: map[string]bool{}}
	f.Guard = New(Options{Counter: counter(clock), Seen: func() Seen { return seen }, Human: f.human,
		Limits: func() config.StoreRateLimits { return limits }, Now: clock})
	return f
}

func defaultLimits() config.StoreRateLimits {
	return config.StoreRateLimits{OrderPerMinute: 6, PayPerMinute: 12, LookupMissPer10Minutes: 20, SharedExitMultiplier: 10}
}

func memoryCounterFor(now func() time.Time) Counter { return newMemoryCounter(100, now) }

func TestOrdersAskAQuestionFromHalfTheLimitAndStopAtIt(t *testing.T) {
	f := newGuardFixture(t, defaultLimits(), memoryCounterFor)
	ctx := context.Background()
	for range 3 {
		require.True(t, f.Order(ctx, "203.0.113.7", "").Passed())
	}

	asked := f.Order(ctx, "203.0.113.7", "")
	require.Equal(t, termv1.Status_STATUS_HUMAN_CHECK_FAILED, asked.Status, "the fourth order of the minute needs an answer")
	require.Equal(t, "q1", asked.HumanID)
	require.Equal(t, []byte("png-q1"), asked.HumanImage)

	wrong := f.Order(ctx, "203.0.113.7", "q1:nope")
	require.Equal(t, termv1.Status_STATUS_HUMAN_CHECK_FAILED, wrong.Status)
	require.Equal(t, "q2", wrong.HumanID, "a wrong answer gets a new question")
	require.False(t, f.Order(ctx, "203.0.113.7", "q1:ok-q1").Passed(), "a question takes one answer")
	require.True(t, f.Order(ctx, "203.0.113.7", "q2:ok-q2").Passed())

	for range 2 {
		f.Ordered(ctx, "203.0.113.7")
	}
	full := f.Order(ctx, "203.0.113.7", "")
	require.Equal(t, termv1.Status_STATUS_RATE_LIMITED, full.Status)
	require.Equal(t, guardNow.Add(time.Minute), full.RetryAfter)

	require.True(t, f.Order(ctx, "198.51.100.1", "").Passed(), "other sources count apart")
	f.now = guardNow.Add(time.Minute)
	require.True(t, f.Order(ctx, "203.0.113.7", "").Passed(), "a new minute starts over")
}

func TestPaymentStartsAreCountedAndNeverAsked(t *testing.T) {
	f := newGuardFixture(t, defaultLimits(), memoryCounterFor)
	ctx := context.Background()
	for range 12 {
		require.True(t, f.Pay(ctx, "203.0.113.7").Passed())
	}
	full := f.Pay(ctx, "203.0.113.7")
	require.Equal(t, termv1.Status_STATUS_RATE_LIMITED, full.Status)
	require.Equal(t, guardNow.Add(time.Minute), full.RetryAfter)
	require.Zero(t, f.human.asked)
}

func TestLookupsCountOnlyMissesAndLetFoundOrdersThrough(t *testing.T) {
	f := newGuardFixture(t, defaultLimits(), memoryCounterFor)
	ctx := context.Background()
	ip := "203.0.113.7"

	require.Equal(t, PageCheck, f.OrderPage(ctx, ip, "puMine"))
	f.Found(ctx, ip, "puMine")
	for range 10 {
		require.True(t, f.Lookup(ctx, ip, "puGuess", "").Passed())
	}
	require.Equal(t, PageDefer, f.OrderPage(ctx, ip, "puGuess"), "past half the page leaves it to the API")
	require.Equal(t, termv1.Status_STATUS_HUMAN_CHECK_FAILED, f.Lookup(ctx, ip, "puGuess", "").Status)
	require.True(t, f.Lookup(ctx, ip, "puMine", "").Passed(), "an order the source found keeps polling")
	require.Equal(t, PageShow, f.OrderPage(ctx, ip, "puMine"))
	require.True(t, f.Ticket(ctx, ip).Passed(), "tickets are not asked")

	for range 10 {
		f.Missed(ctx, ip)
	}
	require.Equal(t, PageFull, f.OrderPage(ctx, ip, "puGuess"))
	full := f.Lookup(ctx, ip, "puGuess", "")
	require.Equal(t, termv1.Status_STATUS_RATE_LIMITED, full.Status)
	require.Equal(t, guardNow.Add(10*time.Minute), full.RetryAfter)
	require.Equal(t, termv1.Status_STATUS_RATE_LIMITED, f.Ticket(ctx, ip).Status)
	require.True(t, f.Lookup(ctx, ip, "puMine", "").Passed())
}

func TestInAppOrdersCountPerIdentityWithoutAQuestion(t *testing.T) {
	f := newGuardFixture(t, defaultLimits(), memoryCounterFor)
	ctx := context.Background()
	for range 6 {
		require.True(t, f.InAppOrder(ctx, "line-1", "alice").Passed())
		f.InAppOrdered(ctx, "line-1", "alice")
	}
	full := f.InAppOrder(ctx, "line-1", "alice")
	require.Equal(t, termv1.Status_STATUS_RATE_LIMITED, full.Status)
	require.Equal(t, guardNow.Add(time.Minute), full.RetryAfter)
	require.Zero(t, f.human.asked, "past half no question is asked")
	require.True(t, f.InAppOrder(ctx, "line-1", "bob").Passed(), "identities count apart")
	require.True(t, f.Order(ctx, "203.0.113.7", "").Passed(), "web orders count apart")
}

func TestSourcesGroupIPv6ByTheirSixtyFour(t *testing.T) {
	require.Equal(t, "203.0.113.7", Source("203.0.113.7"))
	require.Equal(t, "203.0.113.7", Source("::ffff:203.0.113.7"))
	require.Equal(t, "2001:db8:1:2::/64", Source("2001:db8:1:2:aaaa::1"))
	require.Equal(t, Source("2001:db8:1:2::1"), Source("2001:db8:1:2:ffff:ffff:ffff:ffff"))
	require.Equal(t, "not-an-ip", Source("not-an-ip"))

	f := newGuardFixture(t, defaultLimits(), memoryCounterFor)
	ctx := context.Background()
	for range 6 {
		f.Ordered(ctx, "2001:db8:1:2::1")
	}
	require.Equal(t, termv1.Status_STATUS_RATE_LIMITED, f.Order(ctx, "2001:db8:1:2::99", "").Status)
}

func TestSharedExitsGetTheMultipliedLimit(t *testing.T) {
	limits := defaultLimits()
	limits.SharedExits = []netip.Prefix{netip.MustParsePrefix("100.64.0.0/10")}
	f := newGuardFixture(t, limits, memoryCounterFor)
	ctx := context.Background()
	for range 29 {
		f.Ordered(ctx, "100.64.1.1")
	}
	require.True(t, f.Order(ctx, "100.64.1.1", "").Passed(), "half of 60 is 30")
	f.Ordered(ctx, "100.64.1.1")
	require.Equal(t, termv1.Status_STATUS_HUMAN_CHECK_FAILED, f.Order(ctx, "100.64.1.1", "").Status)
}

func TestRedisCountsAreShared(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	backend := kit.NewSharedBackend(kit.SharedOptions{Client: client, Shape: "multi"})
	t.Cleanup(backend.Close)
	shared := func(func() time.Time) Counter { return sharedCounter{backend: backend} }
	first := newGuardFixture(t, defaultLimits(), shared)
	second := newGuardFixture(t, defaultLimits(), shared)
	ctx := context.Background()
	for range 6 {
		first.Ordered(ctx, "203.0.113.7")
	}
	require.Equal(t, termv1.Status_STATUS_RATE_LIMITED, second.Order(ctx, "203.0.113.7", "").Status)
	server.FastForward(2 * time.Minute)
	n, err := sharedCounter{backend: backend}.Count(ctx, "store:rate:order:203.0.113.7:"+strconv.FormatInt(guardNow.Unix(), 10))
	require.NoError(t, err)
	require.Zero(t, n, "a window's count expires with it")
}

func TestTheMemoryCounterRefusesWhenFull(t *testing.T) {
	now := guardNow
	counter := newMemoryCounter(2, func() time.Time { return now })
	ctx := context.Background()
	_, err := counter.Add(ctx, "a", time.Minute)
	require.NoError(t, err)
	_, err = counter.Add(ctx, "b", time.Minute)
	require.NoError(t, err)
	_, err = counter.Add(ctx, "c", time.Minute)
	require.ErrorIs(t, err, errCounterFull)
	now = now.Add(2 * time.Minute)
	n, err := counter.Add(ctx, "c", time.Minute)
	require.NoError(t, err, "expired keys make room")
	require.Equal(t, 1, n)

	f := newGuardFixture(t, defaultLimits(), func(func() time.Time) Counter { return newMemoryCounter(0, time.Now) })
	down := f.Pay(ctx, "203.0.113.7")
	require.Equal(t, termv1.Status_STATUS_RATE_LIMITED, down.Status, "counts that cannot be kept refuse")
	require.Equal(t, guardNow.Add(time.Minute), down.RetryAfter)
}

func TestQuoteThrottlesWithHumanCheckAndRateLimit(t *testing.T) {
	limits := defaultLimits()
	limits.PayPerMinute = 4
	f := newGuardFixture(t, limits, memoryCounterFor)
	ctx := context.Background()
	ip := "203.0.113.9"

	// First half of quote budget passes without a challenge.
	require.True(t, f.Quote(ctx, ip, "").Passed())
	require.True(t, f.Quote(ctx, ip, "").Passed())

	// Past half requires a human check, and a valid proof lets the quote proceed.
	asked := f.Quote(ctx, ip, "")
	require.Equal(t, termv1.Status_STATUS_HUMAN_CHECK_FAILED, asked.Status)
	require.True(t, f.Quote(ctx, ip, asked.HumanID+":ok-"+asked.HumanID).Passed())
	asked2 := f.Quote(ctx, ip, "")
	require.Equal(t, termv1.Status_STATUS_HUMAN_CHECK_FAILED, asked2.Status)
	require.True(t, f.Quote(ctx, ip, asked2.HumanID+":ok-"+asked2.HumanID).Passed())

	// At full limit, further quotes are rate limited until the next minute.
	full := f.Quote(ctx, ip, "")
	require.Equal(t, termv1.Status_STATUS_RATE_LIMITED, full.Status)
	require.Equal(t, guardNow.Add(time.Minute), full.RetryAfter)
}

func TestAtomicReservationBlocksConcurrentBurstBypass(t *testing.T) {
	f := newGuardFixture(t, defaultLimits(), memoryCounterFor)
	ctx := context.Background()

	runBurst := func(n int, fn func() Verdict) (passed, challenged, limited int) {
		var wg sync.WaitGroup
		var mu sync.Mutex
		start := make(chan struct{})
		for range n {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				v := fn()
				mu.Lock()
				switch v.Status {
				case termv1.Status_STATUS_SUCCESS:
					passed++
				case termv1.Status_STATUS_HUMAN_CHECK_FAILED:
					challenged++
				case termv1.Status_STATUS_RATE_LIMITED:
					limited++
				}
				mu.Unlock()
			}()
		}
		close(start)
		wg.Wait()
		return passed, challenged, limited
	}

	// OrderPerMinute = 6 -> at most half (3) unproved orders pass even under 20 concurrent requests;
	// every remaining request is either challenged or rate limited depending on scheduling order.
	p, ch, lim := runBurst(20, func() Verdict { return f.Order(ctx, "198.51.100.20", "") })
	require.Equal(t, 3, p, "at most half the order limit passes without proof")
	require.Equal(t, 17, ch+lim)

	// InAppOrder has no challenge: at most 6 pass out of 20 concurrent requests.
	p, ch, lim = runBurst(20, func() Verdict { return f.InAppOrder(ctx, "line-1", "burst-user") })
	require.Equal(t, 6, p)
	require.Zero(t, ch)
	require.Equal(t, 14, lim)

	// LookupMissPer10Minutes = 20 -> at most half (10) unproved lookups pass under 30 concurrent requests.
	p, ch, lim = runBurst(30, func() Verdict { return f.Lookup(ctx, "198.51.100.21", "puUnknown0000001", "") })
	require.Equal(t, 10, p)
	require.Equal(t, 20, ch+lim)

	// CouponOrder bounds coupon hoarding across consecutive minutes within the 15-min window.
	for range 6 {
		require.True(t, f.CouponOrder(ctx, "198.51.100.22").Passed())
	}
	f.now = guardNow.Add(2 * time.Minute)
	require.Equal(t, termv1.Status_STATUS_RATE_LIMITED, f.CouponOrder(ctx, "198.51.100.22").Status)
	f.now = guardNow.Add(15 * time.Minute)
	require.True(t, f.CouponOrder(ctx, "198.51.100.22").Passed())
}
