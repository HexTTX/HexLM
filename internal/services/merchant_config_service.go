package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"
	"hexlm/payment"
	"hexlm/payment/wxpay"

	"gorm.io/gorm"
)

// Merchant config limits.
const (
	MerchantNameMaxChars    = 30
	merchantKeyMaxLen       = 8192
	merchantDailyCapMaxFen  = 10_000_000_000
	wechatAPIV3KeyLen       = 32
	wechatPublicKeyIDPrefix = "PUB_KEY_ID_"
)

var (
	// ErrMerchantConfigNotFound is returned for a config the owner does not have.
	ErrMerchantConfigNotFound = errors.New("merchant config not found")
	// ErrMerchantConfigTaken is returned when the owner already has this channel and merchant number.
	ErrMerchantConfigTaken = errors.New("merchant config already exists")
	// ErrMerchantConfigInUse is returned when deleting a config that took money or that a line picks.
	ErrMerchantConfigInUse = errors.New("merchant config is in use")
	// ErrPayRefLineNotFound is returned when the owner has no line with the given ID.
	ErrPayRefLineNotFound = errors.New("line not found")
)

var merchantTokenPattern = regexp.MustCompile(`^[A-Za-z0-9_\-.]{1,64}$`)

// MerchantConfigView is one merchant config as the console sees it; secrets never leave the server.
type MerchantConfigView struct {
	MerchantConfigID  string             `json:"merchant_config_id"`
	Name              string             `json:"name"`
	PayChannel        string             `json:"pay_channel"`
	Wallet            string             `json:"wallet"`
	MerchantID        string             `json:"merchant_id"`
	AppID             string             `json:"app_id"`
	VerifyMode        string             `json:"verify_mode"`
	MerchantKeySerial string             `json:"merchant_key_serial"`
	ChannelKeyID      string             `json:"channel_key_id"`
	ChannelKey        string             `json:"channel_key"`
	MerchantKeySet    bool               `json:"merchant_key_set"`
	APIV3KeySet       bool               `json:"api_v3_key_set"`
	PlatformCerts     []MerchantCertView `json:"platform_certs"`
	IsDefault         bool               `json:"is_default"`
	Status            string             `json:"status"`
	DailyCapMinor     *int64             `json:"daily_cap_minor"`
	TestStatus        string             `json:"test_status"`
	TestMessage       string             `json:"test_message"`
	TestedAt          *time.Time         `json:"tested_at"`
	Used              bool               `json:"used"`
	PickedBy          []PayRefLine       `json:"picked_by"`
	UpdatedAt         time.Time          `json:"updated_at"`
}

// MerchantCertView is a downloaded WeChat Pay platform certificate.
type MerchantCertView struct {
	SerialNo string     `json:"serial_no"`
	ExpireAt *time.Time `json:"expire_at"`
}

// PayRefLine names a line in pay ref answers.
type PayRefLine struct {
	AppID string `json:"app_id"`
	Name  string `json:"name"`
}

// MerchantConfigInput is what the console sends. On update the channel, wallet, merchant number
// and AppID are kept from the stored row, and a nil or empty secret keeps the stored one.
type MerchantConfigInput struct {
	Name              string
	PayChannel        string
	Wallet            string
	MerchantID        string
	AppID             string
	MerchantKey       *string
	MerchantKeySerial string
	APIV3Key          *string
	VerifyMode        string
	ChannelKeyID      string
	ChannelKey        string
	DailyCapMinor     *int64
	IsDefault         bool
	Enabled           bool
}

// PayRefWallet is how one wallet of a line is collected right now.
type PayRefWallet struct {
	PickedID       string `json:"picked_id"`
	PickedName     string `json:"picked_name"`
	PickedDisabled bool   `json:"picked_disabled"`
	EffectiveID    string `json:"effective_id"`
	EffectiveName  string `json:"effective_name"`
	Fallback       bool   `json:"fallback"`
}

// PayRefItem is one line with the merchant config each wallet uses.
type PayRefItem struct {
	AppID   string                  `json:"app_id"`
	Name    string                  `json:"name"`
	Wallets map[string]PayRefWallet `json:"wallets"`
}

