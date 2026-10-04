package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const orderAuditModule = "order"

// orderErrorAnswers say on the order page why a step did not go through.
var orderErrorAnswers = []struct {
	err    error
	status int
	words  string
}{
	{services.ErrOrderFilterInvalid, http.StatusBadRequest, "筛选条件不对"},
	{services.ErrOrderLineNotFound, http.StatusNotFound, "软件线不存在"},
	{services.ErrOrderBuyerInvalid, http.StatusBadRequest, "请选这条线上的个人身份，企业身份不在这里开单"},
	{services.ErrOrderAdvertiserInvalid, http.StatusBadRequest, "请填广告主名称，最多 50 字，不能换行"},
	{services.ErrOrderItemNotForBuyer, http.StatusBadRequest, "这一项不开给这类买家：企业广告只开给广告主，席位包只开给企业"},
	{services.ErrSeatOrderInvalid, http.StatusBadRequest, "请选续期或加购，席位数 1 到 10000；未开通的企业续期要填席位数"},
	{services.ErrSeatAddNeedsTerm, http.StatusBadRequest, "这家企业没有到期日或已经到期，先开续期单"},
	{services.ErrSeatOrganizationInvalid, http.StatusBadRequest, "请选这条线上启用着的企业"},
	{services.ErrSeatOrganizationGone, http.StatusConflict, "这家企业已经删掉了，这一单发不出去，请作废"},
	{services.ErrOrderNoteInvalid, http.StatusBadRequest, "备注最多 150 字"},
	{services.ErrOfflineRefInvalid, http.StatusBadRequest, "请填线下流水号，最多 64 位"},
	{services.ErrRefundConfirmMismatch, http.StatusBadRequest, "订单号不对，请照着输入这一单的订单号"},
	{services.ErrStoreItemUnavailable, http.StatusConflict, "这一项不在后台开单的价目里，请刷新后再选"},
	{services.ErrFeatAlreadyOwned, http.StatusConflict, "这个身份已经买断了这个功能"},
	{services.ErrFeatCodesFull, http.StatusConflict, "这个身份买断的功能太多，放不下这一项"},
	{services.ErrFreezeNotApplicable, http.StatusConflict, "这个身份眼下没有在走的时长，或者是永久，冻结用不上"},
	{services.ErrEditionNotApplicable, http.StatusConflict, "这一项跟这个身份手上的永久时长或版本对不上"},
	{services.ErrOrderBuyerGone, http.StatusConflict, "买家的身份已经注销，这一单发不出去，请作废"},
	{services.ErrWholesaleBuyerGone, http.StatusConflict, "买家游商已经删掉了，这一单发不出去，请作废"},
	{services.ErrOrderNotConsole, http.StatusConflict, "只有后台开的单能这样处理"},
	{services.ErrOfflineRefTaken, http.StatusConflict, "这个流水号已经登记过"},
	{services.ErrPurchaseNotFound, http.StatusNotFound, "订单不存在"},
	{services.ErrPurchaseStateConflict, http.StatusConflict, "这一单已经处理过，请刷新后再看"},
}

type createOrderRequest struct {
	AppID      string `json:"app_id"`
	Buyer      string `json:"buyer"`
	EndUserID  string `json:"end_user_id"`
	Advertiser string `json:"advertiser"`
	// A seat order's organization, renew or add, and seats; no seats renews the organization's.
	OrganizationID string `json:"organization_id"`
	SeatAction     string `json:"seat_action"`
	Seats          int64  `json:"seats"`
	ItemType       string `json:"item_type"`
	ItemCode       string `json:"item_code"`
	Edition        string `json:"edition"`
	Note           string `json:"note"`
}

type markOrderPaidRequest struct {
	OfflineRef string `json:"offline_ref"`
	Confirm    string `json:"confirm"`
}

// GetOrders lists the owner's orders across lines.
func GetOrders(c *gin.Context) {
	userID, _ := getUserID(c)
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "15"))
	items, total, err := serviceProvider().Order().List(userID, services.OrderFilter{
		Status: c.Query("status"), Source: c.Query("channel"), AppID: c.Query("line"), Query: c.Query("q"), Page: page, PageSize: pageSize,
	}, time.Now())
	if !respondOrderError(c, userID, "读取订单", err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total})
}

