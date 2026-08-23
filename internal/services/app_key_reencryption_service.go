/******************************************************************************
 *  File: internal/services/app_key_reencryption_service.go
 *  Description: Business service for application / key / service, providing AppKeyReencryptionRequest and related types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package services

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// appKeyReencryptionFailedError 是应用密钥重加密失败的统一日志文案。
const appKeyReencryptionFailedError = "应用密钥重加密失败"

// appKeyReencryptionAction 标识密钥重加密内部动作。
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

type appKeyReencryptionFailureSummary struct {
	AppID string `json:"app_id"`
	Field string `json:"field"`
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
	Reason            string                             `json:"reason"`
	DryRun            bool                               `json:"dry_run"`
	TotalApps         int                                `json:"total_apps"`
	CheckedApps       int                                `json:"checked_apps"`
	ReencryptedApps   int                                `json:"reencrypted_apps"`
	SkippedApps       int                                `json:"skipped_apps"`
	CheckedFields     int                                `json:"checked_fields"`
	ReencryptedFields int                                `json:"reencrypted_fields"`
	FailedFields      int                                `json:"failed_fields"`
	FailureCount      int                                `json:"failure_count"`
	FailureSummary    []appKeyReencryptionFailureSummary `json:"failure_summary,omitempty"`
	FailureTruncated  bool                               `json:"failure_truncated,omitempty"`
}

const appKeyReencryptionFailureMessage = "密钥重加密失败"
const appKeyReencryptionFailureSummaryLimit = 5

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
			kit.Logger.Error(appKeyReencryptionFailedError, zap.String("app_id", app.AppID), zap.String("app_name", app.Name), zap.String("field", "*"), zap.Error(err))
			result.Failures = append(result.Failures, AppKeyReencryptionFailure{
				AppID: app.AppID,
				Name:  app.Name,
				Field: "*",
				Error: appKeyReencryptionFailureMessage,
			})
			continue
		}

		if err := s.db.Model(&models.App{}).Where("app_id = ?", app.AppID).UpdateColumns(updates).Error; err != nil {
			result.FailedFields += len(plainFields)
			kit.Logger.Error(appKeyReencryptionFailedError, zap.String("app_id", app.AppID), zap.String("app_name", app.Name), zap.String("field", "*"), zap.Error(err))
			result.Failures = append(result.Failures, AppKeyReencryptionFailure{
				AppID: app.AppID,
				Name:  app.Name,
				Field: "*",
				Error: appKeyReencryptionFailureMessage,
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
	failureSummary, truncated := appKeyReencryptionFailureSummaries(result.Failures)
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
		FailureCount:      len(result.Failures),
		FailureSummary:    failureSummary,
		FailureTruncated:  truncated,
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
		kit.Logger.Error(appKeyReencryptionFailedError, zap.String("app_id", app.AppID), zap.String("app_name", app.Name), zap.String("field", "encrypted_session_key"), zap.String("error", "missing encrypted session key"))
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
			kit.Logger.Error(appKeyReencryptionFailedError, zap.String("app_id", app.AppID), zap.String("app_name", app.Name), zap.String("field", field.Name), zap.Error(err))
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
	return appKeyReencryptionFailureMessage
}

func appKeyReencryptionFailureSummaries(failures []AppKeyReencryptionFailure) ([]appKeyReencryptionFailureSummary, bool) {
	if len(failures) == 0 {
		return nil, false
	}

	limit := len(failures)
	truncated := false
	if limit > appKeyReencryptionFailureSummaryLimit {
		limit = appKeyReencryptionFailureSummaryLimit
		truncated = true
	}

	summaries := make([]appKeyReencryptionFailureSummary, 0, limit)
	for _, failure := range failures[:limit] {
		summaries = append(summaries, appKeyReencryptionFailureSummary{AppID: failure.AppID, Field: failure.Field})
	}
	return summaries, truncated
}
