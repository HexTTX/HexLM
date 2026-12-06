package services

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/termsession"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

// The scored signals the server records for itself. When Redis is active through the shared
// backend, all replicas share the sliding windows and signal gates; without Redis (or during a
// Redis outage), each tracker falls back automatically to bounded process-local memory.
const (
	// concurrentCheckEvery bounds how often one identity's live sessions are counted on heartbeats.
	concurrentCheckEvery = 5 * time.Minute
	// signalOncePer is how often the same signal is recorded for one identity at most.
	signalOncePer = time.Hour
	// linkOncePer is how often a link density signal is recorded for one identity at most.
	linkOncePer = 24 * time.Hour
	// linkIPWindow is the day a source address's identities are counted over.
	linkIPWindow = 24 * time.Hour
	// patternKeep bounds the request times one session keeps.
	patternKeep = 200
	// riskMemoryCap is how many keys a memory map holds before stale ones are dropped.
	riskMemoryCap = 100000
	// riskRedisTimeout caps how long a risk tracker waits on Redis before falling back locally.
	riskRedisTimeout = time.Second
	// sessionIPDriftThreshold is how many distinct drifted sources on one session inside the geo
	// window trigger a geo jump signal.
	sessionIPDriftThreshold = 3
	// patternBurstMaxAvgInterval flags sustained high-rate bursts over at least PatternMinRequests.
	patternBurstMaxAvgInterval = 1500 * time.Millisecond
	// patternClusterMinRatio and patternClusterTolerance catch jitter-padded polling whose CV
	// stays above PatternMaxCV while nearly all gaps remain clustered around the median interval.
	patternClusterMinRatio  = 0.85
	patternClusterTolerance = 0.25
)

var (
	// riskProvinceScript atomically reads the previous "<province>|<unix_ms>" entry and replaces
	// it with the latest observation and TTL.
	riskProvinceScript = redis.NewScript(`
local prev = redis.call('GET', KEYS[1])
redis.call('SET', KEYS[1], ARGV[1], 'PX', ARGV[2])
if not prev then
	return false
end
return prev
`)

	// riskSlidingSetScript maintains a sliding-window distinct-member set in a Redis ZSET.
	// ARGV: now_ms, member, expire_before_ms, ttl_ms.
	riskSlidingSetScript = redis.NewScript(`
redis.call('ZADD', KEYS[1], ARGV[1], ARGV[2])
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', ARGV[3])
local count = redis.call('ZCARD', KEYS[1])
redis.call('PEXPIRE', KEYS[1], ARGV[4])
return count
`)

	// riskPatternAddScript appends a unique timestamp entry to a session's sliding window, trims
	// old or excess entries, refreshes TTL, and returns all remaining entries in ascending order.
	// ARGV: now_ms, member, expire_before_ms, max_keep, ttl_ms.
	riskPatternAddScript = redis.NewScript(`
redis.call('ZADD', KEYS[1], ARGV[1], ARGV[2])
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', ARGV[3])
local card = redis.call('ZCARD', KEYS[1])
local keep = tonumber(ARGV[4])
if card > keep then
	redis.call('ZREMRANGEBYRANK', KEYS[1], 0, card - keep - 1)
end
redis.call('PEXPIRE', KEYS[1], ARGV[5])
return redis.call('ZRANGE', KEYS[1], 0, -1)
`)

	patternSeq atomic.Uint64
)

// riskRedisClient returns the active shared backend and Redis client when Redis is serving, or
// (nil, nil) so callers seamlessly fall back to process-local maps.
func riskRedisClient() (*kit.SharedBackend, *redis.Client) {
	backend := kit.Shared()
	if backend == nil {
		return nil, nil
	}
	client, err := backend.Client()
	if err != nil || client == nil {
		return nil, nil
	}
	return backend, client
}

func minTTLMillis(window time.Duration) int64 {
	ms := window.Milliseconds()
	if ms < 1000 {
		return 1000
	}
	return ms
}

// signalGate remembers when something was last done for a key, so a burst counts once.
type signalGate struct {
	mu     sync.Mutex
	prefix string
	last   map[string]time.Time
}

func newSignalGate(prefix ...string) *signalGate {
	p := ""
	if len(prefix) > 0 {
		p = prefix[0]
	}
	return &signalGate{prefix: p, last: map[string]time.Time{}}
}

func (g *signalGate) redisKey(key string) string {
	return kit.SharedKeyPrefix + "risk:gate:" + g.prefix + key
}

