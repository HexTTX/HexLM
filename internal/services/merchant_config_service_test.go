package services

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"strings"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/payment"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

var merchantTestNow = time.Date(2026, 10, 2, 12, 0, 0, 0, time.UTC)

const merchantTestAPIV3Key = "12345678901234567890123456789012"

func setupMerchantConfigServiceDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.MerchantConfig{}, &models.Purchase{}))
	return db
}

// stubMerchantConnection makes every test pass, counts the tests and serves a fixed certificate set.
func stubMerchantConnection(t *testing.T) *int {
	t.Helper()
	tests := 0
	restore := SetMerchantConnectionForTest(func(*models.MerchantConfig) string {
		tests++
		return models.MerchantTestPass
	}, func(*payment.WxpayConfig) (string, error) {
		return `[{"serial_no":"PLATFORM-1","certificate":"cert-pem","expire_at":"2031-04-01T00:00:00Z"}]`, nil
	})
	t.Cleanup(restore)
	return &tests
}

func rsaKeyPairPEM(t *testing.T) (string, string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	privateDER, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	publicDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	require.NoError(t, err)
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privateDER})),
		string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicDER}))
}

func strPtr(value string) *string { return &value }

func weChatInput(t *testing.T, merchantID string) MerchantConfigInput {
	privatePEM, publicPEM := rsaKeyPairPEM(t)
	return MerchantConfigInput{
		Name: "公司 A 微信", PayChannel: models.PayChannelWeChat, MerchantID: merchantID, AppID: "wx1234567890abcdef",
		MerchantKey: strPtr(privatePEM), MerchantKeySerial: "3775B6A45ACD5888", APIV3Key: strPtr(merchantTestAPIV3Key),
		VerifyMode: models.VerifyModePubKey, ChannelKeyID: "PUB_KEY_ID_0001", ChannelKey: publicPEM, Enabled: true,
	}
}

func requireInvalid(t *testing.T, err error, contains string) {
	t.Helper()
	var invalid *LinePolicyValidationError
	require.True(t, errors.As(err, &invalid), "want a validation error, got %v", err)
	require.Contains(t, invalid.Message, contains)
}

func TestMerchantConfigsKeepSecretsEncryptedAndReturnOnlyPublicKeys(t *testing.T) {
	db := setupMerchantConfigServiceDB(t)
	tests := stubMerchantConnection(t)
	service := NewMerchantConfigService(db)

	input := weChatInput(t, "1900000001")
	view, err := service.Create("owner-1", input, merchantTestNow)
	require.NoError(t, err)
	require.Regexp(t, `^mc-[1-9A-HJ-NP-Za-km-z]{4}-[1-9A-HJ-NP-Za-km-z]{4}$`, view.MerchantConfigID, "stored like version IDs")
	require.Equal(t, models.WalletWeChat, view.Wallet)
	require.Equal(t, strings.TrimSpace(input.ChannelKey), view.ChannelKey, "the WeChat Pay public key is public")
	require.True(t, view.MerchantKeySet)
	require.True(t, view.APIV3KeySet)
	require.Equal(t, "pass", view.TestStatus)
	require.Equal(t, 1, *tests, "a new config is tested once")

	var stored models.MerchantConfig
	require.NoError(t, db.First(&stored, "merchant_config_id = ?", view.MerchantConfigID).Error)
	require.NotEqual(t, *input.MerchantKey, stored.MerchantKey)
	plain, err := kit.DecryptBoundKey(stored.MerchantKey, "merchant_config", stored.MerchantConfigID, "merchant_key")
	require.NoError(t, err)
	require.Equal(t, strings.TrimSpace(*input.MerchantKey), plain, "stored trimmed")
	_, crossColumnErr := kit.DecryptBoundKey(stored.MerchantKey, "merchant_config", stored.MerchantConfigID, "api_v3_key")
	require.Error(t, crossColumnErr, "merchant_key ciphertext must not open as api_v3_key")
	require.NotEqual(t, merchantTestAPIV3Key, stored.ApiV3Key)

	privatePEM, publicPEM := rsaKeyPairPEM(t)
	alipay, err := service.Create("owner-1", MerchantConfigInput{
		Name: "支付宝", PayChannel: models.PayChannelAlipay, MerchantID: "2088000000000001", AppID: "2021000000000001",
		MerchantKey: strPtr(privatePEM), ChannelKey: publicPEM, Enabled: true,
	}, merchantTestNow)
	require.NoError(t, err)
	require.Equal(t, strings.TrimSpace(publicPEM), alipay.ChannelKey, "the Alipay public key is public")

	aggregator, err := service.Create("owner-1", MerchantConfigInput{
		Name: "云购微信", PayChannel: models.PayChannelAggregator, Wallet: models.WalletWeChat, MerchantID: "1500000001",
		AppID: "ignored", MerchantKey: strPtr("pay-key"), Enabled: true,
	}, merchantTestNow)
	require.NoError(t, err)
	require.Empty(t, aggregator.ChannelKey, "the aggregator key is a secret")
	require.Empty(t, aggregator.AppID)
	var storedAggregator models.MerchantConfig
	require.NoError(t, db.First(&storedAggregator, "merchant_config_id = ?", aggregator.MerchantConfigID).Error)
	require.Equal(t, storedAggregator.MerchantKey, storedAggregator.ChannelKey, "one key signs and checks")
}

