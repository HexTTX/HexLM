package api

import (
	"errors"
	"net/http"
	"time"

	"hexlm/internal/kit"
	"hexlm/internal/services"
	termv1 "hexlm/proto/hexlm/term/v1"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// storeErrorBody is the contract's error shape: a code from the one table the terminal protocol
// uses too, words for people, and fields of its own in detail.
type storeErrorBody struct {
	Code    int32  `json:"code"`
	Message string `json:"message"`
	Detail  any    `json:"detail,omitempty"`
}

// storeHTTPStatus maps a code to its status line by range; 50 answers 404 because browsers and
// proxies act on that status itself.
func storeHTTPStatus(code termv1.Status) int {
	switch {
	case code == termv1.Status_STATUS_RESOURCE_NOT_FOUND:
		return http.StatusNotFound
	case code >= 1 && code <= 19:
		return http.StatusBadRequest
	case code >= 40 && code <= 59:
		return http.StatusUnprocessableEntity
	case code >= 60 && code <= 79:
		return http.StatusTooManyRequests
	}
	return http.StatusInternalServerError
}

func respondStoreError(c *gin.Context, code termv1.Status, message string) {
	c.JSON(storeHTTPStatus(code), storeErrorBody{Code: int32(code), Message: message})
}

// respondStoreCheckoutError answers a buyer request the service refused. Words stay plain: a
// full daily cap reads the same as a wallet that is not set up.
func respondStoreCheckoutError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrStoreLinkNotFound):
		respondStoreError(c, termv1.Status_STATUS_RESOURCE_NOT_FOUND, "这家店不存在，请向卖家要新的链接")
	case errors.Is(err, services.ErrPurchaseNotFound):
		respondStoreError(c, termv1.Status_STATUS_RESOURCE_NOT_FOUND, "订单不存在，请检查链接")
	case errors.Is(err, services.ErrStoreClosed):
		respondStoreError(c, termv1.Status_STATUS_ITEM_UNAVAILABLE, "这家店暂停营业，请稍后再来")
	case errors.Is(err, services.ErrStoreItemUnavailable):
		respondStoreError(c, termv1.Status_STATUS_ITEM_UNAVAILABLE, "这件商品现在不卖了，请刷新网店")
	case errors.Is(err, services.ErrPurchaseStateConflict):
		respondStoreError(c, termv1.Status_STATUS_ITEM_UNAVAILABLE, "这一单已经不能付款了，请刷新订单页")
	case errors.Is(err, services.ErrStoreEmailInvalid):
		respondStoreError(c, termv1.Status_STATUS_FRAME_MALFORMED, "邮箱格式不对")
	case errors.Is(err, services.ErrStoreRequestInvalid):
		respondStoreError(c, termv1.Status_STATUS_FRAME_MALFORMED, "请求不完整，请刷新后再试")
	case errors.Is(err, services.ErrPaymentStarted):
		respondStoreError(c, termv1.Status_STATUS_PAY_UNAVAILABLE, "这一单已经在付款，换一种方式请重新下单")
	case errors.Is(err, services.ErrPayUnavailable):
		respondStoreError(c, termv1.Status_STATUS_PAY_UNAVAILABLE, "这种付款方式暂时用不了，换一种再试")
	default:
		kit.Logger.Error("store request failed", zap.String("path", c.FullPath()), zap.Error(err))
		respondStoreError(c, termv1.Status_STATUS_INTERNAL_ERROR, "网店暂时出了点问题，请稍后再试")
	}
}

// keepOrderPrivate sets what every answer carrying an order address or its cards needs: no disk
// cache, no referrer to leak the address, no indexing.
func keepOrderPrivate(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "no-referrer")
	c.Header("X-Robots-Tag", "noindex")
}

// GetStoreView answers what a store page shows.
func GetStoreView(c *gin.Context) {
	view, err := serviceProvider().StoreCheckout().View(c.Param("storeId"))
	if err != nil {
		respondStoreCheckoutError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

type createStoreOrderRequest struct {
	ItemType string `json:"item_type"`
	ItemCode string `json:"item_code"`
	Email    string `json:"email"`
}

// CreateStoreOrder places an order through a store address. The price and the agent are the
// server's to decide; the request names only the item and, if the buyer wants mail, an email.
func CreateStoreOrder(c *gin.Context) {
	var req createStoreOrderRequest
	if err := bindStrictJSON(c, &req); err != nil || req.ItemType == "" || req.ItemCode == "" {
		respondStoreError(c, termv1.Status_STATUS_FRAME_MALFORMED, "请先选一件商品")
		return
	}
	purchase, err := serviceProvider().StoreCheckout().CreateOrder(c.Param("storeId"), services.StoreOrderInput{
		ItemType: req.ItemType, ItemCode: req.ItemCode, Email: req.Email,
	}, time.Now())
	if err != nil {
		respondStoreCheckoutError(c, err)
		return
	}
	keepOrderPrivate(c)
	c.JSON(http.StatusOK, gin.H{"purchase_id": purchase.PurchaseID})
}

type payStoreOrderRequest struct {
	Wallet string `json:"wallet"`
	Mode   string `json:"mode"`
}

// PayStoreOrder opens the order at the channel of the wallet the buyer picked.
func PayStoreOrder(c *gin.Context) {
	var req payStoreOrderRequest
	if err := bindStrictJSON(c, &req); err != nil {
		respondStoreError(c, termv1.Status_STATUS_FRAME_MALFORMED, "请先选一种付款方式")
		return
	}
	entry, err := serviceProvider().StoreCheckout().Pay(services.StorePayInput{
		PurchaseID: c.Param("purchaseId"), Wallet: req.Wallet, Mode: req.Mode, ClientIP: c.ClientIP(),
	}, time.Now())
	keepOrderPrivate(c)
	if err != nil {
		respondStoreCheckoutError(c, err)
		return
	}
	c.JSON(http.StatusOK, entry)
}

// GetStoreOrder answers what an order page shows, its cards included once they are issued.
func GetStoreOrder(c *gin.Context) {
	view, err := serviceProvider().StoreCheckout().Order(c.Param("purchaseId"), time.Now())
	keepOrderPrivate(c)
	if err != nil {
		respondStoreCheckoutError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}
