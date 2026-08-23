/******************************************************************************
 *  File: internal/services/shop_announcement_service_test.go
 *  Description: Unit tests for shop_announcement_service module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-20
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package services

import (
	"strings"
	"testing"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupShopAnnouncementServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.ShopAnnouncement{}))
	return db
}

func TestShopAnnouncementSaveIsUpsertPerApp(t *testing.T) {
	db := setupShopAnnouncementServiceTestDB(t)
	service := NewShopAnnouncementService(db)

	first, err := service.SaveShopAnnouncement(models.ShopAnnouncement{
		AppID:   "app-1",
		Enabled: true,
		Content: "首次内容",
	})
	require.NoError(t, err)
	require.True(t, first.Enabled)
	require.Equal(t, "<p>首次内容</p>", first.Content)

	second, err := service.SaveShopAnnouncement(models.ShopAnnouncement{
		AppID:   "app-1",
		Enabled: true,
		Content: "覆盖后的内容",
	})
	require.NoError(t, err)
	require.Equal(t, "<p>覆盖后的内容</p>", second.Content)

	var count int64
	require.NoError(t, db.Model(&models.ShopAnnouncement{}).Where("app_id = ?", "app-1").Count(&count).Error)
	require.Equal(t, int64(1), count, "每个应用只保留一行配置")

	other, err := service.SaveShopAnnouncement(models.ShopAnnouncement{
		AppID:   "app-2",
		Enabled: true,
		Content: "另一个应用",
	})
	require.NoError(t, err)
	require.Equal(t, "app-2", other.AppID)
	require.NoError(t, db.Model(&models.ShopAnnouncement{}).Count(&count).Error)
	require.Equal(t, int64(2), count)
}

func TestShopAnnouncementGetMissingReturnsZeroConfig(t *testing.T) {
	db := setupShopAnnouncementServiceTestDB(t)
	service := NewShopAnnouncementService(db)

	config, err := service.GetShopAnnouncement("app-none")
	require.NoError(t, err)
	require.Equal(t, "app-none", config.AppID)
	require.False(t, config.Enabled)
	require.Empty(t, config.Content)
}

func TestShopAnnouncementEnabledRequiresContentOrContact(t *testing.T) {
	db := setupShopAnnouncementServiceTestDB(t)
	service := NewShopAnnouncementService(db)

	// 启用但正文与客服皆空 → 拒绝
	_, err := service.SaveShopAnnouncement(models.ShopAnnouncement{AppID: "app-1", Enabled: true})
	require.ErrorIs(t, err, ErrShopAnnouncementInvalidConfig)

	// 启用 + 客服开启但值为空 → 拒绝
	_, err = service.SaveShopAnnouncement(models.ShopAnnouncement{AppID: "app-1", Enabled: true, ContactEnabled: true, ContactMode: models.ShopAnnouncementContactModeLink})
	require.ErrorIs(t, err, ErrShopAnnouncementInvalidConfig)

	// 仅正文
	_, err = service.SaveShopAnnouncement(models.ShopAnnouncement{AppID: "app-1", Enabled: true, Content: "仅正文"})
	require.NoError(t, err)

	// 仅客服（正文为空）
	_, err = service.SaveShopAnnouncement(models.ShopAnnouncement{
		AppID:          "app-2",
		Enabled:        true,
		ContactEnabled: true,
		ContactMode:    models.ShopAnnouncementContactModeLink,
		ContactValue:   "https://example.com/support",
	})
	require.NoError(t, err)

	// 两者都有
	_, err = service.SaveShopAnnouncement(models.ShopAnnouncement{
		AppID:          "app-3",
		Enabled:        true,
		Content:        "正文",
		ContactEnabled: true,
		ContactMode:    models.ShopAnnouncementContactModeLink,
		ContactValue:   "https://example.com/support",
	})
	require.NoError(t, err)

	// 停用时允许空草稿保存
	stopped, err := service.SaveShopAnnouncement(models.ShopAnnouncement{AppID: "app-4", Enabled: false})
	require.NoError(t, err)
	require.False(t, stopped.Enabled)
}

func TestShopAnnouncementContactModeValidation(t *testing.T) {
	db := setupShopAnnouncementServiceTestDB(t)
	service := NewShopAnnouncementService(db)

	cases := []struct {
		name  string
		mode  string
		value string
		valid bool
	}{
		{"link https", models.ShopAnnouncementContactModeLink, "https://example.com/support", true},
		{"link http", models.ShopAnnouncementContactModeLink, "http://example.com/support", true},
		{"link javascript scheme", models.ShopAnnouncementContactModeLink, "javascript:alert(1)", false},
		{"link data scheme", models.ShopAnnouncementContactModeLink, "data:text/html;base64,xxx", false},
		{"link relative path", models.ShopAnnouncementContactModeLink, "/support", false},
		{"direct https image", models.ShopAnnouncementContactModeDirect, "https://cdn.example.com/qr.png", true},
		{"direct ftp", models.ShopAnnouncementContactModeDirect, "ftp://example.com/qr.png", false},
		{"upload system path", models.ShopAnnouncementContactModeUpload, ShopAnnouncementAssetURLPrefix + "app-1/qr_1700000000_0123456789abcdef0123456789abcdef.png", true},
		{"upload other app", models.ShopAnnouncementContactModeUpload, ShopAnnouncementAssetURLPrefix + "app-2/qr_1700000000_0123456789abcdef0123456789abcdef.png", false},
		{"upload traversal", models.ShopAnnouncementContactModeUpload, ShopAnnouncementAssetURLPrefix + "app-1/../app-2/qr_1700000000_0123456789abcdef0123456789abcdef.png", false},
		{"upload query suffix", models.ShopAnnouncementContactModeUpload, ShopAnnouncementAssetURLPrefix + "app-1/qr_1700000000_0123456789abcdef0123456789abcdef.png?x=1", false},
		{"upload client filename", models.ShopAnnouncementContactModeUpload, ShopAnnouncementAssetURLPrefix + "app-1/qr_test.png", false},
		{"upload external url", models.ShopAnnouncementContactModeUpload, "https://evil.example.com/qr.png", false},
		{"upload relative other path", models.ShopAnnouncementContactModeUpload, "/uploads/other/qr.png", false},
		{"unknown mode", "sms", "123456", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			appID := "app-" + tc.name
			if strings.HasPrefix(tc.name, "upload") {
				appID = "app-1"
			}
			_, err := service.SaveShopAnnouncement(models.ShopAnnouncement{
				AppID:          appID,
				Enabled:        true,
				ContactEnabled: true,
				ContactMode:    tc.mode,
				ContactValue:   tc.value,
			})
			if tc.valid {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, ErrShopAnnouncementInvalidConfig)
			}
		})
	}
}

func TestShopAnnouncementNormalization(t *testing.T) {
	db := setupShopAnnouncementServiceTestDB(t)
	service := NewShopAnnouncementService(db)

	saved, err := service.SaveShopAnnouncement(models.ShopAnnouncement{
		AppID:        "app-1",
		Enabled:      false,
		Title:        "  标题  ",
		Content:      "  正文  ",
		ContactMode:  "",
		ContactLabel: "  ",
	})
	require.NoError(t, err)
	require.Equal(t, "标题", saved.Title)
	require.Equal(t, "<p>正文</p>", saved.Content)
	require.Equal(t, models.ShopAnnouncementContactModeLink, saved.ContactMode, "缺省模式为 link")
	require.Equal(t, "联系客服", saved.ContactLabel, "空标签回退默认文案")

	reloaded, err := service.GetShopAnnouncement("app-1")
	require.NoError(t, err)
	require.Equal(t, saved.ContactLabel, reloaded.ContactLabel)
	require.Equal(t, saved.ContactMode, reloaded.ContactMode)
}

func TestShopAnnouncementRejectsOversizedContent(t *testing.T) {
	db := setupShopAnnouncementServiceTestDB(t)
	service := NewShopAnnouncementService(db)

	tooLong := make([]byte, shopAnnouncementMaxContentLen+1)
	for i := range tooLong {
		tooLong[i] = 'a'
	}

	_, err := service.SaveShopAnnouncement(models.ShopAnnouncement{AppID: "app-1", Enabled: true, Content: string(tooLong)})
	require.ErrorIs(t, err, ErrShopAnnouncementInvalidConfig)

	richContent := strings.Repeat(`<a href="https://example.com">x</a>`, 700)
	_, err = service.SaveShopAnnouncement(models.ShopAnnouncement{AppID: "app-rich", Enabled: true, Content: richContent})
	require.ErrorIs(t, err, ErrShopAnnouncementInvalidConfig)
}

func TestShopAnnouncementEmptyAppIDRejected(t *testing.T) {
	db := setupShopAnnouncementServiceTestDB(t)
	service := NewShopAnnouncementService(db)

	_, err := service.SaveShopAnnouncement(models.ShopAnnouncement{AppID: " ", Enabled: true, Content: "x"})
	require.ErrorIs(t, err, ErrShopAnnouncementInvalidConfig)

	_, err = service.GetShopAnnouncement("")
	require.ErrorIs(t, err, ErrShopAnnouncementInvalidConfig)
}
