package services

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"unicode/utf8"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/payment"
	"hexlm/payment/alipay"
	"hexlm/payment/wxpay"
	"hexlm/payment/yungou"
)

// merchantTestResultMaxRunes fits the test_result column.
const merchantTestResultMaxRunes = 120

// merchantConnectionTest asks the channel for an order that cannot exist, using the config's own
// keys. It returns models.MerchantTestPass when the channel accepted the keys, otherwise the
// reason in words. Tests replace it so no request leaves the machine.
var merchantConnectionTest = testMerchantConnection

// merchantCertDownload fetches WeChat Pay platform certificates for a config in platform
// certificate mode and returns what ChannelKey stores. Tests replace it.
var merchantCertDownload = wxpay.DownloadChannelKey

// SetMerchantConnectionForTest replaces the connection test and the certificate download; the
// returned function restores them.
func SetMerchantConnectionForTest(test func(*models.MerchantConfig) string, download func(*payment.WxpayConfig) (string, error)) func() {
	oldTest, oldDownload := merchantConnectionTest, merchantCertDownload
	if test != nil {
		merchantConnectionTest = test
	}
	if download != nil {
		merchantCertDownload = download
	}
	return func() { merchantConnectionTest, merchantCertDownload = oldTest, oldDownload }
}

func testMerchantConnection(merchant *models.MerchantConfig) string {
	orderNo := "hxtest" + randomTestSuffix()
	var err error
	switch merchant.PayChannel {
	case models.PayChannelWeChat:
		var config *payment.WxpayConfig
		if config, err = wxpay.MerchantWxpayConfig(merchant); err == nil {
			var provider payment.Provider
			if provider, err = wxpay.New(config); err == nil {
				_, err = provider.QueryOrder(&payment.QueryOrderRequest{OrderNo: orderNo})
			}
		}
	case models.PayChannelAlipay:
		var privateKey string
		if privateKey, err = openMerchantSecret(merchant.MerchantKey); err == nil {
			var provider payment.Provider
			if provider, err = alipay.New(&payment.AlipayConfig{AppID: merchant.AppID, PrivateKey: privateKey, PublicKey: merchant.ChannelKey}); err == nil {
				_, err = provider.QueryOrder(&payment.QueryOrderRequest{OrderNo: orderNo})
			}
		}
	case models.PayChannelAggregator:
		var key string
		if key, err = openMerchantSecret(merchant.MerchantKey); err == nil {
			_, err = yungou.New(merchant.MerchantID, key).QueryOrder(orderNo)
		}
	default:
		return "不支持的渠道"
	}
	return merchantTestVerdict(merchant.PayChannel, err)
}

// merchantTestVerdict reads the answer to the made-up order. "No such order" means the channel
// accepted our signature and, for WeChat Pay and Alipay, that its signed answer checked out.
func merchantTestVerdict(channel string, err error) string {
	if err == nil || payment.GetErrorCode(err) == payment.ErrCodeOrderNotFound {
		return models.MerchantTestPass
	}
	var reason string
	switch payment.GetErrorCode(err) {
	case payment.ErrCodeSignFailed:
		reason = map[string]string{
			models.PayChannelWeChat:     "微信不认这套密钥：检查商户号、商户私钥与证书序列号",
			models.PayChannelAlipay:     "支付宝不认这套密钥：检查 AppID 与应用私钥",
			models.PayChannelAggregator: "云购不认这把支付密钥：检查商户号与支付密钥",
		}[channel]
	case payment.ErrCodeVerifyFailed:
		reason = map[string]string{
			models.PayChannelWeChat: "应答验签不过：检查微信支付公钥与公钥 ID，或平台证书",
			models.PayChannelAlipay: "应答验签不过：检查支付宝公钥",
		}[channel]
	case payment.ErrCodeConfigInvalid:
		reason = "密钥格式不对"
	}
	if reason == "" {
		reason = "渠道没有接受这次查询"
	}
	var paymentErr *payment.PaymentError
	if errors.As(err, &paymentErr) && paymentErr.Message != "" {
		reason += "（" + paymentErr.Message + "）"
	}
	return truncateRunes(reason, merchantTestResultMaxRunes)
}

// checkAlipayKeys builds an Alipay provider only to see that both keys parse.
func checkAlipayKeys(appID, privateKey, publicKey string) error {
	if _, err := alipay.New(&payment.AlipayConfig{AppID: appID, PrivateKey: privateKey, PublicKey: publicKey}); err != nil {
		return linePolicyInvalid("应用私钥或支付宝公钥格式不对")
	}
	return nil
}

func randomTestSuffix() string {
	buffer := make([]byte, 8)
	if _, err := rand.Read(buffer); err != nil {
		return "0000000000000000"
	}
	return hex.EncodeToString(buffer)
}

func openMerchantSecret(ciphertext string) (string, error) {
	if ciphertext == "" {
		return "", nil
	}
	return kit.DecryptKey(ciphertext)
}

func truncateRunes(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	return string([]rune(text)[:limit])
}
