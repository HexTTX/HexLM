package services

import (
	"context"
	"encoding/json"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	telemetrySchedulerName = "telemetry"
	// telemetryTypeWindow is how far back the event types of a line count against its cap.
	telemetryTypeWindow = 30 * 24 * time.Hour
	// MaxUserEventTypes caps how many distinct new event types one identity can introduce on a
	// line within telemetryTypeWindow, so one terminal cannot fill all line-wide MaxEventTypes.
	MaxUserEventTypes = 20
	// telemetryUserCacheMax bounds how many per-user event-type sets stay resident in memory.
	telemetryUserCacheMax = 10_000
	// telemetrySweepInterval is how often events past their retention are deleted.
	telemetrySweepInterval = 24 * time.Hour
	// telemetryQueueSize bounds the events waiting for the background writer.
	telemetryQueueSize = 4096
	// telemetryWriteBatch is how many queued events one insert takes.
	telemetryWriteBatch = 200
)

// TelemetryInput is one event as a terminal reported it.
type TelemetryInput struct {
	EventType string
	FeatCode  string
	// OccurredAt is the client's time; zero when the client sent none.
	OccurredAt time.Time
	Extra      map[string]string
}

// TelemetryService takes telemetry events in and keeps them for the owner's queries.
type TelemetryService struct {
	db *gorm.DB
}

// NewTelemetryService builds the service on db, or on the shared database when none is given.
func NewTelemetryService(db ...*gorm.DB) *TelemetryService {
	return &TelemetryService{db: selectServiceDB(db...)}
}

// WithContext returns a service whose database work honors ctx.
func (s *TelemetryService) WithContext(ctx context.Context) *TelemetryService {
	if ctx == nil {
		return s
	}
	return &TelemetryService{db: s.db.WithContext(ctx)}
}

