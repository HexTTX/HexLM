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

const promotionAuditModule = "promotion"

func promotionService(c *gin.Context) *services.PromotionService {
	return serviceProvider().Promotions()
}

// respondPromotionError answers a coupon or sale request the service refused; it reports whether
// the request went through.
func respondPromotionError(c *gin.Context, action string, err error) bool {
	var overlap *services.SaleOverlapError
	switch {
	case err == nil:
		return true
	case errors.As(err, &overlap):
		c.JSON(http.StatusConflict, gin.H{"error": fmt.Sprintf("跟限时折扣「%s」的时段与价目重叠了", overlap.Name)})
	case errors.Is(err, services.ErrPromotionNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "这一项不存在或已删除"})
	case errors.Is(err, services.ErrPromotionInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": "填写的内容不对，请检查后再试"})
	case errors.Is(err, services.ErrCouponCodeTaken):
		c.JSON(http.StatusConflict, gin.H{"error": "这条线上已经有这个券码"})
	case errors.Is(err, services.ErrCouponUsed):
		c.JSON(http.StatusConflict, gin.H{"error": "这张券已经被用过，只能暂停，不能删除"})
	case errors.Is(err, services.ErrSaleStarted):
		c.JSON(http.StatusConflict, gin.H{"error": "限时折扣已经开始，只能提前结束"})
	case errors.Is(err, services.ErrSaleNotRunning):
		c.JSON(http.StatusConflict, gin.H{"error": "限时折扣没在进行中"})
	default:
		kit.Logger.Error(action+"失败", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": action + "失败，请稍后再试"})
	}
	return false
}

// ownedPromotionLine finds the line of the coupon or sale in the path and checks the caller owns
// it; another owner's answers like a missing one.
func ownedPromotionLine(c *gin.Context, line func(string) (string, error)) (string, bool) {
	appID, err := line(c.Param("id"))
	if err != nil {
		respondPromotionError(c, "读取优惠活动", err)
		return "", false
	}
	if !verifyAppOwnershipByAppID(c, appID) {
		respondPromotionError(c, "读取优惠活动", services.ErrPromotionNotFound)
		return "", false
	}
	return appID, true
}

// couponWords sums a coupon up for the operation log.
func couponWords(coupon *services.CouponView) string {
	if coupon.Kind == models.CouponKindRate && coupon.RateBps != nil {
		return fmt.Sprintf("%s（付 %d.%02d%%）", coupon.Code, *coupon.RateBps/100, *coupon.RateBps%100)
	}
	if coupon.OffMinor != nil {
		return fmt.Sprintf("%s（减 ¥%d.%02d）", coupon.Code, *coupon.OffMinor/100, *coupon.OffMinor%100)
	}
	return coupon.Code
}

// GetCoupons lists a line's coupons with whether the line takes promotions at all.
func GetCoupons(c *gin.Context) {
	appID, ok := ownedLineQuery(c)
	if !ok {
		return
	}
	items, err := promotionService(c).Coupons(appID, c.Query("status"), c.Query("q"), time.Now())
	if !respondPromotionError(c, "读取优惠券", err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "promotion_enabled": lineTakesPromotions(appID)})
}

// lineTakesPromotions reads the line's promotion switch; a line that cannot be read says no.
func lineTakesPromotions(appID string) bool {
	var app models.App
	if err := serviceProvider().DB().Select("promotion_enabled").Where("app_id = ?", appID).Take(&app).Error; err != nil {
		return false
	}
	return app.PromotionEnabled
}

type couponRequest struct {
	AppID         string    `json:"app_id"`
	Code          string    `json:"code"`
	Name          string    `json:"name"`
	Kind          string    `json:"kind"`
	OffMinor      *int64    `json:"off_minor"`
	RateBps       *int64    `json:"rate_bps"`
	CapMinor      *int64    `json:"cap_minor"`
	MinSpendMinor *int64    `json:"min_spend_minor"`
	PriceIDs      []string  `json:"price_ids"`
	TotalLimit    *int64    `json:"total_limit"`
	PerUserLimit  *int64    `json:"per_user_limit"`
	StartAt       time.Time `json:"start_at"`
	EndAt         time.Time `json:"end_at"`
}

func (r couponRequest) input() services.CouponInput {
	return services.CouponInput{
		Code: r.Code, Name: r.Name, Kind: r.Kind, OffMinor: r.OffMinor, RateBps: r.RateBps, CapMinor: r.CapMinor,
		MinSpendMinor: r.MinSpendMinor, PriceIDs: r.PriceIDs, TotalLimit: r.TotalLimit, PerUserLimit: r.PerUserLimit,
		StartAt: r.StartAt, EndAt: r.EndAt,
	}
}

// CreateCoupon adds a coupon to a line.
func CreateCoupon(c *gin.Context) {
	var req couponRequest
	if err := bindStrictJSON(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式不正确"})
		return
	}
	appID := strings.TrimSpace(req.AppID)
	if !verifyAppOwnershipByAppID(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": endUserAppAccessError})
		return
	}
	coupon, err := promotionService(c).CreateCoupon(appID, req.input(), time.Now())
	if !respondPromotionError(c, "新建优惠券", err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: appID, Module: promotionAuditModule, Action: "create_coupon", TargetID: coupon.CouponID, Detail: "新建优惠券 " + couponWords(coupon),
	})
	c.JSON(http.StatusCreated, coupon)
}

