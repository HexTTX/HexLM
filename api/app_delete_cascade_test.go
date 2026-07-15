package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type appForceDeleteTestEnv struct {
	app *models.App
	db  *gorm.DB
}

func setupAppForceDeleteTestEnv(t *testing.T) *appForceDeleteTestEnv {
	t.Helper()

	gin.SetMode(gin.TestMode)

	oldDB := core.DB
	oldConfig := config.ConfigData
	oldSecret := kit.SecretKey
	oldInstalled := core.IsRuntimeInstalled()

	t.Cleanup(func() {
		if core.DB != nil {
			if sqlDB, err := core.DB.DB(); err == nil {
				require.NoError(t, sqlDB.Close())
			}
		}
		core.DB = oldDB
		config.ConfigData = oldConfig
		kit.SecretKey = oldSecret
		core.SetRuntimeInstalled(oldInstalled)
	})

	config.ConfigData = config.DefaultConfig()
	config.ConfigData.JWT.Secret = "0123456789abcdef0123456789abcdef"
	kit.SecretKey = []byte(config.ConfigData.JWT.Secret)
	core.SetRuntimeInstalled(true)
	require.NoError(t, kit.InitLogger("", "error", false))

	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{},
		&models.ShopLink{},
		&models.LicenseUser{},
		&models.UserStorage{},
		&models.AppVersion{},
		&models.Session{},
		&models.Card{},
		&models.Product{},
		&models.Order{},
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
	core.DB = db

	app := &models.App{
		AppID:          "app-force-delete",
		UserID:         "admin-force",
		Name:           "Force Delete App",
		Status:         "active",
		EncryptionMode: "stone",
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(app).Error)
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "force-user", AppID: app.AppID, Username: "force", PasswordHash: "hash", Status: models.UserStatusActive}).Error)
	require.NoError(t, db.Create(&models.Card{CardID: "force-card", AppID: app.AppID, Code: "FORCE-CARD", Type: "month", Status: models.CardStatusUnused}).Error)
	require.NoError(t, db.Create(&models.Order{OrderID: "force-order", AppID: app.AppID, OrderNo: "FORCE-ORDER", UserID: "force-user", Username: "force", Status: models.OrderStatusPaid}).Error)

	return &appForceDeleteTestEnv{app: app, db: db}
}

func invokeDeleteAppRequest(t *testing.T, appID string, force bool, body any) *httptest.ResponseRecorder {
	t.Helper()

	path := "/api/v1/apps/" + appID
	if force {
		path += "?force=true"
	}

	var reqBody []byte
	if body != nil {
		reqBody, _ = json.Marshal(body)
	}

	req := httptest.NewRequest(http.MethodDelete, path, bytes.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = gin.Params{{Key: "id", Value: appID}}
	c.Set("user_id", "admin-force")

	DeleteApp(c)
	return w
}

func TestDeleteAppCascadesLinkedRecordsWhenBlockersExist(t *testing.T) {
	env := setupAppForceDeleteTestEnv(t)

	resp := invokeDeleteAppRequest(t, "app-force-delete", false, nil)
	require.Equal(t, http.StatusOK, resp.Code)

	var body map[string]any
	require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &body))
	require.Equal(t, "已删除", body["message"])

	for name, model := range map[string]any{
		"apps":          &models.App{},
		"license_users": &models.LicenseUser{},
		"cards":         &models.Card{},
		"orders":        &models.Order{},
	} {
		var count int64
		require.NoError(t, env.db.Model(model).Where("app_id = ?", env.app.AppID).Count(&count).Error, name)
		require.Equal(t, int64(0), count, name)
	}
}
