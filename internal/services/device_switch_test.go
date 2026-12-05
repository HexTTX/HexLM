package services

import (
	"fmt"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func bizDate(year int, month time.Month, day, hour int) time.Time {
	return time.Date(year, month, day, hour, 0, 0, 0, biztime.GetBizLocation())
}

func TestFreeSwitchPeriodsFollowNaturalBoundaries(t *testing.T) {
	app := &models.App{FreeRebindQuota: 2, RebindResetCount: 1, RebindResetUnit: "month"}
	start := bizDate(2026, 10, 1, 0)
	used := &models.Entitlement{RebindFreeUsed: 2, RebindPeriodStart: &start}

	free := FreeSwitchesAt(app, used, 1, bizDate(2026, 10, 20, 9))
	require.Equal(t, 3, free.Quota, "the edition adds to the line's quota")
	require.Equal(t, 2, free.Used)
	require.Equal(t, 1, free.Left())
	require.True(t, free.PeriodStart.Equal(start))

	free = FreeSwitchesAt(app, used, 0, bizDate(2026, 11, 2, 9))
	require.Zero(t, free.Used, "codes left lapse and the count starts over")
	require.True(t, free.PeriodStart.Equal(bizDate(2026, 11, 1, 0)))

	app.RebindResetCount = 2
	free = FreeSwitchesAt(app, used, 0, bizDate(2026, 11, 20, 9))
	require.Equal(t, 2, free.Used, "a two-month period runs on")
	require.Zero(t, free.Left())

	app.RebindResetCount, app.RebindResetUnit = 1, "quarter"
	require.True(t, FreeSwitchesAt(app, &models.Entitlement{}, 0, bizDate(2026, 11, 20, 9)).PeriodStart.Equal(bizDate(2026, 10, 1, 0)))
	app.RebindResetUnit = "year"
	require.True(t, FreeSwitchesAt(app, &models.Entitlement{}, 0, bizDate(2026, 11, 20, 9)).PeriodStart.Equal(bizDate(2026, 1, 1, 0)))
}

func TestTheSwitchIntervalCountsFromTheLastFreeSwitch(t *testing.T) {
	last := bizDate(2026, 10, 3, 10)
	entitlement := &models.Entitlement{RebindLastAt: &last}
	for _, tc := range []struct {
		unit  string
		count int
		next  time.Time
	}{
		{"day", 10, bizDate(2026, 10, 13, 10)},
		{"week", 1, bizDate(2026, 10, 10, 10)},
		{"month", 1, bizDate(2026, 11, 3, 10)},
	} {
		app := &models.App{FreeRebindQuota: 1, RebindResetCount: 1, RebindResetUnit: "year", DeviceSwitchCount: tc.count, DeviceSwitchUnit: tc.unit}
		free := FreeSwitchesAt(app, entitlement, 0, last.Add(time.Hour))
		require.True(t, free.NextAt.Equal(tc.next), "%s: %s", tc.unit, free.NextAt)
		require.True(t, FreeSwitchesAt(app, entitlement, 0, tc.next).NextAt.IsZero(), "%s: free again at the mark", tc.unit)
	}
	app := &models.App{FreeRebindQuota: 1, RebindResetCount: 1, RebindResetUnit: "month", DeviceSwitchCount: 0, DeviceSwitchUnit: "day"}
	require.True(t, FreeSwitchesAt(app, entitlement, 0, last.Add(time.Minute)).NextAt.IsZero(), "0 means no interval")
}

func TestOpenChainAndSwitchDeviceLockParentAndHoldQuotaUnderConcurrency(t *testing.T) {
	db := openConcurrentIdentityTestDB(t)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&models.Device{}, &models.ReissueCredential{}, &models.Organization{}, &models.WebhookConfig{}, &models.WebhookDelivery{}))

	app := &models.App{
		AppID: "line-switch", DeviceQuota: 1, RebindStrategy: RebindStrategyFree,
		FreeRebindQuota: 1, RebindResetCount: 1, RebindResetUnit: "month",
		DeviceSwitchCount: 10, DeviceSwitchUnit: "day",
	}
	user := newOAuthIdentity(t, db, app.AppID).EndUser.EndUserID
	chains := NewDeviceChainService(db)
	now := bizDate(2026, 10, 5, 10)
	locks := recordUpdateLocks(t, db)

	// Open initial device chain at quota 1.
	_, err = chains.OpenChain(OpenChainInput{App: app, EndUserID: user, DeviceID: "pc-0", Now: now, Quota: 1})
	require.NoError(t, err)
	require.Contains(t, locks(), (models.Entitlement{}).TableName())

	// Four concurrent switches with 1 free switch + 10-day cooldown must allow only one.
	outcomes := runConcurrently(4, func(i int) error {
		_, err := chains.OpenChain(OpenChainInput{
			App: app, EndUserID: user, DeviceID: fmt.Sprintf("pc-new-%d", i),
			Now: now.Add(time.Minute), Quota: 1, Switch: &SwitchRequest{Confirmed: true},
		})
		return err
	})
	require.Equal(t, 1, outcomes[nil])
	require.Equal(t, 3, outcomes[ErrDeviceQuotaFull])

	live, err := chains.CountLiveChains(user, now.Add(2*time.Minute))
	require.NoError(t, err)
	require.EqualValues(t, 1, live)
	entitlement, err := NewEntitlementService(db).Get(app.AppID, user)
	require.NoError(t, err)
	require.Equal(t, 1, entitlement.RebindFreeUsed)
	require.NotNil(t, entitlement.RebindLastAt)

	// Enterprise OpenChain locks organizations with FOR UPDATE.
	org := &models.Organization{OrganizationID: "org-lock", AppID: app.AppID, Name: "Org", SeatCap: 1, MemberMode: models.OrgMemberShared, Status: models.OrgStatusActive, CreatedAt: now, UpdatedAt: now}
	require.NoError(t, db.Create(org).Error)
	_, err = chains.OpenChain(OpenChainInput{App: app, EndUserID: user, DeviceID: "org-pc-1", Now: now, Organization: org})
	require.NoError(t, err)
	require.Contains(t, locks(), (models.Organization{}).TableName())
}

