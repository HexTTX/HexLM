package services

import (
	"fmt"
	"net/url"

	"hexlm/database/models"
	"hexlm/payment"
	"hexlm/payment/alipay"
	"hexlm/payment/wxpay"
	"hexlm/payment/yungou"
)

// merchantGateway is one merchant config's way to its channel: open an order, ask about it,
// close it, check a callback that claims to come from the channel, fetch a day's bill, refund a
// paid order in full and ask how that refund went.
type merchantGateway interface {
	Create(req *payment.CreatePaymentRequest) (*payment.CreatePaymentResponse, error)
	Query(outTradeNo string) (*payment.QueryOrderResponse, error)
	Close(outTradeNo string) error
	VerifyNotification(body []byte, headers map[string]string) (*payment.PaymentNotification, error)
	Bill(date string) ([]payment.BillRecord, error)
	Refund(req *payment.RefundRequest) (*payment.RefundResponse, error)
	QueryRefund(req *payment.RefundQueryRequest) (*payment.RefundResponse, error)
}

// openMerchantGateway builds the gateway of a config whose orders call back to notifyURL. Tests
// replace it so no request leaves the machine.
var openMerchantGateway = openGatewayFor

func openGatewayFor(merchant *models.MerchantConfig, notifyURL string) (merchantGateway, error) {
	switch merchant.PayChannel {
	case models.PayChannelWeChat:
		config, err := wxpay.MerchantWxpayConfig(merchant)
		if err != nil {
			return nil, err
		}
		config.NotifyURL = notifyURL
		provider, err := wxpay.New(config)
		if err != nil {
			return nil, err
		}
		return providerGateway{provider}, nil
	case models.PayChannelAlipay:
		privateKey, err := openMerchantSecret(merchant.MerchantConfigID, "merchant_key", merchant.MerchantKey)
		if err != nil {
			return nil, err
		}
		provider, err := alipay.New(&payment.AlipayConfig{
			AppID: merchant.AppID, PrivateKey: privateKey, PublicKey: merchant.ChannelKey,
			NotifyURL: notifyURL, SellerID: merchant.MerchantID,
		})
		if err != nil {
			return nil, err
		}
		return providerGateway{provider}, nil
	case models.PayChannelAggregator:
		key, err := openMerchantSecret(merchant.MerchantConfigID, "merchant_key", merchant.MerchantKey)
		if err != nil {
			return nil, err
		}
		wallet := yungou.WalletWeChat
		if merchant.Wallet == models.WalletAlipay {
			wallet = yungou.WalletAlipay
		}
		return yungouGateway{client: yungou.New(merchant.MerchantID, key), wallet: wallet, notifyURL: notifyURL}, nil
	default:
		return nil, fmt.Errorf("merchant config %s has an unknown channel %q", merchant.MerchantConfigID, merchant.PayChannel)
	}
}

// providerGateway serves the direct channels through their payment providers.
type providerGateway struct {
	provider payment.Provider
}

func (g providerGateway) Create(req *payment.CreatePaymentRequest) (*payment.CreatePaymentResponse, error) {
	return g.provider.CreatePayment(req)
}

func (g providerGateway) Query(outTradeNo string) (*payment.QueryOrderResponse, error) {
	return g.provider.QueryOrder(&payment.QueryOrderRequest{OrderNo: outTradeNo})
}

func (g providerGateway) Close(outTradeNo string) error {
	return g.provider.CloseOrder(outTradeNo)
}

func (g providerGateway) VerifyNotification(body []byte, headers map[string]string) (*payment.PaymentNotification, error) {
	return g.provider.VerifyNotification(body, headers)
}

func (g providerGateway) Bill(date string) ([]payment.BillRecord, error) {
	source, ok := g.provider.(payment.BillSource)
	if !ok {
		return nil, payment.NewPaymentError(payment.ErrCodeChannelNotSupport, g.provider.Code()+" hands over no trade bill")
	}
	return source.TradeBill(date)
}

func (g providerGateway) Refund(req *payment.RefundRequest) (*payment.RefundResponse, error) {
	return g.provider.Refund(req)
}