func TestMerchantConfigsCheckEachChannelsFields(t *testing.T) {
	db := setupMerchantConfigServiceDB(t)
	stubMerchantConnection(t)
	service := NewMerchantConfigService(db)

	for _, tc := range []struct {
		edit func(*MerchantConfigInput)
		want string
	}{
		{func(in *MerchantConfigInput) { in.Name = "" }, "名称必填"},
		{func(in *MerchantConfigInput) { in.PayChannel = "UnionPay" }, "渠道只能是"},
		{func(in *MerchantConfigInput) { in.MerchantID = "has space" }, "商户号"},
		{func(in *MerchantConfigInput) { in.AppID = "" }, "AppID"},
		{func(in *MerchantConfigInput) { in.MerchantKey = nil }, "商户私钥"},
		{func(in *MerchantConfigInput) { in.MerchantKey = strPtr("not a key") }, "商户私钥不是有效"},
		{func(in *MerchantConfigInput) { in.APIV3Key = strPtr("short") }, "32 位"},
		{func(in *MerchantConfigInput) { in.MerchantKeySerial = "" }, "证书序列号"},
		{func(in *MerchantConfigInput) { in.VerifyMode = "" }, "验签方式"},
		{func(in *MerchantConfigInput) { in.ChannelKeyID = "0001" }, "PUB_KEY_ID_"},
		{func(in *MerchantConfigInput) { in.ChannelKey = "not a key" }, "微信支付公钥"},
		{func(in *MerchantConfigInput) { cap := int64(0); in.DailyCapMinor = &cap }, "每日上限"},
	} {
		input := weChatInput(t, "1900000002")
		tc.edit(&input)
		_, err := service.Create("owner-1", input, merchantTestNow)
		requireInvalid(t, err, tc.want)
	}
	_, err := service.Create("owner-1", MerchantConfigInput{
		Name: "云购", PayChannel: models.PayChannelAggregator, MerchantID: "1500000001", MerchantKey: strPtr("k"), Enabled: true,
	}, merchantTestNow)
	requireInvalid(t, err, "云购聚合要选")

	_, err = service.Create("owner-1", weChatInput(t, "1900000003"), merchantTestNow)
	require.NoError(t, err)
	_, err = service.Create("owner-1", weChatInput(t, "1900000003"), merchantTestNow)
	require.ErrorIs(t, err, ErrMerchantConfigTaken)
	_, err = service.Create("owner-2", weChatInput(t, "1900000003"), merchantTestNow)
	require.NoError(t, err, "another owner may hold the same merchant number")
}