// MerchantConfigService keeps an owner's merchant configs and which one each line uses.
type MerchantConfigService struct {
	db *gorm.DB
}

// NewMerchantConfigService creates a merchant config store. A DB may be injected for tests.
func NewMerchantConfigService(db ...*gorm.DB) *MerchantConfigService {
	return &MerchantConfigService{db: selectServiceDB(db...)}
}

// List returns the owner's configs: WeChat wallet first, direct before aggregator, then by name.
func (s *MerchantConfigService) List(userID string) ([]MerchantConfigView, error) {
	var rows []models.MerchantConfig
	if err := s.db.Where("user_id = ?", userID).Find(&rows).Error; err != nil {
		return nil, err
	}
	slices.SortStableFunc(rows, func(a, b models.MerchantConfig) int {
		if wa, wb := slices.Index(models.Wallets, a.Wallet), slices.Index(models.Wallets, b.Wallet); wa != wb {
			return wa - wb
		}
		if da, db := a.PayChannel == models.PayChannelAggregator, b.PayChannel == models.PayChannelAggregator; da != db {
			if da {
				return 1
			}
			return -1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return s.views(userID, rows)
}

// Get returns one of the owner's configs.
func (s *MerchantConfigService) Get(userID, id string) (MerchantConfigView, error) {
	row, err := s.find(s.db, userID, id)
	if err != nil {
		return MerchantConfigView{}, err
	}
	views, err := s.views(userID, []models.MerchantConfig{*row})
	if err != nil {
		return MerchantConfigView{}, err
	}
	return views[0], nil
}

// Create adds a config, downloads WeChat Pay platform certificates when that mode is chosen and
// then tests the connection once; a failed test does not undo the save.
func (s *MerchantConfigService) Create(userID string, input MerchantConfigInput, now time.Time) (MerchantConfigView, error) {
	row := models.MerchantConfig{
		MerchantConfigID: kit.NewDevFriendlyID(models.MerchantConfigIDPrefix),
		UserID:           userID,
		CreatedAt:        now,
	}
	if err := applyMerchantIdentity(&row, input); err != nil {
		return MerchantConfigView{}, err
	}
	if err := applyMerchantInput(&row, input, true); err != nil {
		return MerchantConfigView{}, err
	}
	row.UpdatedAt = now
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var taken int64
		if err := tx.Model(&models.MerchantConfig{}).Where("user_id = ? AND pay_channel = ? AND merchant_id = ?",
			userID, row.PayChannel, row.MerchantID).Count(&taken).Error; err != nil {
			return err
		}
		if taken > 0 {
			return ErrMerchantConfigTaken
		}
		if err := clearOtherDefaults(tx, &row); err != nil {
			return err
		}
		return tx.Create(&row).Error
	})
	if err != nil {
		return MerchantConfigView{}, err
	}
	s.recordTest(&row, now)
	notifyMerchantChange(userID, "新建收款配置："+row.Name)
	return s.Get(userID, row.MerchantConfigID)
}

// Update changes a config. Keys and verification may be replaced; channel, wallet, merchant
// number and AppID stay as created. A config whose keys or verification changed is tested again.
func (s *MerchantConfigService) Update(userID, id string, input MerchantConfigInput, now time.Time) (MerchantConfigView, error) {
	var saved models.MerchantConfig
	retest := false
	err := s.db.Transaction(func(tx *gorm.DB) error {
		current, err := s.find(tx, userID, id)
		if err != nil {
			return err
		}
		row := *current
		if err := applyMerchantInput(&row, input, false); err != nil {
			return err
		}
		retest = row.MerchantKey != current.MerchantKey || row.ApiV3Key != current.ApiV3Key ||
			row.MerchantKeySerial != current.MerchantKeySerial || row.VerifyMode != current.VerifyMode ||
			row.ChannelKeyID != current.ChannelKeyID || (row.VerifyMode != models.VerifyModePlatformCert && row.ChannelKey != current.ChannelKey)
		row.UpdatedAt = now
		if err := clearOtherDefaults(tx, &row); err != nil {
			return err
		}
		if err := tx.Save(&row).Error; err != nil {
			return err
		}
		saved = row
		return nil
	})
	if err != nil {
		return MerchantConfigView{}, err
	}
	if retest {
		s.recordTest(&saved, now)
	}
	notifyMerchantChange(userID, "修改收款配置："+saved.Name)
	return s.Get(userID, saved.MerchantConfigID)
}

// Delete removes a config that never took money and that no line picks.
func (s *MerchantConfigService) Delete(userID, id string) (MerchantConfigView, error) {
	view, err := s.Get(userID, id)
	if err != nil {
		return MerchantConfigView{}, err
	}
	if view.Used || len(view.PickedBy) > 0 {
		return MerchantConfigView{}, ErrMerchantConfigInUse
	}
	if err := s.db.Where("merchant_config_id = ? AND user_id = ?", id, userID).Delete(&models.MerchantConfig{}).Error; err != nil {
		return MerchantConfigView{}, err
	}
	notifyMerchantChange(userID, "删除收款配置："+view.Name)
	return view, nil
}

// Test asks the channel once with the config's keys and records the result.
func (s *MerchantConfigService) Test(userID, id string, now time.Time) (MerchantConfigView, error) {
	row, err := s.find(s.db, userID, id)
	if err != nil {
		return MerchantConfigView{}, err
	}
	s.recordTest(row, now)
	return s.Get(userID, id)
}

// recordTest runs the connection test and stores its result without touching UpdatedAt: a test
// is not an edit of the config.
func (s *MerchantConfigService) recordTest(row *models.MerchantConfig, now time.Time) {
	result := merchantConnectionTest(row)
	if err := s.db.Model(&models.MerchantConfig{}).Where("merchant_config_id = ?", row.MerchantConfigID).
		UpdateColumns(map[string]any{"test_result": result, "tested_at": now}).Error; err != nil && kit.SugaredLogger != nil {
		kit.SugaredLogger.Warnf("failed to store the test result of merchant config %s: %v", row.MerchantConfigID, err)
	}
}

// PayRefs lists the owner's lines with the config each wallet uses right now.
func (s *MerchantConfigService) PayRefs(userID string) ([]PayRefItem, error) {
	var apps []models.App
	if err := s.db.Where(serviceUserIDScope, userID).Order("sort_order asc, created_at desc").Find(&apps).Error; err != nil {
		return nil, err
	}
	var configs []models.MerchantConfig
	if err := s.db.Where("user_id = ?", userID).Find(&configs).Error; err != nil {
		return nil, err
	}
	items := make([]PayRefItem, 0, len(apps))
	for i := range apps {
		items = append(items, payRefItem(&apps[i], configs))
	}
	return items, nil
}

// SetPayRef picks the config a line uses for a wallet; an empty ID goes back to the defaults.
// Only an enabled config of the owner with the same wallet can be picked.
func (s *MerchantConfigService) SetPayRef(userID, appID, wallet, configID string) (PayRefItem, error) {
	if !slices.Contains(models.Wallets, wallet) {
		return PayRefItem{}, linePolicyInvalid("钱包只能是微信或支付宝")
	}
	var app models.App
	err := s.db.Where("app_id = ?", appID).Where(serviceUserIDScope, userID).First(&app).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return PayRefItem{}, ErrPayRefLineNotFound
	}
	if err != nil {
		return PayRefItem{}, err
	}
	if configID != "" {
		config, err := s.find(s.db, userID, configID)
		if errors.Is(err, ErrMerchantConfigNotFound) {
			return PayRefItem{}, linePolicyInvalid("这套收款配置不存在")
		}
		if err != nil {
			return PayRefItem{}, err
		}
		if config.Wallet != wallet {
			return PayRefItem{}, linePolicyInvalid("这套收款配置收的不是这种钱包")
		}
		if config.Status != models.MerchantStatusEnabled {
			return PayRefItem{}, linePolicyInvalid("停用的收款配置不能挑")
		}
	}
	refs := parsePayRefs(app.PayRefs)
	if configID == "" {
		delete(refs, wallet)
	} else {
		refs[wallet] = configID
	}
	encoded, err := encodePayRefs(refs)
	if err != nil {
		return PayRefItem{}, err
	}
	if err := s.db.Model(&models.App{}).Where("app_id = ?", appID).UpdateColumn("pay_refs", encoded).Error; err != nil {
		return PayRefItem{}, err
	}
	app.PayRefs = encoded
	notifyMerchantChange(userID, fmt.Sprintf("修改软件线 %s 的收款配置挑用", app.Name))
	var configs []models.MerchantConfig
	if err := s.db.Where("user_id = ?", userID).Find(&configs).Error; err != nil {
		return PayRefItem{}, err
	}
	return payRefItem(&app, configs), nil
}

