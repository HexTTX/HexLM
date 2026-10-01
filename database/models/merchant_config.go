package models

import "time"

// Payment channels a merchant config belongs to; the same values fill Purchase.PayChannel.
const (
	PayChannelWeChat     = "WeChat"
	PayChannelAlipay     = "Alipay"
	PayChannelAggregator = "Aggregator"
)

// Wallets a buyer pays with.
const (
	WalletWeChat = "WeChat"
	WalletAlipay = "Alipay"
)

// Wallets lists the wallets in the order pages show them.
var Wallets = []string{WalletWeChat, WalletAlipay}

// How a WeChat Pay config checks callbacks and responses.
const (
	VerifyModePubKey       = "PubKey"
	VerifyModePlatformCert = "PlatformCert"
)

// Merchant config states.
const (
	MerchantStatusEnabled  = "Enabled"
	MerchantStatusDisabled = "Disabled"
)

// MerchantTestPass is the test result of a config whose keys the channel accepted.
const MerchantTestPass = "Pass"

// MerchantConfigIDPrefix starts every merchant config ID; the ID shows up in callback URLs.
const MerchantConfigIDPrefix = "mc"

// MerchantConfig is one merchant number of an owner that buyers pay into; the platform only passes
// orders and callbacks through. PayChannel, Wallet, MerchantID and AppID never change once created,
// because refunds, queries and reconciliation of a purchase go through the config it was paid with.
// MerchantKey, ApiV3Key and an aggregator's ChannelKey are stored encrypted and never returned.
type MerchantConfig struct {
	MerchantConfigID string `gorm:"primaryKey;size:16;column:merchant_config_id" json:"merchant_config_id"`
	UserID           string `gorm:"size:36;not null;uniqueIndex:idx_merchant_configs_number,priority:1;index:idx_merchant_configs_owner_wallet,priority:1;column:user_id" json:"-"`
	Name             string `gorm:"size:120;not null;column:name" json:"name"`
	PayChannel       string `gorm:"size:16;not null;uniqueIndex:idx_merchant_configs_number,priority:2;column:pay_channel" json:"pay_channel"`
	Wallet           string `gorm:"size:16;not null;index:idx_merchant_configs_owner_wallet,priority:2;column:wallet" json:"wallet"`
	MerchantID       string `gorm:"size:64;not null;uniqueIndex:idx_merchant_configs_number,priority:3;column:merchant_id" json:"merchant_id"`
	AppID            string `gorm:"size:64;not null;default:'';column:app_id" json:"app_id"`
	// Signs requests: WeChat merchant private key, Alipay app private key or the aggregator pay key.
	MerchantKey string `gorm:"type:text;not null;column:merchant_key" json:"-"`
	// Checks callbacks and responses: the WeChat Pay public key, the downloaded WeChat platform
	// certificates (JSON), the Alipay public key, or the aggregator pay key again (encrypted).
	ChannelKey string `gorm:"type:text;not null;column:channel_key" json:"-"`
	// WeChat only: the serial of the merchant certificate sent with each signed request.
	MerchantKeySerial string `gorm:"size:64;not null;default:'';column:merchant_key_serial" json:"merchant_key_serial"`
	// WeChat only: the APIv3 key that opens callback and certificate payloads.
	ApiV3Key   string `gorm:"type:text;not null;column:api_v3_key" json:"-"`
	VerifyMode string `gorm:"size:16;not null;default:'';column:verify_mode" json:"verify_mode"`
	// WeChat PubKey mode only: the ID of the WeChat Pay public key, sent back as Wechatpay-Serial.
	ChannelKeyID string `gorm:"size:64;not null;default:'';column:channel_key_id" json:"channel_key_id"`
	// Unit: fen; nil means no daily cap.
	DailyCapMinor *int64 `gorm:"column:daily_cap_minor" json:"daily_cap_minor"`
	IsDefault     bool   `gorm:"not null;column:is_default" json:"is_default"`
	Status        string `gorm:"size:16;not null;column:status" json:"status"`
	// MerchantTestPass, or why the last test failed; empty with a nil TestedAt when never tested.
	TestResult string     `gorm:"size:255;not null;default:'';column:test_result" json:"test_result"`
	TestedAt   *time.Time `gorm:"column:tested_at" json:"tested_at"`
	CreatedAt  time.Time  `gorm:"not null;column:created_at" json:"created_at"`
	UpdatedAt  time.Time  `gorm:"not null;column:updated_at" json:"updated_at"`
}

// TableName returns the table of merchant configs.
func (MerchantConfig) TableName() string {
	return "merchant_configs"
}
