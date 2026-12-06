package services

import (
	"context"
	"math"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/termsession"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// The scored signals the server records for itself. Each is kept in
// process memory until it counts: the evidence of one instance is enough to judge, and a restart
// at worst starts the count again.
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
)

// signalGate remembers when something was last done for a key, so a burst counts once.
type signalGate struct {
	mu   sync.Mutex
	last map[string]time.Time
}

func newSignalGate() *signalGate { return &signalGate{last: map[string]time.Time{}} }

// pass reports whether the key may go again at now, and marks it gone when it may.
func (g *signalGate) pass(key string, now time.Time, every time.Duration) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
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
	concurrentChecks = newSignalGate()
	signalGates      = newSignalGate()
	requestTimes     = &patternBook{sessions: map[string][]time.Time{}}
	lastProvinces    = &provinceBook{seen: map[string]provinceSeen{}}
	sourceIdentities = &sourceBook{sources: map[string]map[string]time.Time{}}
)

func (s *RiskService) recordScored(appID, endUserID, signalType string, deviceID *string, now time.Time, every time.Duration) {
	if !signalGates.pass(signalType+"|"+appID+"|"+endUserID, now, every) {
		return
	}
	owner := endUserID
	s.recordSignal(models.RiskSignal{AppID: appID, SignalType: signalType, EndUserID: &owner, DeviceID: deviceID, OccurredAt: now})
}

// ObserveOnline counts, at most every few minutes, the sessions a personal identity holds online
// and records a concurrent device signal when they are more than DeviceCap. Enterprise identities
// are bounded by their seats instead.
func (s *RiskService) ObserveOnline(session termsession.Session, now time.Time) {
	if session.OrganizationID != "" || session.EndUserID == "" {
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
	if liveCount > config.GetRiskDeviceCap() {
		s.recordScored(session.AppID, session.EndUserID, models.SignalConcurrentDevice, nil, now, signalOncePer)
	}
}

// patternBook keeps the recent daily request times of each session.
type patternBook struct {
	mu       sync.Mutex
	sessions map[string][]time.Time
}

// add keeps one request time and reports whether the session's requests inside the window are
// many and evenly spaced enough to be a machine's; a judged run starts over.
func (b *patternBook) add(sessionID string, now time.Time, window time.Duration, bar config.RiskSignalConfig) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.sessions) >= riskMemoryCap {
		for id, times := range b.sessions {
			if len(times) == 0 || now.Sub(times[len(times)-1]) >= window {
				delete(b.sessions, id)
			}
		}
	}
	times := append(b.sessions[sessionID], now)
	start := 0
	for start < len(times) && now.Sub(times[start]) > window {
		start++
	}
	times = times[start:]
	if len(times) > patternKeep {
		times = times[len(times)-patternKeep:]
	}
	if len(times) < bar.PatternMinRequests || intervalSpread(times) >= bar.PatternMaxCV {
		b.sessions[sessionID] = times
		return false
	}
	delete(b.sessions, sessionID)
	return true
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
// session's requests inside the pattern window come at machine-like even gaps.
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

// jumped keeps the province of a sign-in and reports whether the one before it, inside the window,
// was another province.
func (b *provinceBook) jumped(key, province string, now time.Time, window time.Duration) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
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

// sourceBook keeps which identities signed in from each source address of a line in the last day.
type sourceBook struct {
	mu      sync.Mutex
	sources map[string]map[string]time.Time
}

// count keeps a sign-in and returns how many identities signed in from the source in the window.
func (b *sourceBook) count(key, endUserID string, now time.Time, window time.Duration) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.sources) >= riskMemoryCap {
		for stale, users := range b.sources {
			fresh := false
			for _, at := range users {
				fresh = fresh || now.Sub(at) <= window
			}
			if !fresh {
				delete(b.sources, stale)
			}
		}
	}
	users := b.sources[key]
	if users == nil {
		users = map[string]time.Time{}
		b.sources[key] = users
	}
	users[endUserID] = now
	for user, at := range users {
		if now.Sub(at) > window {
			delete(users, user)
		}
	}
	return len(users)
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

// ObserveAuth looks at a sign-in for a jump between provinces and, for personal identities, for a
// device or a source address shared by too many identities of the line. A failed look only costs
// the evidence.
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
	if input.Enterprise {
		return
	}
	if input.DeviceID != "" {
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
		sourceIdentities.count(input.AppID+"|"+normalizedSource, input.EndUserID, input.Now, linkIPWindow) > bar.LinkIPIdentities {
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