func TestPlatformCertModeDownloadsOnSaveOrDoesNotSave(t *testing.T) {
	db := setupMerchantConfigServiceDB(t)
	stubMerchantConnection(t)
	service := NewMerchantConfigService(db)

	input := weChatInput(t, "1900000004")
	input.VerifyMode, input.ChannelKeyID, input.ChannelKey = models.VerifyModePlatformCert, "", ""
	view, err := service.Create("owner-1", input, merchantTestNow)
	require.NoError(t, err)
	require.Len(t, view.PlatformCerts, 1)
	require.Equal(t, "PLATFORM-1", view.PlatformCerts[0].SerialNo)
	require.Empty(t, view.ChannelKey, "certificates are listed, not returned as a key")

	restore := SetMerchantConnectionForTest(nil, func(*payment.WxpayConfig) (string, error) {
		return "", errors.New("unexpected status code: 401")
	})
	defer restore()
	_, err = service.Create("owner-1", func() MerchantConfigInput {
		in := weChatInput(t, "1900000005")
		in.VerifyMode, in.ChannelKeyID, in.ChannelKey = models.VerifyModePlatformCert, "", ""
		return in
	}(), merchantTestNow)
	requireInvalid(t, err, "平台证书下载不成")
	var count int64
	require.NoError(t, db.Model(&models.MerchantConfig{}).Where("merchant_id = ?", "1900000005").Count(&count).Error)
	require.Zero(t, count)
}

func TestOneDefaultPerChannelAndWalletAndNeverADisabledOne(t *testing.T) {
	db := setupMerchantConfigServiceDB(t)
	stubMerchantConnection(t)
	service := NewMerchantConfigService(db)

	first := weChatInput(t, "1900000006")
	first.IsDefault = true
	a, err := service.Create("owner-1", first, merchantTestNow)
	require.NoError(t, err)
	second := weChatInput(t, "1900000007")
	second.IsDefault = true
	b, err := service.Create("owner-1", second, merchantTestNow)
	require.NoError(t, err)
	require.True(t, b.IsDefault)
	a, err = service.Get("owner-1", a.MerchantConfigID)
	require.NoError(t, err)
	require.False(t, a.IsDefault, "setting a new default clears the old one")

	disabled := weChatInput(t, "1900000008")
	disabled.IsDefault, disabled.Enabled = true, false
	c, err := service.Create("owner-1", disabled, merchantTestNow)
	require.NoError(t, err)
	require.False(t, c.IsDefault)
	b, err = service.Get("owner-1", b.MerchantConfigID)
	require.NoError(t, err)
	require.True(t, b.IsDefault, "a disabled config takes nobody's default")
}

func TestUpdateKeepsIdentityAndStoredSecretsAndRetestsChangedKeys(t *testing.T) {
	db := setupMerchantConfigServiceDB(t)
	tests := stubMerchantConnection(t)
	service := NewMerchantConfigService(db)

	created, err := service.Create("owner-1", weChatInput(t, "1900000009"), merchantTestNow)
	require.NoError(t, err)
	var before models.MerchantConfig
	require.NoError(t, db.First(&before, "merchant_config_id = ?", created.MerchantConfigID).Error)

	input := weChatInput(t, "changed")
	input.Name, input.MerchantKey, input.APIV3Key = "改名了", nil, strPtr("")
	input.ChannelKey, input.ChannelKeyID = created.ChannelKey, created.ChannelKeyID
	cap := int64(500000)
	input.DailyCapMinor = &cap
	view, err := service.Update("owner-1", created.MerchantConfigID, input, merchantTestNow.Add(time.Hour))
	require.NoError(t, err)
	require.Equal(t, "改名了", view.Name)
	require.Equal(t, "1900000009", view.MerchantID, "the merchant number never changes")
	require.EqualValues(t, 500000, *view.DailyCapMinor)
	require.Equal(t, 1, *tests, "nothing that signs or checks changed, so no retest")
	var after models.MerchantConfig
	require.NoError(t, db.First(&after, "merchant_config_id = ?", created.MerchantConfigID).Error)
	require.Equal(t, before.MerchantKey, after.MerchantKey)
	require.Equal(t, before.ApiV3Key, after.ApiV3Key)

	privatePEM, _ := rsaKeyPairPEM(t)
	input.MerchantKey = &privatePEM
	_, err = service.Update("owner-1", created.MerchantConfigID, input, merchantTestNow.Add(2*time.Hour))
	require.NoError(t, err)
	require.Equal(t, 2, *tests, "a new private key is tested again")

	_, err = service.Update("owner-2", created.MerchantConfigID, input, merchantTestNow)
	require.ErrorIs(t, err, ErrMerchantConfigNotFound)
}