// pass reports whether the key may go again at now, and marks it gone when it may.
func (g *signalGate) pass(key string, now time.Time, every time.Duration) bool {
	if backend, client := riskRedisClient(); client != nil && every > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), riskRedisTimeout)
		defer cancel()
		ok, err := client.SetNX(ctx, g.redisKey(key), "1", every).Result()
		if backend.Report(err) == nil {
			return ok
		}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.last == nil {
		g.last = map[string]time.Time{}
	}
	if last, ok := g.last[key]; ok && now.Sub(last) < every {
		return false
	}
	if len(g.last) >= riskMemoryCap {
		for stale, at := range g.last {
			if now.Sub(at) >= linkOncePer {
				delete(g.last, stale)
			}
		}
	}
	g.last[key] = now
	return true
}

var (
	concurrentChecks = newSignalGate("conc:")
	signalGates      = newSignalGate()
	requestTimes     = &patternBook{sessions: map[string][]time.Time{}}
	lastProvinces    = &provinceBook{seen: map[string]provinceSeen{}}
	sourceIdentities = &sourceBook{prefix: "risk:src:", sources: map[string]map[string]time.Time{}}
	sessionIPs       = &sourceBook{prefix: "risk:sip:", sources: map[string]map[string]time.Time{}}
)

func (s *RiskService) recordScored(appID, endUserID, signalType string, deviceID *string, now time.Time, every time.Duration) {
	if !signalGates.pass(signalType+"|"+appID+"|"+endUserID, now, every) {
		return
	}
	owner := endUserID
	s.recordSignal(models.RiskSignal{AppID: appID, SignalType: signalType, EndUserID: &owner, DeviceID: deviceID, OccurredAt: now})
}

// ObserveOnline counts, at most every few minutes, the sessions an identity holds online and
// records a concurrent device signal when they exceed the effective cap. Enterprise identities
// also record signals for admin audit visibility, while automated score enforcement remains
// scoped to personal identities.
func (s *RiskService) ObserveOnline(session termsession.Session, now time.Time) {
	if session.EndUserID == "" {
		return
	}
	key := session.AppID + "|" + session.EndUserID
	if !concurrentChecks.pass(key, now, concurrentCheckEvery) {
		return
	}
	match := termsession.Match{AppIDs: []string{session.AppID}, EndUserID: session.EndUserID}
	store := termsession.Default()
	var liveCount int
	if counter, ok := store.(interface {
		CountLive(termsession.Match, time.Time) int
	}); ok {
		liveCount = counter.CountLive(match, now)
	} else {
		liveCount = len(store.List(match, now))
	}
	if liveCount > s.effectiveDeviceCap(session) {
		s.recordScored(session.AppID, session.EndUserID, models.SignalConcurrentDevice, nil, now, signalOncePer)
	}
}

// effectiveDeviceCap clamps the global DeviceCap to a stricter line SessionQuota so single-seat
// or low-quota lines are not masked by the global cap of 4. Shared enterprise credentials that
// legitimately span multiple machines under one EndUserID use the organization's SeatCap instead
// of tripping the per-user device cap.
func (s *RiskService) effectiveDeviceCap(session termsession.Session) int {
	deviceCap := config.GetRiskDeviceCap()
	if s.db == nil {
		return deviceCap
	}
	if session.AppID != "" {
		var app models.App
		if err := s.db.Select("app_id", "session_quota").Where("app_id = ?", session.AppID).Take(&app).Error; err == nil {
			if app.SessionQuota != nil && *app.SessionQuota > 0 && *app.SessionQuota < deviceCap {
				deviceCap = *app.SessionQuota
			}
		}
	}
	if session.OrganizationID != "" && session.SeatKey == "" {
		var org models.Organization
		if err := s.db.Select("organization_id", "member_mode", "seat_cap").Where("organization_id = ?", session.OrganizationID).Take(&org).Error; err == nil {
			if org.MemberMode == models.OrgMemberShared && org.SeatCap > deviceCap {
				deviceCap = org.SeatCap
			}
		}
	}
	return deviceCap
}

// patternBook keeps the recent daily request times of each session.
type patternBook struct {
	mu       sync.Mutex
	sessions map[string][]time.Time
}

