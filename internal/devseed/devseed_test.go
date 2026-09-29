package devseed

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/kittest"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestMain(m *testing.M) {
	_ = kit.InitLogger("", "error", false)
	kittest.InstallServerSecrets()
	os.Exit(m.Run())
}

// openInstalledDB builds the full schema the way a new install does and adds its administrator.
func openInstalledDB(t *testing.T, withOwner bool) *gorm.DB {
	t.Helper()
	dsn := filepath.Join(t.TempDir(), "seed.db") + "?_pragma=busy_timeout=10000"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	require.NoError(t, core.InitializeDatabaseSchema(db, "sqlite"))
	if withOwner {
		require.NoError(t, db.Create(&models.User{Username: "owner", PasswordHash: "hash", Email: "owner@example.com", Role: models.UserRoleSuperAdmin}).Error)
	}
	return db
}

func TestRunSeedsEveryDemoState(t *testing.T) {
	db := openInstalledDB(t, true)
	now := time.Date(2026, 9, 29, 10, 0, 0, 0, time.UTC)

	summary, err := Run(context.Background(), db, Options{AgentPassword: "Agent@2026", Now: now})
	require.NoError(t, err)
	require.Equal(t, "owner", summary.Owner)
	require.Equal(t, 2, summary.Lines)
	require.Equal(t, 7, summary.Products)
	require.Equal(t, 4, summary.Versions)
	require.Equal(t, 18, summary.Identities)
	require.False(t, summary.AgentPasswordGenerated)

	var lines []models.App
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Order("sort_order").Find(&lines).Error)
	require.Len(t, lines, 2)
	timeLine, coinLine := lines[0], lines[1]
	require.Equal(t, models.BillingModeTime, timeLine.BillingMode)
	require.Equal(t, models.OAuthSignupFull, timeLine.OAuthSignup)
	require.Equal(t, models.BillingModePoints, coinLine.BillingMode)
	require.Equal(t, models.OAuthSignupBindOnly, coinLine.OAuthSignup)

	entitlementOf := func(appID, userName string) models.Entitlement {
		t.Helper()
		var credential models.Credential
		require.NoError(t, db.Where("app_id = ? AND user_name = ?", appID, userName).First(&credential).Error, userName)
		var entitlement models.Entitlement
		require.NoError(t, db.Where("end_user_id = ?", credential.EndUserID).First(&entitlement).Error, userName)
		return entitlement
	}
	require.True(t, entitlementOf(timeLine.AppID, "lin_xiao").ExpiresAt.After(now), "active month")
	require.Equal(t, models.TimeTierLife, entitlementOf(timeLine.AppID, "wang_lei").ActiveTier, "permanent")
	require.True(t, entitlementOf(timeLine.AppID, "chen_yu").ExpiresAt.Before(now), "expired")
	expiring := entitlementOf(timeLine.AppID, "zhao_qing").ExpiresAt
	require.True(t, expiring.After(now) && expiring.Before(now.Add(2*day)), "expires within two days")
	paused := entitlementOf(timeLine.AppID, "sun_hao").FreezeUntil
	require.NotNil(t, paused)
	require.True(t, paused.After(now), "time paused")
	require.Zero(t, entitlementOf(coinLine.AppID, "he_jia").CoinBalance, "coins used up")
	require.EqualValues(t, 1024-50, entitlementOf(coinLine.AppID, "fang_yi").CoinBalance)

	var liveVersions, revokedVersions int64
	require.NoError(t, db.Model(&models.Version{}).Where("app_id = ? AND status = ?", timeLine.AppID, models.VersionStatusActive).Count(&liveVersions).Error)
	require.NoError(t, db.Model(&models.Version{}).Where("app_id = ? AND status = ?", timeLine.AppID, models.VersionStatusRevoked).Count(&revokedVersions).Error)
	require.EqualValues(t, 2, liveVersions)
	require.EqualValues(t, 1, revokedVersions)

	var held int64
	require.NoError(t, db.Model(&models.EnforcementRecord{}).Where("app_id = ?", timeLine.AppID).Count(&held).Error)
	require.EqualValues(t, 1, held)

	var revoked, expired int64
	require.NoError(t, db.Model(&models.RedeemCode{}).Where("revoked_at IS NOT NULL").Count(&revoked).Error)
	require.NoError(t, db.Model(&models.RedeemCode{}).Where("redeemed_at IS NULL AND revoked_at IS NULL AND expires_at <= ?", now).Count(&expired).Error)
	require.EqualValues(t, 1, revoked)
	require.EqualValues(t, 1, expired)

	var agent models.Agent
	require.NoError(t, db.Where("username = ?", DemoAgentUsername).First(&agent).Error)
	require.Equal(t, models.StringArray{timeLine.AppID}, agent.AuthorizedApps)
	var supplyOrders []models.SupplyOrder
	require.NoError(t, db.Where("agent_id = ?", agent.AgentID).Order("created_at").Find(&supplyOrders).Error)
	require.Len(t, supplyOrders, 2)
	var wholesaleCards int64
	require.NoError(t, db.Model(&models.RedeemCode{}).
		Where("purchase_id IN (?)", db.Model(&models.Order{}).Select("order_id").Where("source = ?", models.OrderSourceWholesale)).
		Count(&wholesaleCards).Error)
	require.EqualValues(t, 5, wholesaleCards)

	var shopOrders int64
	require.NoError(t, db.Model(&models.Order{}).Where("source = ?", "shop").Count(&shopOrders).Error)
	require.EqualValues(t, summary.ShopOrders, shopOrders)
}

func TestRunRefusesADatabaseThatAlreadyHasLines(t *testing.T) {
	db := openInstalledDB(t, true)
	_, err := Run(context.Background(), db, Options{AgentPassword: "Agent@2026"})
	require.NoError(t, err)

	_, err = Run(context.Background(), db, Options{AgentPassword: "Agent@2026"})
	require.ErrorIs(t, err, ErrLinesExist)
}

func TestRunNeedsAnAdministrator(t *testing.T) {
	db := openInstalledDB(t, false)
	_, err := Run(context.Background(), db, Options{})
	require.ErrorIs(t, err, ErrNoOwner)

	var lines int64
	require.NoError(t, db.Model(&models.App{}).Count(&lines).Error)
	require.Zero(t, lines)
}

func TestRunGeneratesAnAgentPasswordWhenNoneIsGiven(t *testing.T) {
	db := openInstalledDB(t, true)
	summary, err := Run(context.Background(), db, Options{})
	require.NoError(t, err)
	require.True(t, summary.AgentPasswordGenerated)
}