func TestConfigsThatTookMoneyOrArePickedOnlyDisable(t *testing.T) {
	db := setupMerchantConfigServiceDB(t)
	stubMerchantConnection(t)
	service := NewMerchantConfigService(db)
	require.NoError(t, db.Create(&models.App{AppID: "line-1", UserID: "owner-1", Name: "绘图工坊"}).Error)

	paid, err := service.Create("owner-1", weChatInput(t, "1900000010"), merchantTestNow)
	require.NoError(t, err)
	purchase := models.Purchase{AppID: "line-1", Channel: models.PurchaseChannelStore, ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth,
		AmountMinor: 2990, Status: models.PurchaseStatusPaid, MerchantConfigID: &paid.MerchantConfigID}
	PreparePurchase(&purchase, merchantTestNow)
	require.NoError(t, db.Create(&purchase).Error)
	_, err = service.Delete("owner-1", paid.MerchantConfigID)
	require.ErrorIs(t, err, ErrMerchantConfigInUse)

	picked, err := service.Create("owner-1", weChatInput(t, "1900000011"), merchantTestNow)
	require.NoError(t, err)
	_, err = service.SetPayRef("owner-1", "line-1", models.WalletWeChat, picked.MerchantConfigID)
	require.NoError(t, err)
	view, err := service.Get("owner-1", picked.MerchantConfigID)
	require.NoError(t, err)
	require.Equal(t, []PayRefLine{{AppID: "line-1", Name: "绘图工坊"}}, view.PickedBy)
	_, err = service.Delete("owner-1", picked.MerchantConfigID)
	require.ErrorIs(t, err, ErrMerchantConfigInUse)

	unused, err := service.Create("owner-1", weChatInput(t, "1900000012"), merchantTestNow)
	require.NoError(t, err)
	_, err = service.Delete("owner-1", unused.MerchantConfigID)
	require.NoError(t, err)
	_, err = service.Get("owner-1", unused.MerchantConfigID)
	require.ErrorIs(t, err, ErrMerchantConfigNotFound)
}