// add keeps one request time and reports whether the session's requests inside the window show
// machine-like timing, sustained burst flooding, or jitter-padded polling; a judged run starts
// over.
func (b *patternBook) add(sessionID string, now time.Time, window time.Duration, bar config.RiskSignalConfig) bool {
	if backend, client := riskRedisClient(); client != nil {
		ctx, cancel := context.WithTimeout(context.Background(), riskRedisTimeout)
		defer cancel()
		redisKey := kit.SharedKeyPrefix + "risk:pat:" + sessionID
		member := fmt.Sprintf("%020d:%08x", now.UnixNano(), patternSeq.Add(1))
		cutoffMS := now.UnixMilli() - window.Milliseconds() - 1
		members, err := riskPatternAddScript.Run(ctx, client, []string{redisKey},
			now.UnixMilli(), member, cutoffMS, patternKeep, minTTLMillis(window)).StringSlice()
		if backend.Report(err) == nil {
			times := make([]time.Time, 0, len(members))
			for _, entry := range members {
				raw, _, ok := strings.Cut(entry, ":")
				if !ok {
					continue
				}
				ns, parseErr := strconv.ParseInt(raw, 10, 64)
				if parseErr != nil {
					continue
				}
				times = append(times, time.Unix(0, ns))
			}
			slices.SortFunc(times, time.Time.Compare)
			if !isMachinePattern(times, bar) {
				return false
			}
			_ = backend.Report(client.Del(ctx, redisKey).Err())
			return true
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.sessions == nil {
		b.sessions = map[string][]time.Time{}
	}
	if len(b.sessions) >= riskMemoryCap {
		for id, times := range b.sessions {
			if len(times) == 0 || now.Sub(times[len(times)-1]) >= window {
				delete(b.sessions, id)
			}
		}
	}
	times := append(b.sessions[sessionID], now)
	if len(times) >= 2 && times[len(times)-1].Before(times[len(times)-2]) {
		slices.SortFunc(times, time.Time.Compare)
	}
	start := 0
	for start < len(times) && now.Sub(times[start]) > window {
		start++
	}
	times = times[start:]
	if len(times) > patternKeep {
		times = times[len(times)-patternKeep:]
	}
	if !isMachinePattern(times, bar) {
		b.sessions[sessionID] = times
		return false
	}
	delete(b.sessions, sessionID)
	return true
}

func isMachinePattern(times []time.Time, bar config.RiskSignalConfig) bool {
	n := len(times)
	if n < bar.PatternMinRequests {
		return false
	}
	if intervalSpread(times) < bar.PatternMaxCV {
		return true
	}
	if span := times[n-1].Sub(times[0]); span > 0 && span < time.Duration(n-1)*patternBurstMaxAvgInterval {
		return true
	}
	if n >= 2*bar.PatternMinRequests && gapsClusterAroundMedian(times) {
		return true
	}
	return false
}

// gapsClusterAroundMedian catches jitter-padded polling (such as uniform +/-20% jitter) that
// pushes CV above PatternMaxCV while still keeping nearly all gaps tightly centered on one cadence.
func gapsClusterAroundMedian(times []time.Time) bool {
	if len(times) < 3 {
		return false
	}
	gaps := make([]float64, 0, len(times)-1)
	for i := 1; i < len(times); i++ {
		gaps = append(gaps, times[i].Sub(times[i-1]).Seconds())
	}
	slices.Sort(gaps)
	m := len(gaps)
	var median float64
	if m%2 == 1 {
		median = gaps[m/2]
	} else {
		median = (gaps[m/2-1] + gaps[m/2]) / 2
	}
	low := median * (1 - patternClusterTolerance)
	high := median * (1 + patternClusterTolerance)
	inBand := 0
	for _, gap := range gaps {
		if gap >= low && gap <= high {
			inBand++
		}
	}
	return float64(inBand)/float64(m) >= patternClusterMinRatio
}

// intervalSpread is the coefficient of variation of the gaps between the times.
func intervalSpread(times []time.Time) float64 {
	if len(times) < 3 {
		return math.Inf(1)
	}
	gaps := make([]float64, 0, len(times)-1)
	sum := 0.0
	for i := 1; i < len(times); i++ {
		gap := times[i].Sub(times[i-1]).Seconds()
		gaps = append(gaps, gap)
		sum += gap
	}
	mean := sum / float64(len(gaps))
	if mean <= 0 {
		return 0
	}
	variance := 0.0
	for _, gap := range gaps {
		variance += (gap - mean) * (gap - mean)
	}
	return math.Sqrt(variance/float64(len(gaps))) / mean
}

// ObserveDaily notes a daily request of a session and records a request pattern signal when the
// session's requests inside the pattern window exhibit automated polling or burst behavior.
func (s *RiskService) ObserveDaily(session termsession.Session, now time.Time) {
	if session.EndUserID == "" {
		return
	}
	if requestTimes.add(session.SessionID, now, config.GetRiskPatternWindow(), config.GetRiskSignals()) {
		s.recordScored(session.AppID, session.EndUserID, models.SignalReqPattern, nil, now, signalOncePer)
	}
}

// provinceBook keeps the province each identity last signed in from.
type provinceBook struct {
	mu   sync.Mutex
	seen map[string]provinceSeen
}

type provinceSeen struct {
	province string
	at       time.Time
}

// jumped keeps the province of an observation and reports whether the one before it, inside the
// window, was another province.
func (b *provinceBook) jumped(key, province string, now time.Time, window time.Duration) bool {
	if backend, client := riskRedisClient(); client != nil {
		ctx, cancel := context.WithTimeout(context.Background(), riskRedisTimeout)
		defer cancel()
		ttl := max(2*window, 24*time.Hour)
		value := province + "|" + strconv.FormatInt(now.UnixMilli(), 10)
		prev, err := riskProvinceScript.Run(ctx, client, []string{kit.SharedKeyPrefix + "risk:prov:" + key},
			value, ttl.Milliseconds()).Text()
		reported := backend.Report(err)
		if reported == nil {
			idx := strings.LastIndexByte(prev, '|')
			if idx <= 0 {
				return false
			}
			prevProvince := prev[:idx]
			prevMS, parseErr := strconv.ParseInt(prev[idx+1:], 10, 64)
			if parseErr != nil || prevProvince == province {
				return false
			}
			delta := now.UnixMilli() - prevMS
			if delta < 0 {
				delta = -delta
			}
			return delta <= window.Milliseconds()
		}
		if errors.Is(reported, redis.Nil) {
			return false
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.seen == nil {
		b.seen = map[string]provinceSeen{}
	}
	if len(b.seen) >= riskMemoryCap {
		for stale, seen := range b.seen {
			if now.Sub(seen.at) > window {
				delete(b.seen, stale)
			}
		}
	}
	previous, ok := b.seen[key]
	b.seen[key] = provinceSeen{province: province, at: now}
	return ok && previous.province != province && now.Sub(previous.at) <= window
}

// sourceBook keeps a sliding window of distinct members per key (source-to-identities or
// session-to-drifted-sources).
type sourceBook struct {
	mu      sync.Mutex
	prefix  string
	sources map[string]map[string]time.Time
}

func (b *sourceBook) redisKey(key string) string {
	prefix := b.prefix
	if prefix == "" {
		prefix = "risk:src:"
	}
	if prefix == "risk:src:" {
		key = strings.Replace(key, "|", ":", 1)
	}
	return kit.SharedKeyPrefix + prefix + key
}

// count keeps an observation and returns how many distinct members appeared for key inside window.
func (b *sourceBook) count(key, member string, now time.Time, window time.Duration) int {
	if backend, client := riskRedisClient(); client != nil {
		ctx, cancel := context.WithTimeout(context.Background(), riskRedisTimeout)
		defer cancel()
		cutoffMS := now.UnixMilli() - window.Milliseconds() - 1
		count, err := riskSlidingSetScript.Run(ctx, client, []string{b.redisKey(key)},
			now.UnixMilli(), member, cutoffMS, minTTLMillis(window)).Int()
		if backend.Report(err) == nil {
			return count
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.sources == nil {
		b.sources = map[string]map[string]time.Time{}
	}
	if len(b.sources) >= riskMemoryCap {
		for stale, members := range b.sources {
			fresh := false
			for _, at := range members {
				fresh = fresh || now.Sub(at) <= window
			}
			if !fresh {
				delete(b.sources, stale)
			}
		}
	}
	members := b.sources[key]
	if members == nil {
		members = map[string]time.Time{}
		b.sources[key] = members
	}
	members[member] = now
	for existing, at := range members {
		if now.Sub(at) > window {
			delete(members, existing)
		}
	}
	return len(members)
}

// ObserveSessionSource watches verified heartbeat and daily frames for session IP drift and
// mid-session cross-province jumps. Requests matching the session's original normalized source
// return immediately without touching shared trackers.
func (s *RiskService) ObserveSessionSource(session termsession.Session, source string, now time.Time) {
	if session.EndUserID == "" || session.SessionID == "" {
		return
	}
	normalized := kit.NormalizeClientSource(source)
	if normalized == "" || normalized == kit.NormalizeClientSource(session.IP) {
		return
	}
	bar := config.GetRiskSignals()
	window := time.Duration(bar.GeoWindowMinutes) * time.Minute
	if sessionIPs.count(session.SessionID, normalized, now, window) >= sessionIPDriftThreshold {
		s.recordScored(session.AppID, session.EndUserID, models.SignalGeoJump, nil, now, signalOncePer)
	}
	if regions := GetIPRegionService(); regions != nil {
		if geoIP := geoIPForSource(source); geoIP != "" {
			if province := regions.Resolve(geoIP).Province; province != "" {
				key := session.AppID + "|" + session.EndUserID
				if lastProvinces.jumped(key, province, now, window) {
					s.recordScored(session.AppID, session.EndUserID, models.SignalGeoJump, nil, now, signalOncePer)
				}
			}
		}
	}
}

// AuthObservation is one first authentication or session rebuild the risk engine looks at.
type AuthObservation struct {
	AppID, EndUserID, DeviceID, Source string
	Enterprise                         bool
	Now                                time.Time
}

// geoIPForSource extracts a plain IP address for geolocation lookup even when source was already
// normalized into an IPv6 /64 prefix or carries a port.
func geoIPForSource(source string) string {
	trimmed := strings.TrimSpace(source)
	if trimmed == "" {
		return ""
	}
	if prefix, err := netip.ParsePrefix(trimmed); err == nil {
		return prefix.Addr().Unmap().WithZone("").String()
	}
	if host, _, err := net.SplitHostPort(trimmed); err == nil {
		trimmed = host
	}
	if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
		trimmed = trimmed[1 : len(trimmed)-1]
	}
	if addr, err := netip.ParseAddr(trimmed); err == nil {
		return addr.Unmap().WithZone("").String()
	}
	return trimmed
}

// ObserveAuth looks at a sign-in for a jump between provinces and for a device or a source address
// shared by too many identities of the line. Enterprise identities also record signals for admin
// audit visibility while remaining exempt from automated score enforcement.
func (s *RiskService) ObserveAuth(ctx context.Context, input AuthObservation) {
	service := s.WithContext(context.WithoutCancel(ctx))
	bar := config.GetRiskSignals()
	if regions := GetIPRegionService(); regions != nil && input.Source != "" {
		if geoIP := geoIPForSource(input.Source); geoIP != "" {
			if province := regions.Resolve(geoIP).Province; province != "" {
				key := input.AppID + "|" + input.EndUserID
				if lastProvinces.jumped(key, province, input.Now, time.Duration(bar.GeoWindowMinutes)*time.Minute) {
					service.recordScored(input.AppID, input.EndUserID, models.SignalGeoJump, nil, input.Now, signalOncePer)
				}
			}
		}
	}
	if input.DeviceID != "" && service.db != nil {
		var holders int64
		err := service.db.Model(&models.ReissueCredential{}).Where("app_id = ? AND device_id = ?", input.AppID, input.DeviceID).
			Distinct("end_user_id").Count(&holders).Error
		if err == nil && holders > int64(bar.LinkDeviceIdentities) {
			device := input.DeviceID
			service.recordScored(input.AppID, input.EndUserID, models.SignalLinkDensity, &device, input.Now, linkOncePer)
			return
		}
	}
	if normalizedSource := kit.NormalizeClientSource(input.Source); normalizedSource != "" &&
		sourceIdentities.count(input.AppID+":"+normalizedSource, input.EndUserID, input.Now, linkIPWindow) > bar.LinkIPIdentities {
		service.recordScored(input.AppID, input.EndUserID, models.SignalLinkDensity, nil, input.Now, linkOncePer)
	}
}

// recordPaymentRiskInTx records a payment risk signal when an identity's orders of the payment
// window were refunded at least PaymentRefunds times, the one refunded now included; once a day
// at most per identity.
func recordPaymentRiskInTx(tx *gorm.DB, purchaseID string, now time.Time) error {
	var purchase models.Purchase
	if err := tx.Select("purchase_id", "app_id", "end_user_id").Where("purchase_id = ?", purchaseID).Take(&purchase).Error; err != nil {
		return err
	}
	if purchase.EndUserID == nil || *purchase.EndUserID == "" {
		return nil
	}
	bar := config.GetRiskSignals()
	since, at := instantCondition(tx, "purchased_at", ">=", now.AddDate(0, 0, -bar.PaymentWindowDays))
	var refunded int64
	if err := tx.Model(&models.Purchase{}).Where("app_id = ? AND end_user_id = ? AND status = ?", purchase.AppID, *purchase.EndUserID, models.PurchaseStatusRefunded).
		Where(since, at).Count(&refunded).Error; err != nil {
		return err
	}
	if refunded < int64(bar.PaymentRefunds) || !signalGates.pass(models.SignalPaymentRisk+"|"+purchase.AppID+"|"+*purchase.EndUserID, now, linkOncePer) {
		return nil
	}
	return tx.Create(&models.RiskSignal{SignalID: uuid.NewString(), AppID: purchase.AppID, SignalType: models.SignalPaymentRisk,
		EndUserID: purchase.EndUserID, OccurredAt: now}).Error
}