// GetOrder reads one of the owner's orders.
func GetOrder(c *gin.Context) {
	userID, _ := getUserID(c)
	view, err := serviceProvider().Order().View(userID, c.Param("id"), time.Now())
	if !respondOrderError(c, userID, "读取订单", err) {
		return
	}
	c.JSON(http.StatusOK, view)
}

// GetOrderItems lists what a console order can sell on one of the owner's lines.
func GetOrderItems(c *gin.Context) {
	userID, _ := getUserID(c)
	items, err := serviceProvider().Order().Items(userID, c.Query("app_id"))
	if !respondOrderError(c, userID, "读取价目", err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// GetOrderBuyers finds the personal identities a console order can be made for.
func GetOrderBuyers(c *gin.Context) {
	userID, _ := getUserID(c)
	items, err := serviceProvider().Order().Buyers(userID, c.Query("app_id"), c.Query("q"))
	if !respondOrderError(c, userID, "查找买家", err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// CreateOrder makes a console order that waits for its offline payment.
func CreateOrder(c *gin.Context) {
	userID, _ := getUserID(c)
	var req createOrderRequest
	if err := bindStrictJSON(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求不完整，请刷新后再试"})
		return
	}
	orders, now := serviceProvider().Order(), time.Now()
	purchase, err := orders.Create(services.OrderCreateInput{
		OwnerID: userID, AppID: req.AppID, Buyer: req.Buyer, EndUserID: req.EndUserID, Advertiser: req.Advertiser,
		OrganizationID: req.OrganizationID, SeatAction: req.SeatAction, Seats: req.Seats,
		ItemType: req.ItemType, ItemCode: req.ItemCode, Edition: req.Edition, Note: req.Note,
	}, now)
	if !respondOrderError(c, userID, "开单", err) {
		return
	}
	view, err := orders.View(userID, purchase.PurchaseID, now)
	if !respondOrderError(c, userID, "开单", err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{Module: orderAuditModule, Action: "create", AppID: view.AppID, TargetID: view.PurchaseID,
		Detail: fmt.Sprintf("后台开单: 订单 %s，%s，¥%d.%02d", view.OrderCode, view.ItemWords, view.AmountMinor/100, view.AmountMinor%100)})
	c.JSON(http.StatusCreated, view)
}

// MarkOrderPaid books the offline payment of a console order and hands out what it sold.
func MarkOrderPaid(c *gin.Context) {
	userID, _ := getUserID(c)
	var req markOrderPaidRequest
	if err := bindStrictJSON(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求不完整，请刷新后再试"})
		return
	}
	orders, now := serviceProvider().Order(), time.Now()
	err := orders.MarkPaid(userID, c.Param("id"), req.OfflineRef, req.Confirm, now)
	finishOrderStep(c, userID, "mark_paid", "登记收款", "流水号 "+req.OfflineRef, err)
}

// VoidOrder closes a console order whose money never came.
func VoidOrder(c *gin.Context) {
	userID, _ := getUserID(c)
	err := serviceProvider().Order().Void(userID, c.Param("id"), time.Now())
	finishOrderStep(c, userID, "void", "作废", "", err)
}

// finishOrderStep answers a step with the order as the order page shows it and records the step.
func finishOrderStep(c *gin.Context, userID, action, words, extra string, err error) {
	if !respondOrderError(c, userID, words, err) {
		return
	}
	view, err := serviceProvider().Order().View(userID, c.Param("id"), time.Now())
	if !respondOrderError(c, userID, words, err) {
		return
	}
	detail := words + ": 订单 " + view.OrderCode
	if extra != "" {
		detail += "，" + extra
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{Module: orderAuditModule, Action: action, AppID: view.AppID, TargetID: view.PurchaseID,
		Detail: detail})
	c.JSON(http.StatusOK, view)
}

func respondOrderError(c *gin.Context, userID, action string, err error) bool {
	if err == nil {
		return true
	}
	for _, answer := range orderErrorAnswers {
		if errors.Is(err, answer.err) {
			c.JSON(answer.status, gin.H{"error": answer.words})
			return false
		}
	}
	kit.Logger.Error(action+"失败", zap.String("user_id", userID), zap.Error(err))
	c.JSON(http.StatusInternalServerError, gin.H{"error": action + "失败，请稍后再试"})
	return false
}
