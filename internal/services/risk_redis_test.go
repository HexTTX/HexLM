package services

import (
	"fmt"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/termsession"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func setupRiskSharedRedis(t *testing.T) *miniredis.Miniredis {
	t.Helper()
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	backend := kit.NewSharedBackend(kit.SharedOptions{Client: client, Shape: "multi"})
	t.Cleanup(backend.Close)

	previousShared, previousCache := kit.Shared(), kit.GlobalCacheManager()
	kit.SetShared(backend)
	kit.SetGlobalCacheManager(kit.NewSharedCacheManager(backend))
	clearLocalRiskTrackers()
	t.Cleanup(func() {
		clearLocalRiskTrackers()
		kit.SetShared(previousShared)
		kit.SetGlobalCacheManager(previousCache)
	})
	return server
}

// clearLocalRiskTrackers wipes all process-local risk maps to simulate a subsequent request
// landing on a different replica with no in-memory state from previous calls.
func clearLocalRiskTrackers() {
	for _, gate := range []*signalGate{concurrentChecks, signalGates} {
		gate.mu.Lock()
		gate.last = map[string]time.Time{}
		gate.mu.Unlock()
	}
	requestTimes.mu.Lock()
	requestTimes.sessions = map[string][]time.Time{}
	requestTimes.mu.Unlock()

	lastProvinces.mu.Lock()
	lastProvinces.seen = map[string]provinceSeen{}
	lastProvinces.mu.Unlock()

	for _, book := range []*sourceBook{sourceIdentities, sessionIPs} {
		book.mu.Lock()
		book.sources = map[string]map[string]time.Time{}
		book.mu.Unlock()
	}
}

func stubRiskIPRegions(t *testing.T, regions map[string]string) {
	t.Helper()
	original := ipRegionServices
	ipRegionServices = newIPRegionRegistry(func() (*IPRegionService, error) {
		return newIPRegionService(&fakeIPRegionLookup{regions: regions}), nil
	})
	require.NoError(t, ipRegionServices.Init())
	t.Cleanup(func() { ipRegionServices = original })
}

func TestRiskTrackersCrossReplicaGeoJumpAndSignalGate(t *testing.T) {
	db := setupRiskTestDB(t)
	server := setupRiskSharedRedis(t)
	stubRiskIPRegions(t, map[string]string{
		"198.51.100.10": "中国|上海市|上海市|电信|CN",
		"198.51.100.20": "中国|广东省|深圳市|电信|CN",
		"198.51.100.30": "中国|北京市|北京市|电信|CN",
	})

	risk := NewRiskService(db)
	userID := newOAuthIdentity(t, db, "line-redis-geo").EndUser.EndUserID
	now := identityTestNow

	// Replica A observes sign-in from Shanghai.
	risk.ObserveAuth(t.Context(), AuthObservation{AppID: "line-redis-geo", EndUserID: userID, Source: "198.51.100.10", Now: now})
	require.Zero(t, countSignals(t, db, userID, models.SignalGeoJump))
	provKey := kit.SharedKeyPrefix + "risk:prov:line-redis-geo|" + userID
	require.True(t, server.Exists(provKey))
	require.GreaterOrEqual(t, server.TTL(provKey), 23*time.Hour)

	// Switch to Replica B (empty local maps): Guangdong within geo window triggers GeoJump.
	clearLocalRiskTrackers()
	risk.ObserveAuth(t.Context(), AuthObservation{AppID: "line-redis-geo", EndUserID: userID, Source: "198.51.100.20", Now: now.Add(15 * time.Minute)})
	require.EqualValues(t, 1, countSignals(t, db, userID, models.SignalGeoJump))

	// Switch to Replica A again: another jump within signalOncePer is suppressed by Redis signalGate.
	clearLocalRiskTrackers()
	risk.ObserveAuth(t.Context(), AuthObservation{AppID: "line-redis-geo", EndUserID: userID, Source: "198.51.100.30", Now: now.Add(20 * time.Minute)})
	require.EqualValues(t, 1, countSignals(t, db, userID, models.SignalGeoJump))

	// Once the gate TTL expires in Redis, a new jump on Replica B records a second signal.
	server.FastForward(signalOncePer + time.Second)
	clearLocalRiskTrackers()
	risk.ObserveAuth(t.Context(), AuthObservation{AppID: "line-redis-geo", EndUserID: userID, Source: "198.51.100.10", Now: now.Add(30 * time.Minute)})
	require.EqualValues(t, 2, countSignals(t, db, userID, models.SignalGeoJump))
}