func TestPayRefsFallBackFromADisabledPickToTheDefaults(t *testing.T) {
	db := setupMerchantConfigServiceDB(t)
	stubMerchantConnection(t)
	service := NewMerchantConfigService(db)
	require.NoError(t, db.Create(&models.App{AppID: "line-1", UserID: "owner-1", Name: "绘图工坊"}).Error)

	directDefault := weChatInput(t, "1900000013")
	directDefault.Name, directDefault.IsDefault = "直连默认", true
	direct, err := service.Create("owner-1", directDefault, merchantTestNow)
	require.NoError(t, err)
	aggregator, err := service.Create("owner-1", MerchantConfigInput{
		Name: "聚合默认", PayChannel: models.PayChannelAggregator, Wallet: models.WalletWeChat, MerchantID: "1500000001",
		MerchantKey: strPtr("pay-key"), IsDefault: true, Enabled: true,
	}, merchantTestNow)
	require.NoError(t, err)
	pickedInput := weChatInput(t, "1900000014")
	pickedInput.Name = "挑的那套"
	picked, err := service.Create("owner-1", pickedInput, merchantTestNow)
	require.NoError(t, err)

	item, err := service.SetPayRef("owner-1", "line-1", models.WalletWeChat, picked.MerchantConfigID)
	require.NoError(t, err)
	require.Equal(t, picked.MerchantConfigID, item.Wallets[models.WalletWeChat].EffectiveID)
	require.False(t, item.Wallets[models.WalletWeChat].Fallback)
	require.Empty(t, item.Wallets[models.WalletAlipay].EffectiveID, "no Alipay config: this wallet cannot be collected")

	disable := pickedInput
	disable.MerchantKey, disable.APIV3Key, disable.Enabled = nil, nil, false
	_, err = service.Update("owner-1", picked.MerchantConfigID, disable, merchantTestNow)
	require.NoError(t, err)
	items, err := service.PayRefs("owner-1")
	require.NoError(t, err)
	wallet := items[0].Wallets[models.WalletWeChat]
	require.True(t, wallet.PickedDisabled)
	require.True(t, wallet.Fallback)
	require.Equal(t, direct.MerchantConfigID, wallet.EffectiveID, "the direct default comes first")

	var app models.App
	require.NoError(t, db.First(&app, "app_id = ?", "line-1").Error)
	directDisable := directDefault
	directDisable.MerchantKey, directDisable.APIV3Key, directDisable.Enabled = nil, nil, false
	_, err = service.Update("owner-1", direct.MerchantConfigID, directDisable, merchantTestNow)
	require.NoError(t, err)
	effective, err := service.EffectiveMerchant(&app, models.WalletWeChat)
	require.NoError(t, err)
	require.Equal(t, aggregator.MerchantConfigID, effective.MerchantConfigID, "then the aggregator default")

	_, err = service.SetPayRef("owner-1", "line-1", models.WalletWeChat, picked.MerchantConfigID)
	requireInvalid(t, err, "停用的收款配置不能挑")
	_, err = service.SetPayRef("owner-1", "line-1", models.WalletAlipay, aggregator.MerchantConfigID)
	requireInvalid(t, err, "收的不是这种钱包")
	_, err = service.SetPayRef("owner-2", "line-1", models.WalletWeChat, "")
	require.ErrorIs(t, err, ErrPayRefLineNotFound)
	item, err = service.SetPayRef("owner-1", "line-1", models.WalletWeChat, "")
	require.NoError(t, err)
	require.Empty(t, item.Wallets[models.WalletWeChat].PickedID)
	require.NoError(t, db.First(&app, "app_id = ?", "line-1").Error)
	require.Empty(t, app.PayRefs, "no picks left, nothing stored")
}

func TestTestRecordsTheVerdictWithoutTouchingUpdatedAt(t *testing.T) {
	db := setupMerchantConfigServiceDB(t)
	stubMerchantConnection(t)
	service := NewMerchantConfigService(db)
	created, err := service.Create("owner-1", weChatInput(t, "1900000015"), merchantTestNow)
	require.NoError(t, err)

	restore := SetMerchantConnectionForTest(func(*models.MerchantConfig) string { return "微信不认这套密钥" }, nil)
	defer restore()
	view, err := service.Test("owner-1", created.MerchantConfigID, merchantTestNow.Add(time.Hour))
	require.NoError(t, err)
	require.Equal(t, "fail", view.TestStatus)
	require.Equal(t, "微信不认这套密钥", view.TestMessage)
	require.True(t, view.UpdatedAt.Equal(created.UpdatedAt), "a test is not an edit")
}

func TestMerchantTestVerdictReadsTheChannelAnswer(t *testing.T) {
	require.Equal(t, models.MerchantTestPass, merchantTestVerdict(models.PayChannelWeChat, payment.NewPaymentError(payment.ErrCodeOrderNotFound, "HTTP 404")))
	require.Contains(t, merchantTestVerdict(models.PayChannelWeChat, payment.NewPaymentError(payment.ErrCodeSignFailed, "HTTP 401")), "商户私钥与证书序列号")
	require.Contains(t, merchantTestVerdict(models.PayChannelAlipay, payment.NewPaymentError(payment.ErrCodeVerifyFailed, "bad sign")), "支付宝公钥")
	require.Contains(t, merchantTestVerdict(models.PayChannelAggregator, payment.NewPaymentError(payment.ErrCodeSignFailed, "签名错误")), "支付密钥")
	require.Contains(t, merchantTestVerdict(models.PayChannelWeChat, payment.NewPaymentError(payment.ErrCodeRequestFailed, "timeout")), "渠道没有接受这次查询（timeout）")
}
