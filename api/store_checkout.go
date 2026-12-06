package api

import (
	"encoding/base64"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/internal/kit"
	"hexlm/internal/services"
	"hexlm/internal/storeguard"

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

// HumanProofHeader carries "<question id>:<answer>" once a buyer request was asked a question.
const HumanProofHeader = "X-Human-Proof"

type storeRateDetail struct {
	RetryAfter string `json:"retryAfter"`
}

type storeHumanDetail struct {
	HumanID    string `json:"humanId"`
	HumanImage string `json:"humanImage"`
}

// RespondStoreRateLimited answers a buyer request over a limit with when to try again, as an
// RFC 3339 time in detail and as seconds in Retry-After.
func RespondStoreRateLimited(c *gin.Context, until time.Time) {
	seconds := int(math.Ceil(time.Until(until).Seconds()))
	c.Header("Retry-After", strconv.Itoa(max(seconds, 1)))
	c.AbortWithStatusJSON(http.StatusTooManyRequests, storeErrorBody{Code: int32(termv1.Status_STATUS_RATE_LIMITED),
		Message: "操作太频繁，请稍后再试", Detail: storeRateDetail{RetryAfter: until.UTC().Format(time.RFC3339)}})
}

// respondStoreVerdict answers a request the store guard turned away.
func respondStoreVerdict(c *gin.Context, verdict storeguard.Verdict) {
	if verdict.Status == termv1.Status_STATUS_RATE_LIMITED {
		RespondStoreRateLimited(c, verdict.RetryAfter)
		return
	}
	message := "请先输入图中的字符"
	if c.GetHeader(HumanProofHeader) != "" {
		message = "答错了，换一道再试"
	}
	c.JSON(storeHTTPStatus(verdict.Status), storeErrorBody{Code: int32(verdict.Status), Message: message,
		Detail: storeHumanDetail{HumanID: verdict.HumanID, HumanImage: base64.StdEncoding.EncodeToString(verdict.HumanImage)}})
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
	case errors.Is(err, services.ErrCouponInvalid):
		respondStoreError(c, termv1.Status_STATUS_COUPON_INVALID, "这个券码用不了")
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
	ItemType   string `json:"item_type"`
	ItemCode   string `json:"item_code"`
	Edition    string `json:"edition"`
	Email      string `json:"email"`
	CouponCode string `json:"coupon_code"`
}

type quoteStoreOrderRequest struct {
	ItemType   string `json:"item_type"`
	ItemCode   string `json:"item_code"`
	Edition    string `json:"edition"`
	CouponCode string `json:"coupon_code"`
}

// QuoteStoreOrder prices an item through a store with the coupon the buyer typed, before the order
// is placed; nothing is written and the coupon is not taken.
func QuoteStoreOrder(c *gin.Context) {
	var req quoteStoreOrderRequest
	if err := bindStrictJSON(c, &req); err != nil || req.ItemType == "" || req.ItemCode == "" {
		respondStoreError(c, termv1.Status_STATUS_FRAME_MALFORMED, "请先选一件商品")
		return
	}
	guard, ctx, ip := storeguard.Default(), c.Request.Context(), c.ClientIP()
	if verdict := guard.Quote(ctx, ip, c.GetHeader(HumanProofHeader)); !verdict.Passed() {
		respondStoreVerdict(c, verdict)
		return
	}
	quote, err := serviceProvider().StoreCheckout().Quote(c.Param("storeId"), services.StoreOrderInput{
		ItemType: req.ItemType, ItemCode: req.ItemCode, Edition: req.Edition, CouponCode: req.CouponCode,
	}, time.Now())
	if err != nil {
		respondStoreCheckoutError(c, err)
		return
	}
	c.JSON(http.StatusOK, quote)
}

// CreateStoreOrder places an order through a store address. The price and the agent are the
// server's to decide; the request names only the item and, if the buyer wants mail, an email.
func CreateStoreOrder(c *gin.Context) {
	var req createStoreOrderRequest
	if err := bindStrictJSON(c, &req); err != nil || req.ItemType == "" || req.ItemCode == "" {
		respondStoreError(c, termv1.Status_STATUS_FRAME_MALFORMED, "请先选一件商品")
		return
	}
	guard, ctx, ip := storeguard.Default(), c.Request.Context(), c.ClientIP()
	if verdict := guard.Order(ctx, ip, c.GetHeader(HumanProofHeader)); !verdict.Passed() {
		respondStoreVerdict(c, verdict)
		return
	}
	if strings.TrimSpace(req.CouponCode) != "" {
		if verdict := guard.CouponOrder(ctx, ip); !verdict.Passed() {
			respondStoreVerdict(c, verdict)
			return
		}
	}
	purchase, err := serviceProvider().StoreCheckout().CreateOrder(c.Param("storeId"), services.StoreOrderInput{
		ItemType: req.ItemType, ItemCode: req.ItemCode, Edition: req.Edition, Email: req.Email, CouponCode: req.CouponCode,
	}, time.Now())
	if err != nil {
		respondStoreCheckoutError(c, err)
		return
	}
	guard.Found(ctx, ip, purchase.PurchaseID)
	keepOrderPrivate(c)
	c.JSON(http.StatusOK, gin.H{"purchase_id": purchase.PurchaseID})
}

// lookupOrder runs read, which finds an order by its address, under the store guard: an order
// the source found before goes through, and unseen lookups atomically reserve against the guard
// before querying storage.
func lookupOrder(c *gin.Context, read func() error) {
	guard, ctx, ip, purchaseID := storeguard.Default(), c.Request.Context(), c.ClientIP(), c.Param("purchaseId")
	if verdict := guard.Lookup(ctx, ip, purchaseID, c.GetHeader(HumanProofHeader)); !verdict.Passed() {
		respondStoreVerdict(c, verdict)
		return
	}
	switch err := read(); {
	case errors.Is(err, services.ErrPurchaseNotFound):
		respondStoreCheckoutError(c, err)
	case err != nil:
		guard.Found(ctx, ip, purchaseID)
		respondStoreCheckoutError(c, err)
	default:
		guard.Found(ctx, ip, purchaseID)
	}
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
	keepOrderPrivate(c)
	if verdict := storeguard.Default().Pay(c.Request.Context(), c.ClientIP()); !verdict.Passed() {
		respondStoreVerdict(c, verdict)
		return
	}
	lookupOrder(c, func() error {
		entry, err := serviceProvider().StoreCheckout().Pay(services.StorePayInput{
			PurchaseID: c.Param("purchaseId"), Wallet: req.Wallet, Mode: req.Mode, ClientIP: c.ClientIP(),
		}, time.Now())
		if err == nil {
			c.JSON(http.StatusOK, entry)
		}
		return err
	})
}

// GetStoreOrder answers what an order page shows, its cards included once they are issued.
func GetStoreOrder(c *gin.Context) {
	keepOrderPrivate(c)
	lookupOrder(c, func() error {
		view, err := serviceProvider().StoreCheckout().Order(c.Param("purchaseId"), time.Now())
		if err == nil {
			c.JSON(http.StatusOK, view)
		}
		return err
	})
}

type askStoreRefundRequest struct {
	Reason string `json:"reason"`
}

// storeRefundBlockWords tell the buyer why an order cannot be refunded from its page.
var storeRefundBlockWords = map[services.RefundBlock]string{
	services.RefundBlockDisabled:     "这家店没有开放退款申请，请联系卖家",
	services.RefundBlockWindowPassed: "已经过了退款申请的时限，请联系卖家",
	services.RefundBlockUnderWay:     "这一单已有退款申请在处理",
	services.RefundBlockTooManyAsks:  "退款申请已被驳回三次，请联系卖家",
	services.RefundBlockRefunded:     "这一单已经退款",
}

// AskStoreRefund records the buyer's refund ask from the order page. Nothing is refunded on the
// spot: the seller decides (API contract RefundAsk).
func AskStoreRefund(c *gin.Context) {
	var req askStoreRefundRequest
	if err := bindStrictJSON(c, &req); err != nil {
		respondStoreError(c, termv1.Status_STATUS_FRAME_MALFORMED, "请写下退款理由")
		return
	}
	keepOrderPrivate(c)
	lookupOrder(c, func() error {
		ask, err := serviceProvider().Refund().BuyerAsk(c.Param("purchaseId"), req.Reason, time.Now())
		var blocked *services.RefundBlockedError
		switch {
		case err == nil:
			c.JSON(http.StatusOK, gin.H{"display_code": ask.DisplayCode, "status": ask.Status})
		case errors.Is(err, services.ErrRefundTextInvalid):
			respondStoreError(c, termv1.Status_STATUS_FRAME_MALFORMED, "请写下退款理由，最多 200 字")
		case errors.As(err, &blocked):
			words := storeRefundBlockWords[blocked.Block]
			if words == "" {
				words = "这一单不能申请退款"
			}
			respondStoreError(c, termv1.Status_STATUS_ITEM_UNAVAILABLE, words)
		default:
			return err
		}
		return nil
	})
}
