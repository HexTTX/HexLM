package services

import (
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func TestManualHoldIsIdempotentAndReleasable(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := NewEnforcementService(db)
	user := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID

	active, err := service.ActiveHold("line-1", user)
	require.NoError(t, err)
	require.Nil(t, active)

	hold, err := service.Hold("line-1", user, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, models.EnforceHold, hold.Action)
	require.Equal(t, models.EnforceTagManualHold, hold.TriggeredByTag)
	require.Equal(t, models.EnforceStatusActive, hold.Status)
	require.Equal(t, user, *hold.EndUserID)

	again, err := service.Hold("line-1", user, daysAfter(identityTestNow, 1))
	require.NoError(t, err)
	require.Equal(t, hold.RecordID, again.RecordID, "holding twice keeps one hold")
	active, err = service.ActiveHold("line-1", user)
	require.NoError(t, err)
	require.Equal(t, hold.RecordID, active.RecordID)

	released := daysAfter(identityTestNow, 2)
	require.NoError(t, service.Release("line-1", user, released))
	require.ErrorIs(t, service.Release("line-1", user, released), ErrNoActiveHold)
	active, err = service.ActiveHold("line-1", user)
	require.NoError(t, err)
	require.Nil(t, active)
	var stored models.EnforcementRecord
	require.NoError(t, db.Where("record_id = ?", hold.RecordID).Take(&stored).Error)
	require.Equal(t, models.EnforceStatusReleased, stored.Status)
	requireSameTime(t, released, stored.ReleasedAt)

	next, err := service.Hold("line-1", user, daysAfter(identityTestNow, 3))
	require.NoError(t, err)
	require.NotEqual(t, hold.RecordID, next.RecordID, "a released hold is history; a new hold is a new record")
}

func TestManualHoldNeedsAnIdentityOfTheLine(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := NewEnforcementService(db)
	user := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID

	_, err := service.Hold("line-2", user, identityTestNow)
	require.ErrorIs(t, err, ErrEndUserNotFound)
	_, err = service.Hold("line-1", "nobody", identityTestNow)
	require.ErrorIs(t, err, ErrEndUserNotFound)
	require.ErrorIs(t, service.Release("line-2", user, identityTestNow), ErrNoActiveHold)
}