// UpdateCoupon changes a coupon's terms; its code and line stay.
func UpdateCoupon(c *gin.Context) {
	var req couponRequest
	if err := bindStrictJSON(c, &req); err != nil || req.AppID != "" || req.Code != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式不正确"})
		return
	}
	service := promotionService(c)
	appID, ok := ownedPromotionLine(c, service.CouponLine)
	if !ok {
		return
	}
	coupon, err := service.UpdateCoupon(appID, c.Param("id"), req.input(), time.Now())
	if !respondPromotionError(c, "保存优惠券", err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: appID, Module: promotionAuditModule, Action: "update_coupon", TargetID: coupon.CouponID, Detail: "编辑优惠券 " + couponWords(coupon),
	})
	c.JSON(http.StatusOK, coupon)
}

func setCouponStatus(c *gin.Context, status, action, words string) {
	service := promotionService(c)
	appID, ok := ownedPromotionLine(c, service.CouponLine)
	if !ok {
		return
	}
	coupon, err := service.SetCouponStatus(appID, c.Param("id"), status, time.Now())
	if !respondPromotionError(c, words+"优惠券", err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: appID, Module: promotionAuditModule, Action: action, TargetID: coupon.CouponID, Detail: words + "优惠券 " + coupon.Code,
	})
	c.JSON(http.StatusOK, coupon)
}

// PauseCoupon stops a coupon from being taken until it is resumed.
func PauseCoupon(c *gin.Context) {
	setCouponStatus(c, models.CouponStatusPaused, "pause_coupon", "暂停")
}

// ResumeCoupon lets a paused coupon be taken again.
func ResumeCoupon(c *gin.Context) {
	setCouponStatus(c, models.CouponStatusActive, "resume_coupon", "启用")
}

// DeleteCoupon removes a coupon no order took.
func DeleteCoupon(c *gin.Context) {
	service := promotionService(c)
	appID, ok := ownedPromotionLine(c, service.CouponLine)
	if !ok {
		return
	}
	coupon, err := service.DeleteCoupon(appID, c.Param("id"), time.Now())
	if !respondPromotionError(c, "删除优惠券", err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: appID, Module: promotionAuditModule, Action: "delete_coupon", TargetID: coupon.CouponID, Detail: "删除优惠券 " + coupon.Code,
	})
	c.JSON(http.StatusOK, gin.H{"message": "已删除"})
}

// GetSales lists a line's limited-time sales.
func GetSales(c *gin.Context) {
	appID, ok := ownedLineQuery(c)
	if !ok {
		return
	}
	items, err := promotionService(c).Sales(appID, time.Now())
	if !respondPromotionError(c, "读取限时折扣", err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "promotion_enabled": lineTakesPromotions(appID)})
}

type saleRequest struct {
	AppID    string    `json:"app_id"`
	Name     string    `json:"name"`
	RateBps  int64     `json:"rate_bps"`
	PriceIDs []string  `json:"price_ids"`
	StartAt  time.Time `json:"start_at"`
	EndAt    time.Time `json:"end_at"`
}

func (r saleRequest) input() services.SaleInput {
	return services.SaleInput{Name: r.Name, RateBps: r.RateBps, PriceIDs: r.PriceIDs, StartAt: r.StartAt, EndAt: r.EndAt}
}

// CreateSale adds a limited-time sale to a line.
func CreateSale(c *gin.Context) {
	var req saleRequest
	if err := bindStrictJSON(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式不正确"})
		return
	}
	appID := strings.TrimSpace(req.AppID)
	if !verifyAppOwnershipByAppID(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": endUserAppAccessError})
		return
	}
	sale, err := promotionService(c).CreateSale(appID, req.input(), time.Now())
	if !respondPromotionError(c, "新建限时折扣", err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: appID, Module: promotionAuditModule, Action: "create_sale", TargetID: sale.SaleID, Detail: "新建限时折扣 " + sale.Name,
	})
	c.JSON(http.StatusCreated, sale)
}

// UpdateSale changes a sale that has not begun.
func UpdateSale(c *gin.Context) {
	var req saleRequest
	if err := bindStrictJSON(c, &req); err != nil || req.AppID != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式不正确"})
		return
	}
	service := promotionService(c)
	appID, ok := ownedPromotionLine(c, service.SaleLine)
	if !ok {
		return
	}
	sale, err := service.UpdateSale(appID, c.Param("id"), req.input(), time.Now())
	if !respondPromotionError(c, "保存限时折扣", err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: appID, Module: promotionAuditModule, Action: "update_sale", TargetID: sale.SaleID, Detail: "编辑限时折扣 " + sale.Name,
	})
	c.JSON(http.StatusOK, sale)
}

// EndSale ends a running sale now.
func EndSale(c *gin.Context) {
	service := promotionService(c)
	appID, ok := ownedPromotionLine(c, service.SaleLine)
	if !ok {
		return
	}
	sale, err := service.EndSale(appID, c.Param("id"), time.Now())
	if !respondPromotionError(c, "结束限时折扣", err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: appID, Module: promotionAuditModule, Action: "end_sale", TargetID: sale.SaleID, Detail: "提前结束限时折扣 " + sale.Name,
	})
	c.JSON(http.StatusOK, sale)
}

// DeleteSale removes a sale that has not begun.
func DeleteSale(c *gin.Context) {
	service := promotionService(c)
	appID, ok := ownedPromotionLine(c, service.SaleLine)
	if !ok {
		return
	}
	sale, err := service.DeleteSale(appID, c.Param("id"), time.Now())
	if !respondPromotionError(c, "删除限时折扣", err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: appID, Module: promotionAuditModule, Action: "delete_sale", TargetID: sale.SaleID, Detail: "删除限时折扣 " + sale.Name,
	})
	c.JSON(http.StatusOK, gin.H{"message": "已删除"})
}
