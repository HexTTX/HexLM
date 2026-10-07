package api

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const storeNoticeAuditModule = "store_notice"

// Contact picture uploads: png, jpg or webp up to 5MB, told apart by their first bytes.
const (
	MaxStoreNoticeImageSize     = 5 << 20
	MaxStoreNoticeImageBodySize = MaxStoreNoticeImageSize + 1<<20
	storeNoticeImageCache       = "public, max-age=300"
)

// storeNoticeResponse is what the editor works on: the saved notice and whether buyers can see
// the store at all.
type storeNoticeResponse struct {
	models.StoreNotice
	MarketEnabled bool `json:"market_enabled"`
}

type storeNoticeRequest struct {
	Enabled        bool   `json:"enabled"`
	Title          string `json:"title"`
	Content        string `json:"content"`
	ContactEnabled bool   `json:"contact_enabled"`
	ContactMode    string `json:"contact_mode"`
	ContactLabel   string `json:"contact_label"`
	ContactValue   string `json:"contact_value"`
}

// GetStoreNotice reads the notice of an owned line.
func GetStoreNotice(c *gin.Context) {
	app, ok := loadOwnedLineApp(c)
	if !ok {
		return
	}
	notice, err := serviceProvider().StoreNotice().Get(app.AppID)
	if err != nil {
		kit.Logger.Error("读取商城公告失败", zap.String("app_id", app.AppID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取商城公告失败，请稍后再试"})
		return
	}
	c.JSON(http.StatusOK, storeNoticeResponse{StoreNotice: notice, MarketEnabled: app.MarketEnabled})
}

// SaveStoreNotice overwrites the notice of an owned line.
func SaveStoreNotice(c *gin.Context) {
	var req storeNoticeRequest
	if err := bindStrictJSON(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求不完整，请刷新后再试"})
		return
	}
	app, ok := loadOwnedLineApp(c)
	if !ok {
		return
	}
	userID, _ := getUserID(c)
	saved, err := serviceProvider().StoreNotice().Save(models.StoreNotice{
		AppID: app.AppID, Enabled: req.Enabled, Title: req.Title, Content: req.Content, ContactEnabled: req.ContactEnabled,
		ContactMode: req.ContactMode, ContactLabel: req.ContactLabel, ContactValue: req.ContactValue, UpdatedBy: userID,
	})
	var invalid *services.StoreNoticeInvalid
	switch {
	case errors.As(err, &invalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": invalid.Words})
		return
	case err != nil:
		kit.Logger.Error("保存商城公告失败", zap.String("app_id", app.AppID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存商城公告失败，请稍后再试"})
		return
	}
	state := "关着"
	if saved.Enabled {
		state = "开着"
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{AppID: app.AppID, Module: storeNoticeAuditModule, Action: "update",
		TargetID: app.AppID, Detail: "保存了 " + app.Name + " 的商城公告（" + state + "）"})
	c.JSON(http.StatusOK, storeNoticeResponse{StoreNotice: saved, MarketEnabled: app.MarketEnabled})
}

// storeNoticeImageKind tells png, jpg and webp apart by their first bytes.
func storeNoticeImageKind(data []byte) string {
	switch {
	case len(data) < 12:
		return ""
	case bytes.HasPrefix(data, []byte{0x89, 'P', 'N', 'G'}):
		return "png"
	case bytes.HasPrefix(data, []byte{0xFF, 0xD8, 0xFF}):
		return "jpg"
	case string(data[0:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return "webp"
	}
	return ""
}

// UploadStoreNoticeImage keeps a contact picture of an owned line under a random name. It shows
// on the store only once a saved notice points at it.
func UploadStoreNoticeImage(c *gin.Context) {
	app, ok := loadOwnedLineApp(c)
	if !ok {
		return
	}
	file, _, err := c.Request.FormFile("file")
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "图片不能超过 5MB"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选一张图片"})
		return
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, MaxStoreNoticeImageSize+1))
	switch {
	case err != nil:
		c.JSON(http.StatusBadRequest, gin.H{"error": "图片读不出来，请换一张"})
		return
	case len(data) > MaxStoreNoticeImageSize:
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "图片不能超过 5MB"})
		return
	}
	kind := storeNoticeImageKind(data)
	if kind == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "只收 png、jpg、webp 图片"})
		return
	}
	name, err := services.NewStoreNoticeImageName(kind)
	dir := services.StoreNoticeImageDir(app.AppID)
	if err == nil && dir == "" {
		err = errors.New("line ID cannot name a folder")
	}
	if err == nil {
		err = os.MkdirAll(dir, 0o750)
	}
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, name), data, 0o640)
	}
	if err != nil {
		kit.Logger.Error("保存商城公告图片失败", zap.String("app_id", app.AppID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "图片保存失败，请稍后再试"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"url": services.StoreNoticeImagePrefix + name})
}

// GetPublicStoreNotice answers the notice a store page shows; empty when there is none.
func GetPublicStoreNotice(c *gin.Context) {
	view, err := serviceProvider().StoreNotice().Public(c.Param("storeId"))
	if err != nil {
		respondStoreCheckoutError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

// GetStoreNoticeImage serves a contact picture a saved notice points at. Its address holds no
// line; the saved notice says whose folder it is in.
func GetStoreNoticeImage(c *gin.Context) {
	name := c.Param("name")
	appID, err := serviceProvider().StoreNotice().ImageLine(name)
	if err != nil {
		if !errors.Is(err, services.ErrStoreNoticeImageNotFound) {
			kit.Logger.Error("读取商城公告图片失败", zap.Error(err))
		}
		respondStoreError(c, termv1.Status_STATUS_RESOURCE_NOT_FOUND, "图片不存在")
		return
	}
	dir := services.StoreNoticeImageDir(appID)
	file, err := os.Open(filepath.Join(dir, name)) // #nosec G304 -- the name matched the random name pattern
	if err != nil {
		respondStoreError(c, termv1.Status_STATUS_RESOURCE_NOT_FOUND, "图片不存在")
		return
	}
	defer func() { _ = file.Close() }()
	stat, err := file.Stat()
	if err != nil || stat.IsDir() {
		respondStoreError(c, termv1.Status_STATUS_RESOURCE_NOT_FOUND, "图片不存在")
		return
	}
	contentType := "image/" + strings.TrimPrefix(filepath.Ext(name), ".")
	if contentType == "image/jpg" {
		contentType = "image/jpeg"
	}
	c.Header("Cache-Control", storeNoticeImageCache)
	c.Header("Content-Type", contentType)
	c.Header("X-Content-Type-Options", "nosniff")
	http.ServeContent(c.Writer, c.Request, name, stat.ModTime(), file)
}
