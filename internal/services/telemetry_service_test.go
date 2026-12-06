package services

import (
	"fmt"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestTelemetryPerUserEventTypeQuotaIsolatesLineBudget(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := NewTelemetryService(db)
	appID := "line-telemetry-quota"
	now := identityTestNow

	telemetryTypes.mu.Lock()
	delete(telemetryTypes.lines, appID)
	for k := range telemetryTypes.users {
		delete(telemetryTypes.users, k)
	}
	telemetryTypes.mu.Unlock()

	// Malicious user attempts to register 30 distinct event types; only MaxUserEventTypes (20) succeed.
	spam := make([]TelemetryInput, 0, 30)
	for i := range 30 {
		spam = append(spam, TelemetryInput{EventType: fmt.Sprintf("spam_%02d", i)})
	}
	accepted := service.Ingest(appID, "attacker", spam, now)
	require.Equal(t, MaxUserEventTypes, accepted)

	// A legitimate second user can still register new event types on the same line.
	legit := []TelemetryInput{{EventType: "app_open"}, {EventType: "doc_export"}}
	require.Equal(t, 2, service.Ingest(appID, "legit-user", legit, now))

	// The first user can still emit already-established line event types without consuming new slots.
	require.Equal(t, 2, service.Ingest(appID, "attacker", []TelemetryInput{
		{EventType: "spam_00"},
		{EventType: "app_open"},
		{EventType: "spam_new_blocked"},
	}, now))

	// Simulating a restart by clearing in-memory sets reloads per-user types from DB and keeps blocking.
	telemetryTypes.mu.Lock()
	delete(telemetryTypes.lines, appID)
	delete(telemetryTypes.users, appID+"\x00attacker")
	telemetryTypes.mu.Unlock()

	require.Equal(t, 0, service.Ingest(appID, "attacker", []TelemetryInput{{EventType: "after_restart_spam"}}, now))
	require.Equal(t, 1, service.Ingest(appID, "legit-user", []TelemetryInput{{EventType: "after_restart_legit"}}, now))

	var rows int64
	require.NoError(t, db.Model(&models.TelemetryEvent{}).Where("app_id = ?", appID).Count(&rows).Error)
	require.EqualValues(t, MaxUserEventTypes+2+2+1, rows)
}

func TestTelemetryPerUserQuotaIsEnforcedInRedis(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	backend := kit.NewSharedBackend(kit.SharedOptions{Client: client, Shape: "multi"})
	t.Cleanup(backend.Close)
	now := time.Now()

	for i := range MaxUserEventTypes {
		require.True(t, admitSharedTelemetryTypeForUser(backend, client, nil, "line-redis", "attacker", fmt.Sprintf("t_%02d", i), 200, now))
	}
	require.False(t, admitSharedTelemetryTypeForUser(backend, client, nil, "line-redis", "attacker", "t_overflow", 200, now))
	require.True(t, admitSharedTelemetryTypeForUser(backend, client, nil, "line-redis", "bob", "bob_event", 200, now))
	// Attacker may still send an event type already active on the line.
	require.True(t, admitSharedTelemetryTypeForUser(backend, client, nil, "line-redis", "attacker", "bob_event", 200, now))
}