func TestSwitchDeviceChecksRowsAffectedOnOldestRevocation(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Device{}, &models.ReissueCredential{}, &models.WebhookConfig{}, &models.WebhookDelivery{}))
	app := &models.App{
		AppID: "line-evict", DeviceQuota: 1, RebindStrategy: RebindStrategyFree,
		FreeRebindQuota: 1, RebindResetCount: 1, RebindResetUnit: "month",
	}
	user := newOAuthIdentity(t, db, app.AppID).EndUser.EndUserID
	chains := NewDeviceChainService(db)
	now := bizDate(2026, 10, 5, 10)
	first, err := chains.OpenChain(OpenChainInput{App: app, EndUserID: user, DeviceID: "pc-1", Now: now, Quota: 1})
	require.NoError(t, err)

	// Simulate another transaction revoking first.Chain.ChainID right after switchDevice selects
	// oldest with FOR UPDATE and before it executes the conditional revoke UPDATE.
	hooked := false
	hookName := "test:revoke_oldest_contended"
	require.NoError(t, db.Callback().Query().After("gorm:query").Register(hookName, func(tx *gorm.DB) {
		if hooked || tx.Statement.Table != (models.ReissueCredential{}).TableName() {
			return
		}
		if _, hasFor := tx.Statement.Clauses["FOR"]; !hasFor {
			return
		}
		hooked = true
		sub := tx.Session(&gorm.Session{NewDB: true})
		require.NoError(t, sub.Exec("UPDATE reissue_credentials SET revoked_at = ? WHERE chain_id = ?", now, first.Chain.ChainID).Error)
	}))
	t.Cleanup(func() { _ = db.Callback().Query().Remove(hookName) })

	_, err = chains.OpenChain(OpenChainInput{
		App: app, EndUserID: user, DeviceID: "pc-2", Now: now.Add(time.Minute),
		Quota: 1, Switch: &SwitchRequest{Confirmed: true},
	})
	require.ErrorIs(t, err, ErrDeviceQuotaFull, "failing to revoke a contended chain must fail cleanly and roll back the charge")
	entitlement, err := NewEntitlementService(db).Get(app.AppID, user)
	require.NoError(t, err)
	require.Zero(t, entitlement.RebindFreeUsed, "rolled-back switch must not consume a free switch")
}
