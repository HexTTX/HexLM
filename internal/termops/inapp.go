package termops

import (
	"errors"
	"strings"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/database/models"
	"hexlm/internal/services"
	"hexlm/internal/storeguard"
	"hexlm/internal/termserver"
)

var orderStatuses = map[string]termv1.OrderStatus{
	models.PurchaseStatusCreated:   termv1.OrderStatus_ORDER_STATUS_CREATED,
	models.PurchaseStatusPaid:      termv1.OrderStatus_ORDER_STATUS_PAID,
	models.PurchaseStatusFulfilled: termv1.OrderStatus_ORDER_STATUS_FULFILLED,
	models.PurchaseStatusClosed:    termv1.OrderStatus_ORDER_STATUS_CLOSED,
	models.PurchaseStatusRefunded:  termv1.OrderStatus_ORDER_STATUS_REFUNDED,
}

// notSoldHere reports the errors that mean this item is not sold in the app, or not to this
// identity. They all answer 54 and leave no order behind.
func notSoldHere(err error) bool {
	for _, target := range []error{
		services.ErrStoreItemUnavailable, services.ErrInAppClosed, services.ErrInAppNotForIdentity,
		services.ErrFeatAlreadyOwned, services.ErrFeatCodesFull, services.ErrFreezeNotApplicable,
		services.ErrEditionNotApplicable,
	} {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}

// priceList answers what the line sells in the app now at the server's prices, and the wallets it
// collects with, so the shop the client draws charges what it shows.
func (d *Dispatcher) priceList(c *call) termserver.Outcome {
	identity, refused := d.identity(c)
	if refused != nil {
		return *refused
	}
	app, err := services.LoadTerminalApp(d.opts.DB, c.req.Session.AppID)
	if err != nil {
		return internalError("price list could not load the line", err)
	}
	list, err := services.NewInAppService(d.opts.DB).PriceList(app, identity, c.req.Now)
	if err != nil {
		return internalError("price list could not be read", err)
	}
	resp := &termv1.PriceListResp{Wallets: list.Wallets}
	for _, item := range list.Items {
		priced := &termv1.PriceItem{
			ItemType: item.ItemType, ItemCode: item.ItemCode, Edition: item.Edition, EditionName: item.EditionName,
			AmountMinor: item.AmountMinor, Currency: models.CurrencyCNY, Features: item.Features, ListMinor: item.ListMinor,
		}
		if item.SaleEndsAt != nil {
			priced.SaleEndsAt = termserver.UnixMilli(*item.SaleEndsAt)
		}
		resp.Items = append(resp.Items, priced)
	}
	return result(&termv1.DailyResult{Body: &termv1.DailyResult_PriceList{PriceList: resp}})
}

// buyInApp places an in-app order and opens it at the wallet's channel. Orders count per identity
// against the store's per-minute limit, without a question. A business refusal is kept by the
// OpID like any other, so trying again after a 55 takes a new OpID.
func (d *Dispatcher) buyInApp(c *call) termserver.Outcome {
	request := c.plain.GetBuyInApp()
	if strings.TrimSpace(request.GetItemType()) == "" || strings.TrimSpace(request.GetItemCode()) == "" || request.GetWallet() == "" {
		return reject(termv1.Status_STATUS_FRAME_MALFORMED)
	}
	identity, refused := d.identity(c)
	if refused != nil {
		return *refused
	}
	app, err := services.LoadTerminalApp(d.opts.DB, c.req.Session.AppID)
	if err != nil {
		return internalError("in-app order could not load the line", err)
	}
	guard := storeguard.Default()
	if verdict := guard.InAppOrder(c.ctx, c.req.Session.AppID, c.req.Session.EndUserID); !verdict.Passed() {
		return retryAt(verdict.Status, verdict.RetryAfter)
	}
	order, err := services.NewInAppService(d.opts.DB).Buy(services.InAppBuyInput{
		App: app, Identity: identity, ItemType: request.GetItemType(), ItemCode: request.GetItemCode(),
		Edition: request.GetEdition(), Wallet: request.GetWallet(), CouponCode: request.GetCouponCode(), ClientIP: c.req.Source,
	}, c.req.Now)
	switch {
	case notSoldHere(err):
		return reject(termv1.Status_STATUS_ITEM_UNAVAILABLE)
	case errors.Is(err, services.ErrCouponInvalid):
		return reject(termv1.Status_STATUS_COUPON_INVALID)
	case errors.Is(err, services.ErrPayUnavailable):
		return reject(termv1.Status_STATUS_PAY_UNAVAILABLE)
	case errors.Is(err, services.ErrStoreRequestInvalid):
		return reject(termv1.Status_STATUS_FRAME_MALFORMED)
	case err != nil:
		return internalError("in-app order could not be placed", err)
	}
	guard.InAppOrdered(c.ctx, c.req.Session.AppID, c.req.Session.EndUserID)
	return result(&termv1.DailyResult{Body: &termv1.DailyResult_BuyInApp{BuyInApp: &termv1.BuyInAppResp{
		PurchaseId: order.PurchaseID, PayParam: []byte(order.PayParam), DisplayCode: order.DisplayCode,
		AmountMinor: order.AmountMinor, Currency: order.Currency, PayDeadline: termserver.UnixMilli(order.PayDeadline),
		DiscountMinor: order.DiscountMinor,
	}}})
}

// orderState answers where an in-app order of the identity stands, with what the identity holds
// now. Another identity's order answers 50, the same as one that does not exist.
func (d *Dispatcher) orderState(c *call) termserver.Outcome {
	purchaseID := strings.TrimSpace(c.plain.GetOrderState().GetPurchaseId())
	if purchaseID == "" {
		return reject(termv1.Status_STATUS_FRAME_MALFORMED)
	}
	state, err := services.NewInAppService(d.opts.DB).Order(c.req.Session.AppID, c.req.Session.EndUserID, purchaseID, c.req.Now)
	if errors.Is(err, services.ErrPurchaseNotFound) {
		return reject(termv1.Status_STATUS_RESOURCE_NOT_FOUND)
	}
	if err != nil {
		return internalError("in-app order could not be read", err)
	}
	identity, refused := d.identity(c)
	if refused != nil {
		return *refused
	}
	snapshot, err := d.rights(c, identity)
	if err != nil {
		return internalError("daily action could not work out the rights", err)
	}
	resp := &termv1.OrderStateResp{Status: orderStatuses[state.Status], Rights: snapshot, RebindCodes: state.RebindCodes}
	if state.PayDeadline != nil {
		resp.PayParam, resp.PayDeadline = []byte(state.PayParam), termserver.UnixMilli(*state.PayDeadline)
	}
	return result(&termv1.DailyResult{Body: &termv1.DailyResult_OrderState{OrderState: resp}})
}
