package wxpay

import (
	"encoding/json"
	"fmt"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/payment"
)

// MerchantWxpayConfig opens a WeChat Pay merchant config into the provider config: the merchant
// private key and the APIv3 key are decrypted, and the verification side is the WeChat Pay
// public key or the stored platform certificates, by the config's verify mode.
func MerchantWxpayConfig(merchant *models.MerchantConfig) (*payment.WxpayConfig, error) {
	if merchant.PayChannel != models.PayChannelWeChat {
		return nil, fmt.Errorf("merchant config %s is not WeChat Pay", merchant.MerchantConfigID)
	}
	privateKey, err := openSecret(merchant.MerchantConfigID, "merchant_key", merchant.MerchantKey)
	if err != nil {
		return nil, fmt.Errorf("open merchant private key: %w", err)
	}
	apiV3Key, err := openSecret(merchant.MerchantConfigID, "api_v3_key", merchant.ApiV3Key)
	if err != nil {
		return nil, fmt.Errorf("open APIv3 key: %w", err)
	}
	config := &payment.WxpayConfig{
		AppID: merchant.AppID, MchID: merchant.MerchantID, APIV3Key: apiV3Key,
		PrivateKey: privateKey, SerialNo: merchant.MerchantKeySerial,
	}
	switch merchant.VerifyMode {
	case models.VerifyModePubKey:
		config.PublicKeyID, config.PublicKey = merchant.ChannelKeyID, merchant.ChannelKey
	case models.VerifyModePlatformCert:
		if merchant.ChannelKey != "" {
			if err := json.Unmarshal([]byte(merchant.ChannelKey), &config.PlatformCerts); err != nil {
				return nil, fmt.Errorf("read platform certificates: %w", err)
			}
		}
	default:
		return nil, fmt.Errorf("merchant config %s has no verify mode", merchant.MerchantConfigID)
	}
	return config, nil
}

// EncodePlatformCerts is the form MerchantConfig.ChannelKey keeps platform certificates in.
func EncodePlatformCerts(certs []payment.PlatformCert) (string, error) {
	data, err := json.Marshal(certs)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func openSecret(configID, column, ciphertext string) (string, error) {
	if ciphertext == "" {
		return "", nil
	}
	return kit.DecryptBoundKey(ciphertext, "merchant_config", configID, column)
}