func TestRiskTrackersCrossReplicaSourceLinkDensity(t *testing.T) {
	db := setupRiskTestDB(t)
	server := setupRiskSharedRedis(t)
	risk := NewRiskService(db)
	now := identityTestNow
	threshold := config.DefaultRiskSignals.LinkIPIdentities

	// Replica A observes the first 15 distinct identities on the same IPv6 /64.
	for i := range 15 {
		uid := newOAuthIdentity(t, db, "line-redis-src").EndUser.EndUserID
		source := fmt.Sprintf("2001:db8:cafe:1::%x", i+1)
		risk.ObserveAuth(t.Context(), AuthObservation{AppID: "line-redis-src", EndUserID: uid, Source: source, Now: now})
		require.Zero(t, countSignals(t, db, uid, models.SignalLinkDensity))
	}

	// Switch to Replica B (empty local maps): remaining identities push the shared ZSET past threshold.
	clearLocalRiskTrackers()
	var triggeredUser string
	for i := 15; i <= threshold; i++ {
		uid := newOAuthIdentity(t, db, "line-redis-src").EndUser.EndUserID
		source := fmt.Sprintf("2001:db8:cafe:1::%x", i+100)
		risk.ObserveAuth(t.Context(), AuthObservation{AppID: "line-redis-src", EndUserID: uid, Source: source, Now: now.Add(time.Minute)})
		triggeredUser = uid
	}
	require.True(t, server.Exists(kit.SharedKeyPrefix+"risk:src:line-redis-src:2001:db8:cafe:1::/64"))
	require.EqualValues(t, 1, countSignals(t, db, triggeredUser, models.SignalLinkDensity))
}

func TestRiskTrackersCrossReplicaRequestPattern(t *testing.T) {
	db := setupRiskTestDB(t)
	server := setupRiskSharedRedis(t)
	risk := NewRiskService(db)
	userID := newOAuthIdentity(t, db, "line-redis-pat").EndUser.EndUserID
	session := termsession.Session{SessionID: "sess-pat-" + uuid.NewString(), AppID: "line-redis-pat", EndUserID: userID}
	bar := config.DefaultRiskSignals
	start := identityTestNow

	// Replica A observes the first half of a machine-like request sequence.
	half := bar.PatternMinRequests / 2
	for i := range half {
		risk.ObserveDaily(session, start.Add(time.Duration(i)*10*time.Second))
	}
	require.Zero(t, countSignals(t, db, userID, models.SignalReqPattern))
	patKey := kit.SharedKeyPrefix + "risk:pat:" + session.SessionID
	require.True(t, server.Exists(patKey))

	// Switch to Replica B (empty local maps): second half completes the pattern and clears Redis window.
	clearLocalRiskTrackers()
	for i := half; i < bar.PatternMinRequests; i++ {
		risk.ObserveDaily(session, start.Add(time.Duration(i)*10*time.Second))
	}
	require.EqualValues(t, 1, countSignals(t, db, userID, models.SignalReqPattern))
	require.False(t, server.Exists(patKey), "a judged run must reset the Redis sliding window")
}