// EffectiveMerchant returns the config a line collects a wallet with right now, or nil when the
// line cannot collect that wallet.
func (s *MerchantConfigService) EffectiveMerchant(app *models.App, wallet string) (*models.MerchantConfig, error) {
	var configs []models.MerchantConfig
	if err := s.db.Where("user_id = ? AND wallet = ?", app.UserID, wallet).Find(&configs).Error; err != nil {
		return nil, err
	}
	id := effectiveMerchantID(parsePayRefs(app.PayRefs)[wallet], wallet, configs)
	for i := range configs {
		if configs[i].MerchantConfigID == id {
			return &configs[i], nil
		}
	}
	return nil, nil
}

func (s *MerchantConfigService) find(db *gorm.DB, userID, id string) (*models.MerchantConfig, error) {
	var row models.MerchantConfig
	err := db.Where("merchant_config_id = ? AND user_id = ?", id, userID).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrMerchantConfigNotFound
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// views adds what the list needs beyond the row: whether money went through it and which lines pick it.
func (s *MerchantConfigService) views(userID string, rows []models.MerchantConfig) ([]MerchantConfigView, error) {
	ids := make([]string, 0, len(rows))
	for i := range rows {
		ids = append(ids, rows[i].MerchantConfigID)
	}
	used := map[string]bool{}
	if len(ids) > 0 {
		var usedIDs []string
		if err := s.db.Model(&models.Purchase{}).Where("merchant_config_id IN ?", ids).Distinct().Pluck("merchant_config_id", &usedIDs).Error; err != nil {
			return nil, err
		}
		for _, id := range usedIDs {
			used[id] = true
		}
	}
	var apps []models.App
	if err := s.db.Where(serviceUserIDScope, userID).Where("pay_refs <> ''").Order("sort_order asc, created_at desc").Find(&apps).Error; err != nil {
		return nil, err
	}
	pickedBy := map[string][]PayRefLine{}
	for i := range apps {
		for _, id := range parsePayRefs(apps[i].PayRefs) {
			pickedBy[id] = append(pickedBy[id], PayRefLine{AppID: apps[i].AppID, Name: apps[i].Name})
		}
	}
	views := make([]MerchantConfigView, 0, len(rows))
	for i := range rows {
		view := merchantConfigView(&rows[i])
		view.Used = used[rows[i].MerchantConfigID]
		view.PickedBy = pickedBy[rows[i].MerchantConfigID]
		if view.PickedBy == nil {
			view.PickedBy = []PayRefLine{}
		}
		views = append(views, view)
	}
	return views, nil
}

func merchantConfigView(row *models.MerchantConfig) MerchantConfigView {
	view := MerchantConfigView{
		MerchantConfigID: row.MerchantConfigID, Name: row.Name, PayChannel: row.PayChannel, Wallet: row.Wallet,
		MerchantID: row.MerchantID, AppID: row.AppID, VerifyMode: row.VerifyMode, MerchantKeySerial: row.MerchantKeySerial,
		ChannelKeyID: row.ChannelKeyID, MerchantKeySet: row.MerchantKey != "", APIV3KeySet: row.ApiV3Key != "",
		PlatformCerts: []MerchantCertView{}, IsDefault: row.IsDefault, Status: row.Status, DailyCapMinor: row.DailyCapMinor,
		TestedAt: row.TestedAt, UpdatedAt: row.UpdatedAt,
	}
	// Only public keys go back to the console: the WeChat Pay public key and the Alipay public key.
	if row.VerifyMode == models.VerifyModePubKey || row.PayChannel == models.PayChannelAlipay {
		view.ChannelKey = row.ChannelKey
	}
	if row.VerifyMode == models.VerifyModePlatformCert && row.ChannelKey != "" {
		var certs []payment.PlatformCert
		if json.Unmarshal([]byte(row.ChannelKey), &certs) == nil {
			for _, cert := range certs {
				view.PlatformCerts = append(view.PlatformCerts, MerchantCertView{SerialNo: cert.SerialNo, ExpireAt: cert.ExpireAt})
			}
		}
	}
	switch {
	case row.TestedAt == nil:
		view.TestStatus = "untested"
	case row.TestResult == models.MerchantTestPass:
		view.TestStatus = "pass"
	default:
		view.TestStatus, view.TestMessage = "fail", row.TestResult
	}
	return view
}

// applyMerchantIdentity sets what never changes after creation.
func applyMerchantIdentity(row *models.MerchantConfig, input MerchantConfigInput) error {
	row.PayChannel = input.PayChannel
	switch input.PayChannel {
	case models.PayChannelWeChat, models.PayChannelAlipay:
		row.Wallet = input.PayChannel
	case models.PayChannelAggregator:
		if !slices.Contains(models.Wallets, input.Wallet) {
			return linePolicyInvalid("云购聚合要选收微信还是支付宝")
		}
		row.Wallet = input.Wallet
	default:
		return linePolicyInvalid("渠道只能是微信直连、支付宝直连或云购聚合")
	}
	row.MerchantID = strings.TrimSpace(input.MerchantID)
	if !merchantTokenPattern.MatchString(row.MerchantID) {
		return linePolicyInvalid("商户号必填，只用字母、数字与下划线，最多 64 位")
	}
	row.AppID = strings.TrimSpace(input.AppID)
	if row.PayChannel == models.PayChannelAggregator {
		row.AppID = ""
	} else if !merchantTokenPattern.MatchString(row.AppID) {
		return linePolicyInvalid("AppID 必填，最多 64 位")
	}
	return nil
}

// applyMerchantInput sets everything that may change and checks that the keys fit the channel.
func applyMerchantInput(row *models.MerchantConfig, input MerchantConfigInput, creating bool) error {
	name := strings.TrimSpace(input.Name)
	if name == "" || utf8.RuneCountInString(name) > MerchantNameMaxChars {
		return linePolicyInvalid(fmt.Sprintf("名称必填，最多 %d 个字", MerchantNameMaxChars))
	}
	row.Name = name
	if input.DailyCapMinor != nil && (*input.DailyCapMinor < 1 || *input.DailyCapMinor > merchantDailyCapMaxFen) {
		return linePolicyInvalid("每日上限要在 0.01 到 1 亿元之间，空着不限")
	}
	row.DailyCapMinor = input.DailyCapMinor
	row.Status = models.MerchantStatusDisabled
	if input.Enabled {
		row.Status = models.MerchantStatusEnabled
	}
	// A disabled config is never a default.
	row.IsDefault = input.IsDefault && input.Enabled

	merchantKey, err := merchantSecretInput(input.MerchantKey)
	if err != nil {
		return err
	}
	if creating && merchantKey == "" {
		return linePolicyInvalid(map[string]string{
			models.PayChannelWeChat:     "请填写商户私钥",
			models.PayChannelAlipay:     "请填写应用私钥",
			models.PayChannelAggregator: "请填写支付密钥",
		}[row.PayChannel])
	}
	switch row.PayChannel {
	case models.PayChannelWeChat:
		return applyWeChatKeys(row, input, merchantKey, creating)
	case models.PayChannelAlipay:
		return applyAlipayKeys(row, input, merchantKey)
	default:
		if merchantKey != "" {
			encrypted, err := kit.EncryptBoundKey(merchantKey, "merchant_config", row.MerchantConfigID, "merchant_key")
			if err != nil {
				return err
			}
			// The aggregator signs and checks with one key, kept in both columns.
			row.MerchantKey, row.ChannelKey = encrypted, encrypted
		}
		row.MerchantKeySerial, row.ApiV3Key, row.VerifyMode, row.ChannelKeyID = "", "", "", ""
		return nil
	}
}

func applyWeChatKeys(row *models.MerchantConfig, input MerchantConfigInput, merchantKey string, creating bool) error {
	apiV3Key, err := merchantSecretInput(input.APIV3Key)
	if err != nil {
		return err
	}
	if creating && apiV3Key == "" {
		return linePolicyInvalid("请填写 APIv3 密钥")
	}
	if apiV3Key != "" && len(apiV3Key) != wechatAPIV3KeyLen {
		return linePolicyInvalid("APIv3 密钥是 32 位")
	}
	row.MerchantKeySerial = strings.TrimSpace(input.MerchantKeySerial)
	if !merchantTokenPattern.MatchString(row.MerchantKeySerial) {
		return linePolicyInvalid("请填写商户证书序列号")
	}
	keyChanged := merchantKey != "" || apiV3Key != ""
	if merchantKey != "" {
		if _, err := wxpay.New(&payment.WxpayConfig{AppID: row.AppID, MchID: row.MerchantID, APIV3Key: "x", PrivateKey: merchantKey}); err != nil {
			return linePolicyInvalid("商户私钥不是有效的 PEM 私钥")
		}
		if row.MerchantKey, err = kit.EncryptBoundKey(merchantKey, "merchant_config", row.MerchantConfigID, "merchant_key"); err != nil {
			return err
		}
	}
	if apiV3Key != "" {
		if row.ApiV3Key, err = kit.EncryptBoundKey(apiV3Key, "merchant_config", row.MerchantConfigID, "api_v3_key"); err != nil {
			return err
		}
	}
	switch input.VerifyMode {
	case models.VerifyModePubKey:
		keyID, publicKey := strings.TrimSpace(input.ChannelKeyID), strings.TrimSpace(input.ChannelKey)
		if !strings.HasPrefix(keyID, wechatPublicKeyIDPrefix) || len(keyID) > 64 {
			return linePolicyInvalid("公钥 ID 以 PUB_KEY_ID_ 开头")
		}
		if _, err := wxpay.ParsePublicKey(publicKey); err != nil || len(publicKey) > merchantKeyMaxLen {
			return linePolicyInvalid("微信支付公钥不是有效的 PEM 公钥")
		}
		row.VerifyMode, row.ChannelKeyID, row.ChannelKey = models.VerifyModePubKey, keyID, publicKey
	case models.VerifyModePlatformCert:
		// Certificates are downloaded with the config's own keys on a switch or a key change.
		if row.VerifyMode != models.VerifyModePlatformCert || keyChanged || row.ChannelKey == "" {
			row.VerifyMode, row.ChannelKeyID = models.VerifyModePlatformCert, ""
			config, err := wxpay.MerchantWxpayConfig(row)
			if err != nil {
				return err
			}
			config.PlatformCerts = nil
			channelKey, err := merchantCertDownload(config)
			if err != nil {
				return linePolicyInvalid("平台证书下载不成：" + truncateRunes(err.Error(), 80))
			}
			row.ChannelKey = channelKey
		}
	default:
		return linePolicyInvalid("验签方式只能是微信支付公钥或平台证书")
	}
	return nil
}

func applyAlipayKeys(row *models.MerchantConfig, input MerchantConfigInput, merchantKey string) error {
	publicKey := strings.TrimSpace(input.ChannelKey)
	if publicKey == "" || len(publicKey) > merchantKeyMaxLen {
		return linePolicyInvalid("请填写支付宝公钥")
	}
	if merchantKey != "" {
		encrypted, err := kit.EncryptBoundKey(merchantKey, "merchant_config", row.MerchantConfigID, "merchant_key")
		if err != nil {
			return err
		}
		row.MerchantKey = encrypted
	}
	privateKey, err := openMerchantSecret(row.MerchantConfigID, "merchant_key", row.MerchantKey)
	if err != nil {
		return err
	}
	if err := checkAlipayKeys(row.AppID, privateKey, publicKey); err != nil {
		return err
	}
	row.ChannelKey = publicKey
	row.MerchantKeySerial, row.ApiV3Key, row.VerifyMode, row.ChannelKeyID = "", "", "", ""
	return nil
}

func merchantSecretInput(value *string) (string, error) {
	if value == nil {
		return "", nil
	}
	trimmed := strings.TrimSpace(*value)
	if len(trimmed) > merchantKeyMaxLen {
		return "", linePolicyInvalid("密钥太长")
	}
	return trimmed, nil
}

// clearOtherDefaults keeps at most one default per owner, channel and wallet.
func clearOtherDefaults(tx *gorm.DB, row *models.MerchantConfig) error {
	if !row.IsDefault {
		return nil
	}
	query := tx.Model(&models.MerchantConfig{}).Where("user_id = ? AND pay_channel = ? AND wallet = ? AND is_default = ?",
		row.UserID, row.PayChannel, row.Wallet, true)
	if row.MerchantConfigID != "" {
		query = query.Where("merchant_config_id <> ?", row.MerchantConfigID)
	}
	return query.UpdateColumn("is_default", false).Error
}

func parsePayRefs(text string) map[string]string {
	refs := map[string]string{}
	if text != "" {
		_ = json.Unmarshal([]byte(text), &refs)
	}
	return refs
}

func encodePayRefs(refs map[string]string) (string, error) {
	if len(refs) == 0 {
		return "", nil
	}
	data, err := json.Marshal(refs)
	return string(data), err
}

// effectiveMerchantID applies the fallback rule: the picked config while it is enabled, else the
// enabled direct default of the wallet, else the enabled aggregator default, else none.
func effectiveMerchantID(picked, wallet string, configs []models.MerchantConfig) string {
	for i := range configs {
		if configs[i].MerchantConfigID == picked && configs[i].Wallet == wallet && configs[i].Status == models.MerchantStatusEnabled {
			return picked
		}
	}
	for _, channel := range []string{wallet, models.PayChannelAggregator} {
		for i := range configs {
			c := &configs[i]
			if c.PayChannel == channel && c.Wallet == wallet && c.IsDefault && c.Status == models.MerchantStatusEnabled {
				return c.MerchantConfigID
			}
		}
	}
	return ""
}

func payRefItem(app *models.App, configs []models.MerchantConfig) PayRefItem {
	byID := make(map[string]*models.MerchantConfig, len(configs))
	for i := range configs {
		byID[configs[i].MerchantConfigID] = &configs[i]
	}
	refs := parsePayRefs(app.PayRefs)
	item := PayRefItem{AppID: app.AppID, Name: app.Name, Wallets: map[string]PayRefWallet{}}
	for _, wallet := range models.Wallets {
		entry := PayRefWallet{}
		if picked, ok := byID[refs[wallet]]; ok {
			entry.PickedID, entry.PickedName = picked.MerchantConfigID, picked.Name
			entry.PickedDisabled = picked.Status != models.MerchantStatusEnabled
		}
		entry.EffectiveID = effectiveMerchantID(entry.PickedID, wallet, configs)
		if effective, ok := byID[entry.EffectiveID]; ok {
			entry.EffectiveName = effective.Name
		}
		entry.Fallback = entry.PickedID != "" && entry.EffectiveID != entry.PickedID
		item.Wallets[wallet] = entry
	}
	return item
}

// notifyMerchantChange tells the owner through the alert channels: the merchant config is where a
// taken-over account would be emptied first.
func notifyMerchantChange(userID, detail string) {
	alert.SendEvent("payment.merchant_config_changed", alert.LevelWarning, "merchant_config:"+userID+":"+detail,
		"收款配置有变动", detail+"。不是你本人改的，请立即检查账号安全。",
		alert.Field{Key: "user_id", Value: userID})
}
