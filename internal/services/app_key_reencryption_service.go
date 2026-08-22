package services

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/google/uuid"
)

const appKeyReencryptionAction = "app_key_reencrypt"
const appKeyReencryptionSelectColumns = "app_id, name, encrypted_session_key, secret_key_encrypted, obfuscation_key_encrypted, sign_key_encrypted, mlkem_private_key_encrypted, ed_private_key_encrypted, x25519_private_key_encrypted"

type AppKeyReencryptionRequest struct {
	DryRun    bool
	Confirm   bool
	UserID    string
	Reason    string
	IP        string
	UserAgent string
}

type AppKeyReencryptionResult struct {
	DryRun            bool                        `json:"dry_run"`
	TotalApps         int                         `json:"total_apps"`
	CheckedApps       int                         `json:"checked_apps"`
	ReencryptedApps   int                         `json:"reencrypted_apps"`
	SkippedApps       int                         `json:"skipped_apps"`
	TotalFields       int                         `json:"total_fields"`
	CheckedFields     int                         `json:"checked_fields"`
	ReencryptedFields int                         `json:"reencrypted_fields"`
	FailedFields      int                         `json:"failed_fields"`
	Failures          []AppKeyReencryptionFailure `json:"failures"`
}

type AppKeyReencryptionFailure struct {
	AppID string `json:"app_id"`
	Name  string `json:"name"`
	Field string `json:"field"`
	Error string `json:"error"`
}

type rawAppKeyRecord struct {
	AppID                     string `gorm:"column:app_id"`
	Name                      string `gorm:"column:name"`
	EncryptedSessionKey       string `gorm:"column:encrypted_session_key"`
	SecretKeyEncrypted        string `gorm:"column:secret_key_encrypted"`
	ObfuscationKeyEncrypted   string `gorm:"column:obfuscation_key_encrypted"`
	SignKeyEncrypted          string `gorm:"column:sign_key_encrypted"`
	MLKEMPrivateKeyEncrypted  string `gorm:"column:mlkem_private_key_encrypted"`
	EdPrivateKeyEncrypted     string `gorm:"column:ed_private_key_encrypted"`
	X25519PrivateKeyEncrypted string `gorm:"column:x25519_private_key_encrypted"`
}

type appKeyField struct {
	Name       string
	Ciphertext string
}

type appKeyPlainField struct {
	Name      string
	Plaintext string
}

type appKeyReencryptLogDetail struct {
	Reason            string `json:"reason"`
	DryRun            bool   `json:"dry_run"`
	TotalApps         int    `json:"total_apps"`
	CheckedApps       int    `json:"checked_apps"`
	ReencryptedApps   int    `json:"reencrypted_apps"`
	SkippedApps       int    `json:"skipped_apps"`
	CheckedFields     int    `json:"checked_fields"`
	ReencryptedFields int    `json:"reencrypted_fields"`
	FailedFields      int    `json:"failed_fields"`
}

// ReencryptAppKeys dry-run 校验或重新封装 apps 表中的应用密文字段。
func (s *SecurityCenterService) ReencryptAppKeys(input AppKeyReencryptionRequest) (*AppKeyReencryptionResult, error) {
	if !input.DryRun && !input.Confirm {
		return nil, fmt.Errorf("执行应用密钥重加密前必须先确认")
	}
	if err := kit.InitKeyPair(); err != nil {
		return nil, fmt.Errorf("初始化 RSA 密钥对失败: %w", err)
	}

	var apps []rawAppKeyRecord
	if err := s.db.Table("apps").
		Select(appKeyReencryptionSelectColumns).
		Where("deleted_at IS NULL").
		Order("app_id ASC").
		Scan(&apps).Error; err != nil {
		return nil, err
	}

	result := &AppKeyReencryptionResult{
		DryRun:    input.DryRun,
		TotalApps: len(apps),
	}

	for _, app := range apps {
		fields := encryptedAppKeyFields(app)
		result.TotalFields += len(fields)
		if len(fields) == 0 {
			result.SkippedApps++
			continue
		}
		result.CheckedApps++

		plainFields, failures := decryptAppKeyFields(app, fields)
		result.CheckedFields += len(plainFields)
		if len(failures) > 0 {
			result.FailedFields += len(failures)
			result.Failures = append(result.Failures, failures...)
			continue
		}

		if input.DryRun {
			continue
		}

		updates, err := reencryptAppKeyFieldUpdates(plainFields)
		if err != nil {
			result.FailedFields += len(plainFields)
			result.Failures = append(result.Failures, AppKeyReencryptionFailure{
				AppID: app.AppID,
				Name:  app.Name,
				Field: "*",
				Error: sanitizedCryptoError(err),
			})
			continue
		}

		if err := s.db.Model(&models.App{}).Where("app_id = ?", app.AppID).UpdateColumns(updates).Error; err != nil {
			result.FailedFields += len(plainFields)
			result.Failures = append(result.Failures, AppKeyReencryptionFailure{
				AppID: app.AppID,
				Name:  app.Name,
				Field: "*",
				Error: sanitizedCryptoError(err),
			})
			continue
		}

		result.ReencryptedApps++
		result.ReencryptedFields += len(plainFields)
	}

	if !input.DryRun {
		if err := s.CreateAppKeyReencryptionLog(input, *result); err != nil {
			return result, err
		}
	}

	return result, nil
}

