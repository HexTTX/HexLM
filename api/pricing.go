package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const (
	pricingAuditModule = "pricing"
	priceNotFound      = "价目不存在"
)

// priceView is one price row as the console shows it.
type priceView struct {
	PriceID     string    `json:"price_id"`
	ItemType    string    `json:"item_type"`
	ItemCode    string    `json:"item_code"`
	EditionID   string    `json:"edition_id"`
	AmountMinor int64     `json:"amount_minor"`
	Currency    string    `json:"currency"`
	Channels    []string  `json:"channels"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func newPriceView(row *models.Pricing) priceView {
	channels := []string{}
	for channel := range strings.SplitSeq(row.Channels, ",") {
		if channel != "" {
			channels = append(channels, channel)
		}
	}
	return priceView{
		PriceID: row.PriceID, ItemType: row.ItemType, ItemCode: row.ItemCode, EditionID: row.EditionID,
		AmountMinor: row.AmountMinor, Currency: row.Currency, Channels: channels, UpdatedAt: row.UpdatedAt,
	}
}

func pricingService(c *gin.Context) *services.PricingService {
	return serviceProvider().Pricing().WithContext(c.Request.Context())
}

// priceAuditText names a price row and its amount for the operation log. Every item code
// already tells its type, so the type is left out.
func priceAuditText(row *models.Pricing) string {
	text := row.ItemCode
	if row.EditionID != "" {
		text += "（版本 " + row.EditionID + "）"
	}
	return fmt.Sprintf("%s ¥%d.%02d", text, row.AmountMinor/100, row.AmountMinor%100)
}

// GetPrices lists the price rows of a line with what a new row may use.
func GetPrices(c *gin.Context) {
	appID, ok := ownedLineQuery(c)
	if !ok {
		return
	}
	list, err := pricingService(c).List(appID)
	if err != nil {
		writePricingError(c, err)
		return
	}
	views := make([]priceView, 0, len(list.Items))
	for i := range list.Items {
		views = append(views, newPriceView(&list.Items[i]))
	}
	c.JSON(http.StatusOK, gin.H{
		"items": views, "max_rows": services.PriceListMaxRows, "billing_mode": list.BillingMode,
		"item_types": list.ItemTypes, "editions": list.Editions, "feat_codes": list.FeatCodes,
	})
}

type priceRequest struct {
	AppID       string   `json:"app_id"`
	ItemType    string   `json:"item_type"`
	ItemCode    string   `json:"item_code"`
	EditionID   string   `json:"edition_id"`
	AmountMinor int64    `json:"amount_minor"`
	Channels    []string `json:"channels"`
}

// CreatePrice adds a price row to a line.
func CreatePrice(c *gin.Context) {
	var req priceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式不正确"})
		return
	}
	if !verifyAppOwnershipByAppID(c, req.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": endUserAppAccessError})
		return
	}
	row, err := pricingService(c).Create(req.AppID, services.PriceInput{
		ItemType: req.ItemType, ItemCode: req.ItemCode, EditionID: strings.TrimSpace(req.EditionID),
		AmountMinor: req.AmountMinor, Channels: req.Channels,
	}, time.Now())
	if err != nil {
		writePricingError(c, err)
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: row.AppID, Module: pricingAuditModule, Action: "create", TargetID: row.PriceID, Detail: "新建价目 " + priceAuditText(row),
	})
	c.JSON(http.StatusCreated, newPriceView(row))
}

// ownedPrice loads the price row in the path and checks the caller owns its line; another owner's
// row answers like a missing one.
func ownedPrice(c *gin.Context) (*models.Pricing, bool) {
	row, err := pricingService(c).Get(c.Param("id"))
	if err != nil && !errors.Is(err, services.ErrPriceNotFound) {
		writePricingError(c, err)
		return nil, false
	}
	if err != nil || !verifyAppOwnershipByAppID(c, row.AppID) {
		c.JSON(http.StatusNotFound, gin.H{"error": priceNotFound})
		return nil, false
	}
	return row, true
}

type priceUpdateRequest struct {
	AmountMinor int64    `json:"amount_minor"`
	Channels    []string `json:"channels"`
}

// UpdatePrice changes the amount and the sale entries of a price row; its item stays.
func UpdatePrice(c *gin.Context) {
	row, ok := ownedPrice(c)
	if !ok {
		return
	}
	var req priceUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式不正确"})
		return
	}
	updated, err := pricingService(c).Update(row.PriceID, req.AmountMinor, req.Channels, time.Now())
	if err != nil {
		writePricingError(c, err)
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: updated.AppID, Module: pricingAuditModule, Action: "update", TargetID: updated.PriceID, Detail: "修改价目 " + priceAuditText(updated),
	})
	c.JSON(http.StatusOK, newPriceView(updated))
}

// DeletePrice removes a price row. Purchases already made keep what they bought.
func DeletePrice(c *gin.Context) {
	row, ok := ownedPrice(c)
	if !ok {
		return
	}
	deleted, err := pricingService(c).Delete(row.PriceID)
	if err != nil {
		writePricingError(c, err)
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: deleted.AppID, Module: pricingAuditModule, Action: "delete", TargetID: deleted.PriceID, Detail: "删除价目 " + priceAuditText(deleted),
	})
	c.JSON(http.StatusOK, gin.H{"message": "已删除"})
}

// GetTierFeatures returns the features each TIME tier of a line bundles, with the line's codes.
func GetTierFeatures(c *gin.Context) {
	appID, ok := ownedLineQuery(c)
	if !ok {
		return
	}
	writeTierFeatures(c, appID, nil)
}

type tierFeaturesRequest struct {
	AppID string              `json:"app_id"`
	Tiers map[string][]string `json:"tiers"`
}

// UpdateTierFeatures replaces the tier bundles of a time line; a tier left empty bundles nothing.
func UpdateTierFeatures(c *gin.Context) {
	var req tierFeaturesRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Tiers == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式不正确"})
		return
	}
	if !verifyAppOwnershipByAppID(c, req.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": endUserAppAccessError})
		return
	}
	tiers, err := pricingService(c).SaveTierFeatures(req.AppID, req.Tiers, time.Now())
	if err != nil {
		writePricingError(c, err)
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: req.AppID, Module: pricingAuditModule, Action: "update", TargetID: req.AppID, Detail: "修改档位功能",
	})
	writeTierFeatures(c, req.AppID, tiers)
}

func writeTierFeatures(c *gin.Context, appID string, tiers map[string][]string) {
	var err error
	if tiers == nil {
		if tiers, err = pricingService(c).TierFeatures(appID); err != nil {
			writePricingError(c, err)
			return
		}
	}
	codes, err := services.LineFeatCodes(serviceProvider().DB().WithContext(c.Request.Context()), appID)
	if err != nil {
		writePricingError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"tiers": tiers, "feat_codes": codes, "max_codes_per_tier": services.TierFeatureMaxCodes})
}

// GetLineFeatCodes lists every feature code an owned line uses, for the pickers of locks and
// bundles: the main line's and its editions', the tier bundles' and the single feature sales'.
func GetLineFeatCodes(c *gin.Context) {
	app, ok := loadOwnedLineApp(c)
	if !ok {
		return
	}
	codes, err := services.LineFeatCodes(serviceProvider().DB().WithContext(c.Request.Context()), app.AppID)
	if err != nil {
		writePricingError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"feat_codes": codes})
}

func writePricingError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrPriceTypeClosed):
		c.JSON(http.StatusBadRequest, gin.H{"error": "这条线现在不卖这一类"})
	case errors.Is(err, services.ErrPriceItemInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": "发放内容不合规"})
	case errors.Is(err, services.ErrPriceEditionInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": "只有时长与点数能分版本，版本须是这条线的售卖版本"})
	case errors.Is(err, services.ErrPriceAmountInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": "价格须在 0.01 到 1000000 元之间"})
	case errors.Is(err, services.ErrPriceChannelInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": "销售入口不合规"})
	case errors.Is(err, services.ErrTierFeaturesInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("功能码须以小写字母开头，最多 32 位，每档最多 %d 个", services.TierFeatureMaxCodes)})
	case errors.Is(err, services.ErrTierFeaturesTimeOnly):
		c.JSON(http.StatusBadRequest, gin.H{"error": "按点计费的线不设档位功能"})
	case errors.Is(err, services.ErrPriceTaken):
		c.JSON(http.StatusConflict, gin.H{"error": "这一项已经定过价"})
	case errors.Is(err, services.ErrPriceListFull):
		c.JSON(http.StatusConflict, gin.H{"error": fmt.Sprintf("价目已满 %d 行", services.PriceListMaxRows)})
	case errors.Is(err, services.ErrPriceNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": priceNotFound})
	default:
		kit.Logger.Error("pricing operation failed", zap.String("path", c.FullPath()), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "商品定价暂时不可用，请稍后重试"})
	}
}