// telemetryName reports whether a type, feature code or field name is acceptable: no control
// characters and within the length. Nothing is cut short, since a shortened type name would
// become another type.
func telemetryName(name string, maxChars int, allowEmpty bool) bool {
	if name == "" {
		return allowEmpty
	}
	if utf8.RuneCountInString(name) > maxChars {
		return false
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func telemetryEventFits(event TelemetryInput, limits config.TelemetryLimits) bool {
	if !telemetryName(event.EventType, limits.MaxNameChars, false) || !telemetryName(event.FeatCode, limits.MaxNameChars, true) {
		return false
	}
	if len(event.Extra) > limits.MaxExtraFields {
		return false
	}
	for name, value := range event.Extra {
		if !telemetryName(name, limits.MaxNameChars, false) || utf8.RuneCountInString(value) > limits.MaxValueChars {
			return false
		}
	}
	return true
}

// Ingest takes a batch in and reports how many events were accepted. Only the first MaxBatch
// events of a batch are considered; an event over a bound, or one that would bring a new event
// type past the line's cap, is left out whole. A batch is never refused as a whole: the client
// would resend it forever. The rest go to the background writer; when its queue is full the
// remainder is not taken, since telemetry is the first writer to give way under load.
func (s *TelemetryService) Ingest(appID, endUserID string, events []TelemetryInput, now time.Time) int {
	limits := config.GetTelemetryLimits()
	if len(events) > limits.MaxBatch {
		events = events[:limits.MaxBatch]
	}
	skew := config.GetRiskTSkewCap()
	rows := make([]models.TelemetryEvent, 0, len(events))
	for _, event := range events {
		if !telemetryEventFits(event, limits) {
			continue
		}
		if !telemetryTypes.admitForUser(s.db, appID, endUserID, event.EventType, limits.MaxEventTypes, now) {
			continue
		}
		occurred := event.OccurredAt
		if occurred.IsZero() || occurred.Sub(now) > skew || now.Sub(occurred) > skew {
			// A time far from the server's cannot be trusted for ordering or retention.
			occurred = now
		}
		extra := event.Extra
		if extra == nil {
			extra = map[string]string{}
		}
		encoded, err := json.Marshal(extra)
		if err != nil {
			continue
		}
		rows = append(rows, models.TelemetryEvent{
			EventID: uuid.NewString(), AppID: appID, EndUserID: endUserID, EventType: event.EventType,
			FeatCode: event.FeatCode, Extra: string(encoded), OccurredAt: occurred.UTC(), IngestedAt: now.UTC(),
		})
	}
	if len(rows) == 0 {
		return 0
	}
	queued, running := telemetryEvents.offer(rows)
	if running {
		return queued
	}
	// No writer runs (tests, or a process without schedulers): write in the request.
	writeTelemetry(s.db, rows)
	return len(rows)
}

// telemetryTypeSet tracks the event types each line used within the window and how many distinct
// new types each identity introduced, so neither line-wide nor per-user caps query the event table
// on every batch. A set is read from the table once, then kept up to date by admitted types: in
// Redis, shared by every instance, when Redis is configured; in this process otherwise.
//
// Concurrency: Safe for concurrent use; mu guards lines and users.
type telemetryTypeSet struct {
	mu    sync.Mutex
	lines map[string]map[string]time.Time // Guarded by mu: app ID to event type to last use
	users map[string]map[string]time.Time // Guarded by mu: appID\x00endUserID to event type to last use
}

var telemetryTypes = &telemetryTypeSet{
	lines: map[string]map[string]time.Time{},
	users: map[string]map[string]time.Time{},
}

// admit reports whether an event of eventType may be taken in for the line without a per-user
// quota, recording the use.
func (t *telemetryTypeSet) admit(db *gorm.DB, appID, eventType string, maxTypes int, now time.Time) bool {
	return t.admitForUser(db, appID, "", eventType, maxTypes, now)
}

// admitForUser reports whether an event of eventType may be taken in for the line and identity,
// recording the use. Already-known line types pass without consuming a user's new-type quota. A
// failure to read types admits the event: losing data over a lookup is worse than one batch going
// past the cap.
func (t *telemetryTypeSet) admitForUser(db *gorm.DB, appID, endUserID, eventType string, maxTypes int, now time.Time) bool {
	backend := kit.Shared()
	if client, err := backend.Client(); client != nil || err != nil {
		if err != nil {
			return true
		}
		return admitSharedTelemetryTypeForUser(backend, client, db, appID, endUserID, eventType, maxTypes, now)
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.lines == nil {
		t.lines = map[string]map[string]time.Time{}
	}
	if t.users == nil {
		t.users = map[string]map[string]time.Time{}
	}
	types, loaded := t.lines[appID]
	if !loaded {
		types = loadTelemetryTypes(db, appID, now)
		t.lines[appID] = types
	}
	since := now.Add(-telemetryTypeWindow)
	if last, ok := types[eventType]; ok && last.After(since) {
		types[eventType] = now
		return true
	}
	live := 0
	for name, last := range types {
		if last.After(since) {
			live++
		} else {
			delete(types, name)
		}
	}
	if live >= maxTypes {
		return false
	}
	if endUserID != "" {
		userKey := appID + "\x00" + endUserID
		userTypes, loadedUser := t.users[userKey]
		if !loadedUser {
			if len(t.users) >= telemetryUserCacheMax {
				t.pruneUsersLocked(since)
			}
			userTypes = loadUserTelemetryTypes(db, appID, endUserID, now)
			t.users[userKey] = userTypes
		}
		userLive := 0
		for name, last := range userTypes {
			if last.After(since) {
				userLive++
			} else {
				delete(userTypes, name)
			}
		}
		if _, knownByUser := userTypes[eventType]; !knownByUser && userLive >= MaxUserEventTypes {
			return false
		}
		userTypes[eventType] = now
	}
	types[eventType] = now
	return true
}

func (t *telemetryTypeSet) pruneUsersLocked(since time.Time) {
	for key, entries := range t.users {
		live := false
		for name, last := range entries {
			if last.After(since) {
				live = true
			} else {
				delete(entries, name)
			}
		}
		if !live {
			delete(t.users, key)
		}
	}
}

func loadTelemetryTypes(db *gorm.DB, appID string, now time.Time) map[string]time.Time {
	return loadScopedTelemetryTypes(db, appID, "", now)
}

func loadUserTelemetryTypes(db *gorm.DB, appID, endUserID string, now time.Time) map[string]time.Time {
	return loadScopedTelemetryTypes(db, appID, endUserID, now)
}

func loadScopedTelemetryTypes(db *gorm.DB, appID, endUserID string, now time.Time) map[string]time.Time {
	types := map[string]time.Time{}
	if db == nil {
		return types
	}
	sinceCond, sinceVal := instantCondition(db, "ingested_at", ">", now.Add(-telemetryTypeWindow).UTC())
	query := db.Model(&models.TelemetryEvent{}).Select("event_type, MAX(ingested_at)").
		Where("app_id = ?", appID).Where(sinceCond, sinceVal)
	if endUserID != "" {
		query = query.Where("end_user_id = ?", endUserID)
	}
	rows, err := query.Group("event_type").Rows()
	if err == nil {
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var eventType string
			var raw any
			if err = rows.Scan(&eventType, &raw); err != nil {
				break
			}
			last, ok := aggregateTime(raw)
			if !ok {
				// Counting the type as used now errs on the side of the cap.
				last = now
			}
			types[eventType] = last
		}
		if err == nil {
			err = rows.Err()
		}
	}
	if err != nil && kit.Logger != nil {
		kit.Logger.Warn("telemetry event types could not be read", zap.String("app_id", appID), zap.Error(err))
	}
	return types
}

// aggregateTime reads the result of MAX() over a time column: MySQL and PostgreSQL hand back a
// time, SQLite the stored text.
func aggregateTime(value any) (time.Time, bool) {
	var text string
	switch v := value.(type) {
	case time.Time:
		return v, true
	case []byte:
		text = string(v)
	case string:
		text = v
	default:
		return time.Time{}, false
	}
	for _, layout := range []string{"2006-01-02 15:04:05.999999999-07:00", time.RFC3339Nano, "2006-01-02 15:04:05.999999999"} {
		if parsed, err := time.Parse(layout, text); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

// telemetryQueue hands events to the background writer so a request never waits on the insert.
//
// Concurrency: Safe for concurrent use. mu is held for reading while events are offered and for
// writing while the writer starts or stops, so after a stop no event slips into a queue nobody
// drains any more.
type telemetryQueue struct {
	mu      sync.RWMutex
	running bool // Guarded by mu
	queue   chan models.TelemetryEvent
}

var telemetryEvents = &telemetryQueue{queue: make(chan models.TelemetryEvent, telemetryQueueSize)}

// offer queues as many events as fit and reports how many it took and whether a writer runs.
func (q *telemetryQueue) offer(rows []models.TelemetryEvent) (int, bool) {
	q.mu.RLock()
	defer q.mu.RUnlock()
	if !q.running {
		return 0, false
	}
	for i, row := range rows {
		select {
		case q.queue <- row:
		default:
			return i, true
		}
	}
	return len(rows), true
}

func (q *telemetryQueue) setRunning(running bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.running = running
}

// take returns up to limit queued events without waiting.
func (q *telemetryQueue) take(limit int) []models.TelemetryEvent {
	var batch []models.TelemetryEvent
	for len(batch) < limit {
		select {
		case row := <-q.queue:
			batch = append(batch, row)
		default:
			return batch
		}
	}
	return batch
}

func writeTelemetry(db *gorm.DB, batch []models.TelemetryEvent) {
	if len(batch) == 0 || db == nil {
		return
	}
	if err := db.CreateInBatches(batch, telemetryWriteBatch).Error; err != nil && kit.Logger != nil {
		kit.Logger.Warn("telemetry events could not be written", zap.Int("count", len(batch)), zap.Error(err))
	}
}

// SweepTelemetry deletes the events taken in before the retention window.
func (s *TelemetryService) SweepTelemetry(now time.Time) (int64, error) {
	beforeCond, beforeVal := instantCondition(s.db, "ingested_at", "<", now.Add(-config.GetTelemetryRetention()).UTC())
	result := s.db.Where(beforeCond, beforeVal).Delete(&models.TelemetryEvent{})
	return result.RowsAffected, result.Error
}

type telemetryScheduler struct {
	service  *TelemetryService
	now      func() time.Time
	stopChan chan struct{}
	stopOnce sync.Once
}

// StartTelemetryScheduler starts the background writer of telemetry events and a daily pass that
// deletes events past telemetry.retention_days.
//
// Lifecycle: StopTelemetryScheduler ends both loops; the writer first writes every event still
// queued. WaitTelemetryScheduler waits for them.
func StartTelemetryScheduler() {
	scheduler := &telemetryScheduler{service: NewTelemetryService(nil), now: time.Now, stopChan: make(chan struct{})}
	if !serviceSchedulerWaits.begin(telemetrySchedulerName, scheduler.stop) {
		if kit.Logger != nil {
			kit.Logger.Warn("telemetry scheduler already running")
		}
		return
	}
	telemetryEvents.setRunning(true)
	var loops sync.WaitGroup
	loops.Add(2)
	go func() {
		defer loops.Done()
		scheduler.writeLoop()
	}()
	go func() {
		defer loops.Done()
		scheduler.sweepLoop()
	}()
	go func() {
		loops.Wait()
		serviceSchedulerWaits.finish(telemetrySchedulerName)
	}()
}

// StopTelemetryScheduler requests graceful scheduler shutdown.
func StopTelemetryScheduler() {
	serviceSchedulerWaits.stop(telemetrySchedulerName)
}

// WaitTelemetryScheduler waits for the scheduler to stop.
func WaitTelemetryScheduler(ctx context.Context) error {
	return serviceSchedulerWaits.wait(telemetrySchedulerName, ctx)
}

func (s *telemetryScheduler) writeLoop() {
	for {
		select {
		case <-s.stopChan:
			telemetryEvents.setRunning(false)
			for batch := telemetryEvents.take(telemetryWriteBatch); len(batch) > 0; batch = telemetryEvents.take(telemetryWriteBatch) {
				writeTelemetry(s.service.db, batch)
			}
			return
		case row := <-telemetryEvents.queue:
			writeTelemetry(s.service.db, append([]models.TelemetryEvent{row}, telemetryEvents.take(telemetryWriteBatch-1)...))
		}
	}
}

func (s *telemetryScheduler) sweepLoop() {
	sweep := func() {
		if s.service.db == nil {
			return
		}
		runAsSchedulerLeaseOwner(s.service.db, telemetrySchedulerName, func() {
			deleted, err := s.service.SweepTelemetry(s.now())
			if kit.Logger == nil {
				return
			}
			if err != nil {
				kit.Logger.Warn("telemetry retention sweep failed", zap.Error(err))
			} else if deleted > 0 {
				kit.Logger.Info("telemetry events past retention deleted", zap.Int64("deleted", deleted))
			}
		})
	}
	sweep()
	ticker := time.NewTicker(telemetrySweepInterval)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopChan:
			return
		case <-ticker.C:
			sweep()
		}
	}
}

func (s *telemetryScheduler) stop() {
	s.stopOnce.Do(func() { close(s.stopChan) })
}

// telemetryTypeScript admits a type for a line and optional user quota: a type already active on
// the line is renewed without consuming a user slot; a new type is admitted only while both the
// line and the submitting user have room. ARGV: since, now, type, max line types, window ms, max
// per-user types.
var telemetryTypeScript = redis.NewScript(`
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', ARGV[1])
if redis.call('ZSCORE', KEYS[1], ARGV[3]) then
	redis.call('ZADD', KEYS[1], ARGV[2], ARGV[3])
	return 1
end
if redis.call('ZCARD', KEYS[1]) >= tonumber(ARGV[4]) then return 0 end
if KEYS[2] and KEYS[2] ~= '' then
	redis.call('ZREMRANGEBYSCORE', KEYS[2], '-inf', ARGV[1])
	if not redis.call('ZSCORE', KEYS[2], ARGV[3]) and redis.call('ZCARD', KEYS[2]) >= tonumber(ARGV[6]) then
		return 0
	end
	redis.call('ZADD', KEYS[2], ARGV[2], ARGV[3])
	redis.call('PEXPIRE', KEYS[2], ARGV[5])
end
redis.call('ZADD', KEYS[1], ARGV[2], ARGV[3])
redis.call('PEXPIRE', KEYS[1], ARGV[5])
return 1
`)

// admitSharedTelemetryType runs line-level admit in Redis without a per-user quota.
func admitSharedTelemetryType(backend *kit.SharedBackend, client *redis.Client, db *gorm.DB, appID, eventType string, maxTypes int, now time.Time) bool {
	return admitSharedTelemetryTypeForUser(backend, client, db, appID, "", eventType, maxTypes, now)
}

// admitSharedTelemetryTypeForUser runs admit in Redis with per-user new-type isolation, seeding
// sets from the table the first time any instance meets the line or user within the window. A
// failure admits, as in memory.
func admitSharedTelemetryTypeForUser(backend *kit.SharedBackend, client *redis.Client, db *gorm.DB, appID, endUserID, eventType string, maxTypes int, now time.Time) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	key := kit.SharedKeyPrefix + "tt:" + appID
	seeded, err := client.SetNX(ctx, key+":seeded", "1", telemetryTypeWindow).Result()
	if backend.Report(err) != nil {
		return true
	}
	if seeded {
		members := []redis.Z{}
		for name, last := range loadTelemetryTypes(db, appID, now) {
			members = append(members, redis.Z{Score: float64(last.UnixMilli()), Member: name})
		}
		if len(members) > 0 {
			if backend.Report(client.ZAdd(ctx, key, members...).Err()) != nil {
				return true
			}
		}
	}
	keys := []string{key}
	if endUserID != "" {
		userKey := kit.SharedKeyPrefix + "ttu:" + appID + ":" + endUserID
		userSeeded, err := client.SetNX(ctx, userKey+":seeded", "1", telemetryTypeWindow).Result()
		if backend.Report(err) != nil {
			return true
		}
		if userSeeded {
			members := []redis.Z{}
			for name, last := range loadUserTelemetryTypes(db, appID, endUserID, now) {
				members = append(members, redis.Z{Score: float64(last.UnixMilli()), Member: name})
			}
			if len(members) > 0 {
				if backend.Report(client.ZAdd(ctx, userKey, members...).Err()) != nil {
					return true
				}
			}
		}
		keys = append(keys, userKey)
	}
	admitted, err := telemetryTypeScript.Run(ctx, client, keys,
		now.Add(-telemetryTypeWindow).UnixMilli(), now.UnixMilli(), eventType, maxTypes, telemetryTypeWindow.Milliseconds(), MaxUserEventTypes).Int()
	if backend.Report(err) != nil {
		return true
	}
	return admitted == 1
}