func (g providerGateway) QueryRefund(req *payment.RefundQueryRequest) (*payment.RefundResponse, error) {
	querier, ok := g.provider.(payment.RefundQuerier)
	if !ok {
		return nil, payment.NewPaymentError(payment.ErrCodeChannelNotSupport, g.provider.Code()+" cannot be asked about a refund")
	}
	return querier.QueryRefund(req)
}

// yungouGateway serves one wallet of a YunGouOS merchant number: scan-to-pay everywhere, and on a
// phone browser WeChat's mobile page or the Alipay payment link, which opens the Alipay app.
type yungouGateway struct {
	client    *yungou.Client
	wallet    string
	notifyURL string
}

func (g yungouGateway) Create(req *payment.CreatePaymentRequest) (*payment.CreatePaymentResponse, error) {
	switch req.PaymentType {
	case payment.PaymentTypeNative:
		link, err := g.client.NativePay(g.wallet, req.OrderNo, req.AmountMinor, req.Subject, g.notifyURL)
		if err != nil {
			return nil, err
		}
		return &payment.CreatePaymentResponse{QRCode: link, PaymentType: payment.PaymentTypeNative, ExpireAt: req.ExpireAt}, nil
	case payment.PaymentTypeH5:
		if g.wallet == yungou.WalletWeChat {
			page, err := g.client.WapPay(req.OrderNo, req.AmountMinor, req.Subject, g.notifyURL, req.ReturnURL)
			if err != nil {
				return nil, err
			}
			return &payment.CreatePaymentResponse{PayURL: page, PaymentType: payment.PaymentTypeH5, ExpireAt: req.ExpireAt}, nil
		}
		// The Alipay scan-to-pay link opens the Alipay app when tapped on a phone.
		link, err := g.client.NativePay(g.wallet, req.OrderNo, req.AmountMinor, req.Subject, g.notifyURL)
		if err != nil {
			return nil, err
		}
		return &payment.CreatePaymentResponse{PayURL: link, PaymentType: payment.PaymentTypeH5, ExpireAt: req.ExpireAt}, nil
	default:
		return nil, payment.NewPaymentError(payment.ErrCodeChannelNotSupport, "YunGouOS opens scan-to-pay and mobile orders only")
	}
}

func (g yungouGateway) Query(outTradeNo string) (*payment.QueryOrderResponse, error) {
	return g.client.QueryOrder(outTradeNo)
}

func (g yungouGateway) Close(outTradeNo string) error {
	return g.client.CloseOrder(g.wallet, outTradeNo)
}

func (g yungouGateway) VerifyNotification(body []byte, _ map[string]string) (*payment.PaymentNotification, error) {
	values, err := url.ParseQuery(string(body))
	if err != nil {
		return nil, payment.NewPaymentError(payment.ErrCodeResponseInvalid, "YunGouOS callback is not a form", err)
	}
	return g.client.VerifyNotify(values)
}

// Bill is not offered: YunGouOS settles in batches and its statement cannot be matched line by
// line, so aggregator configs are not reconciled.
func (g yungouGateway) Bill(string) ([]payment.BillRecord, error) {
	return nil, payment.NewPaymentError(payment.ErrCodeChannelNotSupport, "YunGouOS bills are settlement statements, not trade lines")
}

func (g yungouGateway) Refund(req *payment.RefundRequest) (*payment.RefundResponse, error) {
	return g.client.RefundOrder(g.wallet, req.OrderNo, req.AmountMinor, req.RefundNo, req.Reason)
}

// QueryRefund needs YunGouOS's own refund number; a refund whose submission never brought one back
// cannot be asked about, which comes back as ErrCodeChannelNotSupport.
func (g yungouGateway) QueryRefund(req *payment.RefundQueryRequest) (*payment.RefundResponse, error) {
	if req.ChannelRefundNo == "" {
		return nil, payment.NewPaymentError(payment.ErrCodeChannelNotSupport, "YunGouOS answers about a refund only by its own refund number")
	}
	return g.client.RefundResult(g.wallet, req.ChannelRefundNo)
}
