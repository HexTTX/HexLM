/******************************************************************************
 *  File: api/shop_announcement_test.go
 *  Description: Unit tests for shop_announcement module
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

package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"hexlm/database/core"
	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupShopAnnouncementAPITest(t *testing.T) *gorm.DB {
	t.Helper()
	gin.SetMode(gin.TestMode)

	oldDB := core.DB
	t.Cleanup(func() {
		if core.DB != nil {
			if sqlDB, err := core.DB.DB(); err == nil {
				_ = sqlDB.Close()
			}
		}
		core.DB = oldDB
	})

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{},
		&models.ShopLink{},
		&models.ShopAnnouncement{},
		&models.OperationLog{},
	))
	core.DB = db
	return db
}

func shopAnnouncementAdminRouter(userID string) *gin.Engine {
	router := gin.New()
	router.Use(func(c *gin.Context) {
		if userID != "" {
			c.Set("user_id", userID)
		}
		c.Next()
	})
	router.GET("/api/v1/apps/:id/shop-announcement", GetAppShopAnnouncement)
	router.PUT("/api/v1/apps/:id/shop-announcement", UpdateAppShopAnnouncement)
	return router
}

func TestShopAnnouncementAdminSaveAndAudit(t *testing.T) {
	db := setupShopAnnouncementAPITest(t)
	require.NoError(t, db.Create(&models.App{AppID: "shop-ann-app", UserID: "ann-owner", Name: "Ann", Status: "active"}).Error)

	router := shopAnnouncementAdminRouter("ann-owner")

	resp := performJSONRequest(t, router, http.MethodPut, "/api/v1/apps/shop-ann-app/shop-announcement", map[string]any{
		"enabled":         true,
		"title":           "  店铺公告  ",
		"content":         "维护通知：今晚 22:00 - 23:00",
		"contact_enabled": true,
		"contact_mode":    "link",
		"contact_label":   "",
		"contact_value":   "https://example.com/support",
	}, nil)
	require.Equal(t, http.StatusOK, resp.Code)

	body := decodeJSONBody(t, resp)
	require.Equal(t, true, body["enabled"])
	require.Equal(t, "店铺公告", body["title"])
	require.Equal(t, "联系客服", body["contact_label"], "空标签保存后回退默认文案")

	// 覆盖写：同一 app 第二次保存替换旧值
	resp = performJSONRequest(t, router, http.MethodPut, "/api/v1/apps/shop-ann-app/shop-announcement", map[string]any{
		"enabled":         true,
		"content":         "新内容",
		"contact_enabled": false,
		"contact_mode":    "link",
		"contact_label":   "联系客服",
		"contact_value":   "",
	}, nil)
	require.Equal(t, http.StatusOK, resp.Code)
	body = decodeJSONBody(t, resp)
	require.Equal(t, "<p>新内容</p>", body["content"])
	require.Equal(t, false, body["contact_enabled"])

	var count int64
	require.NoError(t, db.Model(&models.ShopAnnouncement{}).Where("app_id = ?", "shop-ann-app").Count(&count).Error)
	require.Equal(t, int64(1), count, "覆盖写后仍只有一行")

	// 写操作产生 operation_logs
	var logs []models.OperationLog
	require.NoError(t, db.Where("app_id = ? AND module = ?", "shop-ann-app", "shop_announcement").Find(&logs).Error)
	require.Len(t, logs, 2, "两次保存各产生一条审计日志")

	// GET 读回
	resp = performJSONRequest(t, router, http.MethodGet, "/api/v1/apps/shop-ann-app/shop-announcement", nil, nil)
	require.Equal(t, http.StatusOK, resp.Code)
	body = decodeJSONBody(t, resp)
	require.Equal(t, "<p>新内容</p>", body["content"])
}

func TestShopAnnouncementAdminGetMissingReturnsZeroConfig(t *testing.T) {
	db := setupShopAnnouncementAPITest(t)
	require.NoError(t, db.Create(&models.App{AppID: "shop-ann-empty", UserID: "ann-owner", Name: "Empty", Status: "active"}).Error)

	router := shopAnnouncementAdminRouter("ann-owner")
	resp := performJSONRequest(t, router, http.MethodGet, "/api/v1/apps/shop-ann-empty/shop-announcement", nil, nil)
	require.Equal(t, http.StatusOK, resp.Code)

	body := decodeJSONBody(t, resp)
	require.Equal(t, "shop-ann-empty", body["app_id"])
	require.Equal(t, false, body["enabled"])
}

func TestShopAnnouncementAdminRejectsInvalidConfig(t *testing.T) {
	db := setupShopAnnouncementAPITest(t)
	require.NoError(t, db.Create(&models.App{AppID: "shop-ann-invalid", UserID: "ann-owner", Name: "Invalid", Status: "active"}).Error)

	router := shopAnnouncementAdminRouter("ann-owner")

	// 启用但正文与客服皆空
	resp := performJSONRequest(t, router, http.MethodPut, "/api/v1/apps/shop-ann-invalid/shop-announcement", map[string]any{
		"enabled": true,
	}, nil)
	require.Equal(t, http.StatusBadRequest, resp.Code)

	// 非法 scheme
	resp = performJSONRequest(t, router, http.MethodPut, "/api/v1/apps/shop-ann-invalid/shop-announcement", map[string]any{
		"enabled":         true,
		"content":         "正文",
		"contact_enabled": true,
		"contact_mode":    "link",
		"contact_value":   "javascript:alert(1)",
	}, nil)
	require.Equal(t, http.StatusBadRequest, resp.Code)

	// 未落库
	var count int64
	require.NoError(t, db.Model(&models.ShopAnnouncement{}).Where("app_id = ?", "shop-ann-invalid").Count(&count).Error)
	require.Equal(t, int64(0), count)
}

func TestShopAnnouncementAdminOwnershipEnforced(t *testing.T) {
	db := setupShopAnnouncementAPITest(t)
	require.NoError(t, db.Create(&models.App{AppID: "shop-ann-other", UserID: "someone-else", Name: "Other", Status: "active"}).Error)

	router := shopAnnouncementAdminRouter("ann-owner")
	resp := performJSONRequest(t, router, http.MethodPut, "/api/v1/apps/shop-ann-other/shop-announcement", map[string]any{
		"enabled": true,
		"content": "越权内容",
	}, nil)
	require.Equal(t, http.StatusForbidden, resp.Code)

	resp = performJSONRequest(t, router, http.MethodGet, "/api/v1/apps/shop-ann-other/shop-announcement", nil, nil)
	require.Equal(t, http.StatusForbidden, resp.Code)
}

func setupShopAnnouncementPublicEnv(t *testing.T) *gorm.DB {
	t.Helper()
	db := setupShopAnnouncementAPITest(t)
	require.NoError(t, db.Create(&models.App{
		AppID:         "shop-ann-public",
		UserID:        "ann-owner",
		Name:          "Public",
		Status:        "active",
		MarketEnabled: true,
	}).Error)
	require.NoError(t, db.Create(&models.ShopLink{
		AppID: "shop-ann-public", OwnerType: models.ShopLinkOwnerAdmin, OwnerID: "ann-owner", Sequence: 1,
		RawKey: "shop-ann-ad01", PublicCode: "ann-a001", Status: models.ShopLinkStatusActive,
	}).Error)
	return db
}

func TestShopAnnouncementPublicHidesDisabledAndDraft(t *testing.T) {
	db := setupShopAnnouncementPublicEnv(t)

	// 无配置 → enabled:false 空结构
	router := gin.New()
	RegisterShopRoutes(router)

	resp := performJSONRequest(t, router, http.MethodGet, "/api/shop/announcement?shop_key=ann-a001", nil, nil)
	require.Equal(t, http.StatusOK, resp.Code)
	body := decodeJSONBody(t, resp)
	require.Equal(t, false, body["enabled"])
	require.Empty(t, body["content"], "未配置时不返回任何草稿内容")

	// 有草稿但未启用 → 依旧不泄漏
	require.NoError(t, db.Create(&models.ShopAnnouncement{
		AppID: "shop-ann-public", Enabled: false, Title: "草稿标题", Content: "草稿正文，游客不可见",
	}).Error)
	resp = performJSONRequest(t, router, http.MethodGet, "/api/shop/announcement?shop_key=ann-a001", nil, nil)
	require.Equal(t, http.StatusOK, resp.Code)
	body = decodeJSONBody(t, resp)
	require.Equal(t, false, body["enabled"])
	require.NotContains(t, resp.Body.String(), "草稿正文")

	// 启用但内容与客服皆无效（历史脏数据：正文被清空、客服未开启）→ 不返回 enabled:true
	require.NoError(t, db.Model(&models.ShopAnnouncement{}).Where("app_id = ?", "shop-ann-public").
		Updates(map[string]any{"enabled": true, "content": "", "contact_enabled": false}).Error)
	resp = performJSONRequest(t, router, http.MethodGet, "/api/shop/announcement?shop_key=ann-a001", nil, nil)
	require.Equal(t, http.StatusOK, resp.Code)
	body = decodeJSONBody(t, resp)
	require.Equal(t, false, body["enabled"], "公开接口二次校验有效性，脏数据不下发")
}

func TestShopAnnouncementPublicReturnsEnabledConfig(t *testing.T) {
	db := setupShopAnnouncementPublicEnv(t)
	require.NoError(t, db.Create(&models.ShopAnnouncement{
		AppID: "shop-ann-public", Enabled: true, Title: "店铺公告",
		Content:        "维护通知：今晚暂停服务",
		ContactEnabled: true,
		ContactMode:    models.ShopAnnouncementContactModeUpload,
		ContactLabel:   "扫码联系",
		ContactValue:   "/api/shop/announcement/asset/shop-ann-public/qr_1.png",
	}).Error)

	router := gin.New()
	RegisterShopRoutes(router)

	// shop_key 解析
	resp := performJSONRequest(t, router, http.MethodGet, "/api/shop/announcement?shop_key=ann-a001", nil, nil)
	require.Equal(t, http.StatusOK, resp.Code)
	body := decodeJSONBody(t, resp)
	require.Equal(t, true, body["enabled"])
	require.Equal(t, "店铺公告", body["title"])
	require.Equal(t, "维护通知：今晚暂停服务", body["content"])
	require.Equal(t, true, body["contact_enabled"])
	require.Equal(t, "扫码联系", body["contact_label"])
	require.Equal(t, "/api/shop/announcement/asset/shop-ann-public/qr_1.png", body["contact_value"])

	// app_id 直连同样可解析
	resp = performJSONRequest(t, router, http.MethodGet, "/api/shop/announcement?app_id=shop-ann-public", nil, nil)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, true, decodeJSONBody(t, resp)["enabled"])

	// 未知 shop_key → 404
	resp = performJSONRequest(t, router, http.MethodGet, "/api/shop/announcement?shop_key=nope", nil, nil)
	require.Equal(t, http.StatusNotFound, resp.Code)

	// 缺参 → 400
	resp = performJSONRequest(t, router, http.MethodGet, "/api/shop/announcement", nil, nil)
	require.Equal(t, http.StatusBadRequest, resp.Code)
}

func TestShopAnnouncementAssetPublicServesUploadedImage(t *testing.T) {
	setupShopAnnouncementPublicEnv(t)

	uploadDir := filepath.Join(getShopAnnouncementUploadDir(), "shop-ann-public")
	require.NoError(t, os.MkdirAll(uploadDir, 0750))
	t.Cleanup(func() {
		_ = os.RemoveAll(getShopAnnouncementUploadDir())
	})

	pngBytes := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n', 0, 0, 0, 0}
	require.NoError(t, os.WriteFile(filepath.Join(uploadDir, "qr_test.png"), pngBytes, 0640))

	router := gin.New()
	RegisterShopRoutes(router)

	resp := performJSONRequest(t, router, http.MethodGet, "/api/shop/announcement/asset/shop-ann-public/qr_test.png", nil, nil)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, "image/png", resp.Header().Get("Content-Type"))
	require.Equal(t, "public, max-age=300", resp.Header().Get("Cache-Control"))

	// 未知文件 → 404
	resp = performJSONRequest(t, router, http.MethodGet, "/api/shop/announcement/asset/shop-ann-public/nope.png", nil, nil)
	require.Equal(t, http.StatusNotFound, resp.Code)

	// 非白名单扩展名 → 400
	resp = performJSONRequest(t, router, http.MethodGet, "/api/shop/announcement/asset/shop-ann-public/evil.html", nil, nil)
	require.Equal(t, http.StatusBadRequest, resp.Code)

	// 路径穿越：在上传根目录放置诱饵文件，穿越变体必须拿不到它
	secretPath := filepath.Join(getShopAnnouncementUploadDir(), "secret.png")
	require.NoError(t, os.WriteFile(secretPath, []byte("TOPSECRET"), 0640))
	for _, variant := range []string{
		"/api/shop/announcement/asset/shop-ann-public/..%2Fsecret.png",
		"/api/shop/announcement/asset/shop-ann-public/..//secret.png",
		"/api/shop/announcement/asset/shop-ann-public/%2e%2e%2fsecret.png",
	} {
		resp = performJSONRequest(t, router, http.MethodGet, variant, nil, nil)
		require.NotEqual(t, http.StatusOK, resp.Code, "穿越变体不得成功: %s", variant)
		require.NotContains(t, resp.Body.String(), "TOPSECRET", "穿越变体不得读取上传根目录文件: %s", variant)
	}
}

func TestShopAnnouncementAssetRequestRejected(t *testing.T) {
	router := gin.New()
	RegisterShopRoutes(router)

	// 裸路由层直接校验非法段（gin 会把 /../ 清洗后 NoRoute，关键是不放行）
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/shop/announcement/asset/../secret.png", nil)
	router.ServeHTTP(w, req)
	require.NotEqual(t, http.StatusOK, w.Code)
}
