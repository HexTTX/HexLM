package services

import (
	"testing"
	"time"

	"hexmlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAdminAppServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{},
		&models.LicenseUser{},
		&models.Session{},
		&models.Card{},
		&models.Order{},
		&models.UserStorage{},
		&models.AppVersion{},
		&models.Product{},
		&models.CloudConfig{},
		&models.Announcement{},
		&models.AnnouncementTask{},
		&models.IPBlacklist{},
		&models.UserBlacklist{},
		&models.DeviceBlacklist{},
		&models.Coupon{},
		&models.UserCoupon{},
		&models.InviteCode{},
		&models.InviteRecord{},
		&models.Device{},
		&models.UserSecurityQuestion{},
		&models.SecurityQuestionLog{},
		&models.Notification{},
		&models.EmailLog{},
		&models.SMSLog{},
		&models.CloudPushReceipt{},
		&models.ErrorCodeMapping{},
		&models.AgentAuditRecord{},
		&models.SupplyOrder{},
		&models.Refund{},
		&models.Statistics{},
		&models.LoginLog{},
		&models.ScriptErrorLog{},
		&models.RegisterLog{},
		&models.AuthQueryLog{},
		&models.TrialRecord{},
		&models.ChangePasswordLog{},
		&models.ForgetPasswordLog{},
		&models.RechargeLog{},
		&models.TransferLog{},
		&models.BalanceLog{},
		&models.OrderAuditLog{},
		&models.VerificationCode{},
		&models.OperationLog{},
	))
	return db
}

func TestAdminAppServiceCreateAndRead(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	service := NewAdminAppService(db)
	app := &models.App{
		AppID:           "admin-app-create",
		UserID:          "admin-create",
		Name:            "Create App",
		Status:          "active",
		MarketEnabled:   true,
		EncryptionMode:  "plain",
		LoginMode:       "account",
		BillingMode:     "time",
		SecretKey:       "",
		ObfuscationKey:  "",
		MLKEMPrivateKey: "",
		EdPrivateKey:    "",
	}

	require.NoError(t, service.CreateApp(app))

	reloaded, err := service.GetAppByID("admin-app-create")
	require.NoError(t, err)
	require.Equal(t, "Create App", reloaded.Name)

	owned, err := service.GetAppForUser("admin-app-create", "admin-create")
	require.NoError(t, err)
	require.Equal(t, "admin-create", owned.UserID)

	exists, err := service.AppExists("admin-app-create")
	require.NoError(t, err)
	require.True(t, exists)
}

func TestAdminAppServiceListAndStats(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	service := NewAdminAppService(db)
	now := time.Now()
	require.NoError(t, db.Create(&[]models.App{
		{AppID: "app-stats-1", UserID: "admin-stats", Name: "Stats 1", Status: "active", CreatedAt: now.Add(-time.Hour)},
		{AppID: "app-stats-2", UserID: "admin-stats", Name: "Stats 2", Status: "active", CreatedAt: now},
		{AppID: "app-other", UserID: "other-admin", Name: "Other", Status: "active", CreatedAt: now},
	}).Error)
	require.NoError(t, db.Create(&[]models.LicenseUser{
		{UserID: "license-user-1", AppID: "app-stats-1", Username: "one", PasswordHash: "hash", Status: models.UserStatusActive},
		{UserID: "license-user-2", AppID: "app-stats-1", Username: "two", PasswordHash: "hash", Status: models.UserStatusActive},
	}).Error)
	require.NoError(t, db.Create(&models.Session{
		SessionID:       "session-online",
		AppID:           "app-stats-1",
		UserID:          "license-user-1",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now,
	}).Error)

	apps, err := service.ListAppsForUser("admin-stats")
	require.NoError(t, err)
	require.Len(t, apps, 2)
	require.Equal(t, "app-stats-2", apps[0].AppID)

	stats, err := service.GetAppStats([]string{"app-stats-1", "app-stats-2"}, now.Add(-time.Minute))
	require.NoError(t, err)
	require.Len(t, stats, 1)
	require.Equal(t, int64(2), stats[0].UserCount)
	require.Equal(t, int64(1), stats[0].OnlineCount)

	online, err := service.GetOnlineCount("app-stats-1", 60)
	require.NoError(t, err)
	require.Equal(t, int64(1), online)
}

func TestAdminAppServiceUpdateSaveAndStatus(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	service := NewAdminAppService(db)
	require.NoError(t, db.Create(&models.App{
		AppID:  "app-update",
		UserID: "admin-update",
		Name:   "Before",
		Status: "active",
	}).Error)

	app, err := service.GetAppForUser("app-update", "admin-update")
	require.NoError(t, err)
	require.NoError(t, service.UpdateApp(app, map[string]interface{}{"name": "After"}))

	reloaded, err := service.GetAppForUser("app-update", "admin-update")
	require.NoError(t, err)
	require.Equal(t, "After", reloaded.Name)

	reloaded.SecretKey = "new-secret"
	require.NoError(t, service.SaveApp(reloaded))

	rows, err := service.UpdateAppStatus("app-update", "admin-update", "inactive")
	require.NoError(t, err)
	require.Equal(t, int64(1), rows)

	reloaded, err = service.GetAppForUser("app-update", "admin-update")
	require.NoError(t, err)
	require.Equal(t, "inactive", reloaded.Status)
}

func TestAdminAppServiceDeleteBlockersAndCascade(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	service := NewAdminAppService(db)
	require.NoError(t, db.Create(&models.App{AppID: "app-delete", UserID: "admin-delete", Name: "Delete", Status: "active"}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "delete-user", AppID: "app-delete", Username: "delete", PasswordHash: "hash", Status: models.UserStatusActive}).Error)

	blockers, err := service.CountDeleteBlockers("app-delete")
	require.NoError(t, err)
	require.Equal(t, int64(1), blockers.UserCount)

	require.NoError(t, db.Where("app_id = ?", "app-delete").Delete(&models.LicenseUser{}).Error)
	require.NoError(t, db.Create(&models.UserStorage{ID: "storage-delete", AppID: "app-delete", LicenseUserID: "delete-user", Key: "file", Value: "content"}).Error)
	require.NoError(t, db.Create(&models.OperationLog{LogID: "operation-delete", AppID: "app-delete", UserID: "admin-delete", Module: "app", Action: "delete", Success: true}).Error)

	app, err := service.GetAppForUser("app-delete", "admin-delete")
	require.NoError(t, err)
	require.NoError(t, service.DeleteAppCascade(app))

	_, err = service.GetAppForUser("app-delete", "admin-delete")
	require.Error(t, err)

	var storageCount int64
	require.NoError(t, db.Model(&models.UserStorage{}).Where("app_id = ?", "app-delete").Count(&storageCount).Error)
	require.Equal(t, int64(0), storageCount)

	var logCount int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("app_id = ?", "app-delete").Count(&logCount).Error)
	require.Equal(t, int64(0), logCount)
}

func TestAdminAppServiceCreateOperationLog(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	service := NewAdminAppService(db)

	require.NoError(t, service.CreateOperationLog(&models.OperationLog{
		LogID:   "operation-create",
		AppID:   "app-log",
		UserID:  "admin-log",
		Module:  "app",
		Action:  "get_secrets",
		Detail:  "获取应用密钥",
		Success: true,
	}))

	var log models.OperationLog
	require.NoError(t, db.Where("log_id = ?", "operation-create").First(&log).Error)
	require.Equal(t, "get_secrets", log.Action)
}
