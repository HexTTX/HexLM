package services

import (
	"errors"
	"net/mail"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const senderSecretMaxLen = 512

// SenderProviders lists the providers of each channel, in the order the console offers them.
var SenderProviders = map[string][]string{
	models.SenderChannelEmail: {models.SenderProviderSMTP},
	models.SenderChannelSMS:   {models.SMSProviderAliyun, models.SMSProviderTencent, models.SMSProviderJuhe},
}

// ErrSenderConfigNotFound is returned when an owner has no sending service with the given ID.
var ErrSenderConfigNotFound = errors.New("sender config not found")

// SenderConfigView is one sending service as the console sees it; secrets never leave the server.
type SenderConfigView struct {
	ID          string    `json:"id"`
	Channel     string    `json:"channel"`
	Provider    string    `json:"provider"`
	Name        string    `json:"name"`
	SenderName  string    `json:"sender_name"`
	Endpoint    string    `json:"endpoint"`
	Port        string    `json:"port"`
	Account     string    `json:"account"`
	AccessKey   string    `json:"access_key_hint"`
	AccessSet   bool      `json:"access_key_set"`
	SecretSet   bool      `json:"secret_set"`
	TemplateID  string    `json:"template_id"`
	AppID       string    `json:"app_id"`
	Region      string    `json:"region"`
	TemplateVar string    `json:"template_var"`
	Enabled     bool      `json:"enabled"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// SenderConfigInput is what the console sends to create or update a sending service. A nil or
// empty AccessKey or Secret keeps the stored one.
type SenderConfigInput struct {
	Channel     string
	Provider    string
	Name        string
	SenderName  string
	Endpoint    string
	Port        string
	Account     string
	AccessKey   *string
	Secret      *string
	TemplateID  string
	AppID       string
	Region      string
	TemplateVar string
	Enabled     bool
}

// SenderConfigService reads and saves the sending services of one owner.
type SenderConfigService struct {
	db *gorm.DB
}

// NewSenderConfigService creates a sending service store. A DB may be injected for tests.
func NewSenderConfigService(db ...*gorm.DB) *SenderConfigService {
	return &SenderConfigService{db: selectServiceDB(db...)}
}

// ListSenderConfigs returns the owner's services, email first, oldest first within a channel.
func (s *SenderConfigService) ListSenderConfigs(userID string) ([]SenderConfigView, error) {
	var rows []models.SenderConfig
	if err := s.db.Where("user_id = ?", userID).Order("channel ASC, created_at ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	views := make([]SenderConfigView, 0, len(rows))
	for i := range rows {
		views = append(views, senderConfigView(&rows[i]))
	}
	return views, nil
}

// GetSenderConfig returns one of the owner's services.
func (s *SenderConfigService) GetSenderConfig(userID, id string) (SenderConfigView, error) {
	row, err := s.find(s.db, userID, id)
	if err != nil {
		return SenderConfigView{}, err
	}
	return senderConfigView(row), nil
}

// SaveSenderConfig creates a service when id is empty, otherwise updates it; channel and provider
// are fixed once created. Enabling one service disables the owner's other service on its channel.
func (s *SenderConfigService) SaveSenderConfig(userID, id string, input SenderConfigInput) (SenderConfigView, error) {
	var saved models.SenderConfig
	err := s.db.Transaction(func(tx *gorm.DB) error {
		row := models.SenderConfig{}
		isNew := id == ""
		if !isNew {
			current, err := s.find(tx, userID, id)
			if err != nil {
				return err
			}
			if input.Channel != current.Channel || input.Provider != current.Provider {
				return linePolicyInvalid("发信渠道和服务商创建后不能修改")
			}
			row = *current
		} else {
			row.ID, row.UserID = uuid.NewString(), userID
		}
		if err := applySenderConfigInput(&row, input); err != nil {
			return err
		}
		row.UpdatedBy = userID
		if row.Enabled {
			disable := tx.Model(&models.SenderConfig{}).Where("user_id = ? AND channel = ? AND enabled = ?", userID, row.Channel, true)
			if !isNew {
				disable = disable.Where("id <> ?", row.ID)
			}
			if err := disable.Update("enabled", false).Error; err != nil {
				return err
			}
		}
		if isNew {
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		} else if err := tx.Save(&row).Error; err != nil {
			return err
		}
		saved = row
		return nil
	})
	if err != nil {
		return SenderConfigView{}, err
	}
	return senderConfigView(&saved), nil
}

// DeleteSenderConfig removes one of the owner's services and reports what it removed.
func (s *SenderConfigService) DeleteSenderConfig(userID, id string) (SenderConfigView, error) {
	row, err := s.find(s.db, userID, id)
	if err != nil {
		return SenderConfigView{}, err
	}
	if err := s.db.Delete(&models.SenderConfig{}, "id = ?", row.ID).Error; err != nil {
		return SenderConfigView{}, err
	}
	return senderConfigView(row), nil
}

// DeliveryConfigs returns the owner's enabled service of a channel in the key/value form the
// senders read (email_smtp_host, sms_provider and so on), with secrets decrypted. It is empty
// when the owner has no enabled service on that channel.
func (s *SenderConfigService) DeliveryConfigs(userID, channel string) (map[string]string, error) {
	if strings.TrimSpace(userID) == "" {
		return map[string]string{}, nil
	}
	var row models.SenderConfig
	err := s.db.Where("user_id = ? AND channel = ? AND enabled = ?", userID, channel, true).Order("updated_at DESC").First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	return senderDeliveryMap(&row)
}

// EnabledSender returns the owner's enabled service of a channel with its sender key/value form,
// or a nil service when the owner has none enabled on that channel.
func (s *SenderConfigService) EnabledSender(userID, channel string) (*models.SenderConfig, map[string]string, error) {
	var row models.SenderConfig
	err := s.db.Where("user_id = ? AND channel = ? AND enabled = ?", userID, channel, true).Order("updated_at DESC").First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	values, err := senderDeliveryMap(&row)
	if err != nil {
		return nil, nil, err
	}
	return &row, values, nil
}

// EnabledChannels reports which channels the owner has a service enabled on.
func (s *SenderConfigService) EnabledChannels(userID string) (map[string]bool, error) {
	var channels []string
	if err := s.db.Model(&models.SenderConfig{}).Where("user_id = ? AND enabled = ?", userID, true).
		Distinct().Pluck("channel", &channels).Error; err != nil {
		return nil, err
	}
	enabled := make(map[string]bool, len(channels))
	for _, channel := range channels {
		enabled[channel] = true
	}
	return enabled, nil
}

// DeliveryConfigsByID returns one of the owner's services in the sender key/value form, enabled
// or not, so it can be tested before it is switched on.
func (s *SenderConfigService) DeliveryConfigsByID(userID, id string) (models.SenderConfig, map[string]string, error) {
	row, err := s.find(s.db, userID, id)
	if err != nil {
		return models.SenderConfig{}, nil, err
	}
	values, err := senderDeliveryMap(row)
	return *row, values, err
}

func (s *SenderConfigService) find(db *gorm.DB, userID, id string) (*models.SenderConfig, error) {
	var row models.SenderConfig
	err := db.Where("id = ? AND user_id = ?", id, userID).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrSenderConfigNotFound
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func applySenderConfigInput(row *models.SenderConfig, input SenderConfigInput) error {
	providers, ok := SenderProviders[input.Channel]
	if !ok {
		return linePolicyInvalid("发信渠道只能是邮件或短信")
	}
	if !slices.Contains(providers, input.Provider) {
		return linePolicyInvalid("不支持的服务商")
	}
	name := strings.TrimSpace(input.Name)
	if name == "" || utf8.RuneCountInString(name) > 50 {
		return linePolicyInvalid("配置名称必填，最长 50 个字")
	}
	accessKey, err := senderSecretInput(input.AccessKey, "Access Key")
	if err != nil {
		return err
	}
	secret, err := senderSecretInput(input.Secret, "密钥")
	if err != nil {
		return err
	}

	row.Channel, row.Provider, row.Name = input.Channel, input.Provider, name
	row.SenderName = strings.TrimSpace(input.SenderName)
	row.Endpoint = strings.TrimSpace(input.Endpoint)
	row.Port = strings.TrimSpace(input.Port)
	row.Account = strings.TrimSpace(input.Account)
	row.TemplateID = strings.TrimSpace(input.TemplateID)
	row.AppID = strings.TrimSpace(input.AppID)
	row.Region = strings.TrimSpace(input.Region)
	row.TemplateVar = strings.TrimSpace(input.TemplateVar)
	row.Enabled = input.Enabled
	if accessKey != "" {
		if row.AccessKey, err = kit.EncryptBoundKey(accessKey, "sender_config", row.ID, "access_key"); err != nil {
			return err
		}
	}
	if secret != "" {
		if row.Secret, err = kit.EncryptBoundKey(secret, "sender_config", row.ID, "secret"); err != nil {
			return err
		}
	}
	return validateSenderConfig(row)
}

func senderSecretInput(value *string, label string) (string, error) {
	if value == nil {
		return "", nil
	}
	trimmed := strings.TrimSpace(*value)
	if len(trimmed) > senderSecretMaxLen || strings.ContainsAny(trimmed, "\r\n") {
		return "", linePolicyInvalid(label + " 最长 512 位，且不能换行")
	}
	return trimmed, nil
}

// validateSenderConfig checks that a service has everything its provider needs to send, and
// that its targets are safe to reach.
func validateSenderConfig(row *models.SenderConfig) error {
	var missing []string
	need := func(value, label string) {
		if value == "" {
			missing = append(missing, label)
		}
	}
	values := senderKeyValues(row)
	switch row.Provider {
	case models.SenderProviderSMTP:
		need(row.Endpoint, "SMTP 服务器")
		need(row.Port, "端口")
		need(row.Account, "发件邮箱")
		need(row.Secret, "授权密码")
		if row.Account != "" {
			if _, err := mail.ParseAddress(row.Account); err != nil {
				return linePolicyInvalid("发件邮箱格式不正确")
			}
		}
		if err := ValidateSystemDeliveryConfig(models.SenderChannelEmail, values); err != nil {
			return linePolicyInvalid("SMTP 服务器或端口不可用")
		}
	case models.SMSProviderAliyun, models.SMSProviderTencent:
		need(row.AccessKey, "Access Key")
		need(row.Secret, "Secret Key")
		need(row.SenderName, "短信签名")
		need(row.TemplateID, "模板ID")
		if row.Provider == models.SMSProviderTencent {
			need(row.AppID, "短信应用 ID")
		}
	case models.SMSProviderJuhe:
		need(row.AccessKey, "接口 Key")
		need(row.TemplateID, "模板ID")
	}
	if len(missing) > 0 {
		return linePolicyInvalid("请填写：" + strings.Join(missing, "、"))
	}
	if row.Channel == models.SenderChannelSMS {
		if err := ValidateSystemDeliveryConfig(models.SenderChannelSMS, values); err != nil {
			return linePolicyInvalid("自定义 Endpoint 必须是可访问的 HTTPS 地址")
		}
	}
	return nil
}

// senderKeyValues maps the non-secret fields to the sender keys; secrets are added by the caller.
func senderKeyValues(row *models.SenderConfig) map[string]string {
	enabled := "false"
	if row.Enabled {
		enabled = "true"
	}
	if row.Channel == models.SenderChannelEmail {
		return map[string]string{
			models.ConfigEmailSMTPHost: row.Endpoint,
			models.ConfigEmailSMTPPort: row.Port,
			models.ConfigEmailUsername: row.Account,
			models.ConfigEmailFromName: row.SenderName,
			models.ConfigEmailEnabled:  enabled,
		}
	}
	return map[string]string{
		models.ConfigSMSProvider:    row.Provider,
		models.ConfigSMSSignName:    row.SenderName,
		models.ConfigSMSTemplateID:  row.TemplateID,
		models.ConfigSMSAppID:       row.AppID,
		models.ConfigSMSRegion:      row.Region,
		models.ConfigSMSEndpoint:    row.Endpoint,
		models.ConfigSMSTemplateVar: row.TemplateVar,
		models.ConfigSMSEnabled:     enabled,
	}
}

func senderDeliveryMap(row *models.SenderConfig) (map[string]string, error) {
	values := senderKeyValues(row)
	secret, err := decryptSenderValue(row.ID, "secret", row.Secret)
	if err != nil {
		return nil, err
	}
	if row.Channel == models.SenderChannelEmail {
		values[models.ConfigEmailPassword] = secret
		return values, nil
	}
	accessKey, err := decryptSenderValue(row.ID, "access_key", row.AccessKey)
	if err != nil {
		return nil, err
	}
	values[models.ConfigSMSAccessKey] = accessKey
	values[models.ConfigSMSSecretKey] = secret
	return values, nil
}

func decryptSenderValue(configID, column, ciphertext string) (string, error) {
	if ciphertext == "" {
		return "", nil
	}
	return kit.DecryptBoundKey(ciphertext, "sender_config", configID, column)
}

func senderConfigView(row *models.SenderConfig) SenderConfigView {
	view := SenderConfigView{
		ID: row.ID, Channel: row.Channel, Provider: row.Provider, Name: row.Name,
		SenderName: row.SenderName, Endpoint: row.Endpoint, Port: row.Port, Account: row.Account,
		AccessSet: row.AccessKey != "", SecretSet: row.Secret != "",
		TemplateID: row.TemplateID, AppID: row.AppID, Region: row.Region, TemplateVar: row.TemplateVar,
		Enabled: row.Enabled, UpdatedAt: row.UpdatedAt,
	}
	// The access key ID is shown only by its last four characters, enough to tell keys apart.
	if accessKey, err := decryptSenderValue(row.ID, "access_key", row.AccessKey); err == nil && accessKey != "" {
		view.AccessKey = senderKeyHint(accessKey)
	}
	return view
}

func senderKeyHint(value string) string {
	runes := []rune(value)
	if len(runes) <= 4 {
		return "****"
	}
	return "****" + string(runes[len(runes)-4:])
}