func (s *SecurityCenterService) CreateAppKeyReencryptionLog(input AppKeyReencryptionRequest, result AppKeyReencryptionResult) error {
	detail, err := json.Marshal(appKeyReencryptLogDetail{
		Reason:            input.Reason,
		DryRun:            result.DryRun,
		TotalApps:         result.TotalApps,
		CheckedApps:       result.CheckedApps,
		ReencryptedApps:   result.ReencryptedApps,
		SkippedApps:       result.SkippedApps,
		CheckedFields:     result.CheckedFields,
		ReencryptedFields: result.ReencryptedFields,
		FailedFields:      result.FailedFields,
	})
	if err != nil {
		return err
	}

	return s.db.Create(&models.OperationLog{
		LogID:     uuid.New().String(),
		CreatedAt: time.Now(),
		UserID:    input.UserID,
		Module:    "security_center",
		Action:    appKeyReencryptionAction,
		TargetID:  "app_keys",
		Detail:    string(detail),
		IP:        input.IP,
		UserAgent: input.UserAgent,
		Success:   result.FailedFields == 0,
		Error:     appKeyReencryptionErrorSummary(result),
	}).Error
}

func encryptedAppKeyFields(app rawAppKeyRecord) []appKeyField {
	candidates := []appKeyField{
		{Name: "secret_key_encrypted", Ciphertext: app.SecretKeyEncrypted},
		{Name: "obfuscation_key_encrypted", Ciphertext: app.ObfuscationKeyEncrypted},
		{Name: "sign_key_encrypted", Ciphertext: app.SignKeyEncrypted},
		{Name: "mlkem_private_key_encrypted", Ciphertext: app.MLKEMPrivateKeyEncrypted},
		{Name: "ed_private_key_encrypted", Ciphertext: app.EdPrivateKeyEncrypted},
		{Name: "x25519_private_key_encrypted", Ciphertext: app.X25519PrivateKeyEncrypted},
	}
	fields := make([]appKeyField, 0, len(candidates))
	for _, field := range candidates {
		if strings.TrimSpace(field.Ciphertext) != "" {
			fields = append(fields, field)
		}
	}
	return fields
}

func decryptAppKeyFields(app rawAppKeyRecord, fields []appKeyField) ([]appKeyPlainField, []AppKeyReencryptionFailure) {
	if strings.TrimSpace(app.EncryptedSessionKey) == "" {
		return nil, []AppKeyReencryptionFailure{{
			AppID: app.AppID,
			Name:  app.Name,
			Field: "encrypted_session_key",
			Error: "缺少加密会话密钥",
		}}
	}

	plainFields := make([]appKeyPlainField, 0, len(fields))
	failures := make([]AppKeyReencryptionFailure, 0)
	for _, field := range fields {
		plaintext, err := kit.DecryptAppKey(app.EncryptedSessionKey, field.Ciphertext)
		if err != nil {
			failures = append(failures, AppKeyReencryptionFailure{
				AppID: app.AppID,
				Name:  app.Name,
				Field: field.Name,
				Error: sanitizedCryptoError(err),
			})
			continue
		}
		plainFields = append(plainFields, appKeyPlainField{Name: field.Name, Plaintext: plaintext})
	}
	return plainFields, failures
}

func reencryptAppKeyFieldUpdates(fields []appKeyPlainField) (map[string]interface{}, error) {
	if len(fields) == 0 {
		return nil, nil
	}

	encryptedSessionKey, firstCiphertext, err := kit.EncryptAppKey(fields[0].Plaintext)
	if err != nil {
		return nil, err
	}

	updates := map[string]interface{}{
		"encrypted_session_key": encryptedSessionKey,
		"updated_at":            time.Now(),
		fields[0].Name:          firstCiphertext,
	}

	for _, field := range fields[1:] {
		ciphertext, err := kit.EncryptAppKeyWithSessionKey(field.Plaintext, encryptedSessionKey)
		if err != nil {
			return nil, err
		}
		updates[field.Name] = ciphertext
	}

	return updates, nil
}

func appKeyReencryptionErrorSummary(result AppKeyReencryptionResult) string {
	if result.FailedFields == 0 {
		return ""
	}
	return fmt.Sprintf("failed_fields=%d", result.FailedFields)
}

func sanitizedCryptoError(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if runes := []rune(msg); len(runes) > 180 {
		msg = string(runes[:180])
	}
	return msg
}