func TestRiskTrackersCrossReplicaSessionIPDriftAndProvinceJump(t *testing.T) {
	db := setupRiskTestDB(t)
	server := setupRiskSharedRedis(t)
	stubRiskIPRegions(t, map[string]string{
		"203.0.113.1":  "中国|上海市|上海市|电信|CN",
		"203.0.113.2":  "中国|上海市|上海市|电信|CN",
		"203.0.113.3":  "中国|上海市|上海市|电信|CN",
		"203.0.113.4":  "中国|上海市|上海市|电信|CN",
		"203.0.113.50": "中国|北京市|北京市|电信|CN",
		"203.0.113.60": "中国|广东省|广州市|电信|CN",
	})
	risk := NewRiskService(db)
	now := identityTestNow

	// 1) Session IP drift split across Replica A (2 drifted IPs) and Replica B (3rd drifted IP).
	driftUser := newOAuthIdentity(t, db, "line-redis-sip").EndUser.EndUserID
	driftSess := termsession.Session{
		SessionID: "sess-sip-" + uuid.NewString(),
		AppID:     "line-redis-sip",
		EndUserID: driftUser,
		IP:        "203.0.113.1",
	}
	risk.ObserveSessionSource(driftSess, "203.0.113.2", now)
	risk.ObserveSessionSource(driftSess, "203.0.113.3", now.Add(time.Minute))
	require.Zero(t, countSignals(t, db, driftUser, models.SignalGeoJump))
	require.True(t, server.Exists(kit.SharedKeyPrefix+"risk:sip:"+driftSess.SessionID))

	clearLocalRiskTrackers()
	risk.ObserveSessionSource(driftSess, "203.0.113.4", now.Add(2*time.Minute))
	require.EqualValues(t, 1, countSignals(t, db, driftUser, models.SignalGeoJump))

	// 2) Cross-province jump split across Replica A (sign-in in Beijing) and Replica B (heartbeat in Guangdong).
	jumpUser := newOAuthIdentity(t, db, "line-redis-sip").EndUser.EndUserID
	risk.ObserveAuth(t.Context(), AuthObservation{AppID: "line-redis-sip", EndUserID: jumpUser, Source: "203.0.113.50", Now: now})
	clearLocalRiskTrackers()
	jumpSess := termsession.Session{
		SessionID: "sess-jump-" + uuid.NewString(),
		AppID:     "line-redis-sip",
		EndUserID: jumpUser,
		IP:        "203.0.113.50",
	}
	risk.ObserveSessionSource(jumpSess, "203.0.113.60", now.Add(10*time.Minute))
	require.EqualValues(t, 1, countSignals(t, db, jumpUser, models.SignalGeoJump))
}

func TestRiskTrackersFallBackToMemoryOnRedisOutage(t *testing.T) {
	db := setupRiskTestDB(t)
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{
		Addr:        server.Addr(),
		DialTimeout: 50 * time.Millisecond,
		MaxRetries:  0,
	})
	t.Cleanup(func() { _ = client.Close() })
	backend := kit.NewSharedBackend(kit.SharedOptions{Client: client, Shape: "multi", Threshold: 1})
	t.Cleanup(backend.Close)

	previousShared, previousCache := kit.Shared(), kit.GlobalCacheManager()
	kit.SetShared(backend)
	kit.SetGlobalCacheManager(kit.NewSharedCacheManager(backend))
	clearLocalRiskTrackers()
	t.Cleanup(func() {
		clearLocalRiskTrackers()
		kit.SetShared(previousShared)
		kit.SetGlobalCacheManager(previousCache)
	})

	stubRiskIPRegions(t, map[string]string{
		"198.51.100.71": "中国|上海市|上海市|电信|CN",
		"198.51.100.72": "中国|广东省|深圳市|电信|CN",
	})
	server.Close()

	risk := NewRiskService(db)
	userID := newOAuthIdentity(t, db, "line-fallback").EndUser.EndUserID
	now := identityTestNow

	// With Redis closed, trackers automatically fall back to process-local maps.
	risk.ObserveAuth(t.Context(), AuthObservation{AppID: "line-fallback", EndUserID: userID, Source: "198.51.100.71", Now: now})
	risk.ObserveAuth(t.Context(), AuthObservation{AppID: "line-fallback", EndUserID: userID, Source: "198.51.100.72", Now: now.Add(10 * time.Minute)})
	require.EqualValues(t, 1, countSignals(t, db, userID, models.SignalGeoJump))

	session := termsession.Session{SessionID: "sess-fb-" + uuid.NewString(), AppID: "line-fallback", EndUserID: userID}
	for i := range config.DefaultRiskSignals.PatternMinRequests {
		risk.ObserveDaily(session, now.Add(time.Duration(i)*10*time.Second))
	}
	require.EqualValues(t, 1, countSignals(t, db, userID, models.SignalReqPattern))
}
