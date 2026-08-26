/******************************************************************************
 *  File: database/core/app_cache.go
 *  Description: Core database for application, providing appConfigCacheEntry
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

package core

import (
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"hexlm/database/models"
)

const (
	AppCachePrefix           = "app:config:"
	AppCacheGenerationPrefix = "app:config:generation:"
	AppCacheTTL              = 5 * time.Minute
)

var appCacheGenerationMu sync.Mutex

type appConfigCacheEntry struct {
	models.App
	AppID      string `json:"app_id"`
	Generation string `json:"generation"`

	// Secret material is carried only as the same ciphertext used by the
	// database. Cache readers restore it through the model's decrypting hook.
	EncryptedSessionKey       string `json:"encrypted_session_key,omitempty"`
	SecretKeyEncrypted        string `json:"secret_key_encrypted,omitempty"`
	ObfuscationKeyEncrypted   string `json:"obfuscation_key_encrypted,omitempty"`
	SignKeyEncrypted          string `json:"sign_key_encrypted,omitempty"`
	MLKEMPrivateKeyEncrypted  string `json:"mlkem_private_key_encrypted,omitempty"`
	EdPrivateKeyEncrypted     string `json:"ed_private_key_encrypted,omitempty"`
	X25519PrivateKeyEncrypted string `json:"x25519_private_key_encrypted,omitempty"`
}

// GetAppConfig 获取应用配置（带缓存）
func GetAppConfig(appID string) (*models.App, error) {
	cacheKey := AppCachePrefix + appID
	generation := getAppCacheGeneration(appID)

	if app, ok := getCachedAppConfig(cacheKey, appID, generation); ok {
		return app, nil
	}

	var app models.App
	if err := DB.Where("app_id = ?", appID).First(&app).Error; err != nil {
		return nil, err
	}

	cacheAppConfig(cacheKey, appID, generation, &app)

	return &app, nil
}

func getCachedAppConfig(cacheKey, appID, generation string) (*models.App, bool) {
	if Cache == nil {
		return nil, false
	}
	cached, err := Cache.Get(cacheKey)
	if err != nil || cached == "" {
		return nil, false
	}
	app, cachedGeneration, ok := decodeCachedAppConfig(cached)
	if ok && app.AppID == appID && cachedGeneration == generation && appConfigCacheUsable(app) {
		return app, true
	}
	// Delete malformed, legacy plaintext, and unusable entries so an
	// unsafe cache value cannot be retried on every request.
	_ = Cache.Delete(cacheKey)
	return nil, false
}

func cacheAppConfig(cacheKey, appID, generation string, app *models.App) {
	if Cache == nil || getAppCacheGeneration(appID) != generation {
		return
	}
	data, err := encodeAppConfigCacheEntry(app, generation)
	if err == nil {
		cacheSetBestEffort(cacheKey, string(data), "app_config", AppCacheTTL)
	}
}

func encodeAppConfigCacheEntry(app *models.App, generations ...string) ([]byte, error) {
	if app == nil {
		return nil, fmt.Errorf("cannot cache a nil app")
	}
	if (app.SecretKey != "" && app.SecretKeyEncrypted == "") ||
		(app.ObfuscationKey != "" && app.ObfuscationKeyEncrypted == "") ||
		(app.SignKey != "" && app.SignKeyEncrypted == "") ||
		(app.MLKEMPrivateKey != "" && app.MLKEMPrivateKeyEncrypted == "") ||
		(app.EdPrivateKey != "" && app.EdPrivateKeyEncrypted == "") ||
		(app.X25519PrivateKey != "" && app.X25519PrivateKeyEncrypted == "") {
		return nil, fmt.Errorf("refusing to cache plaintext app secret material")
	}
	public := *app
	public.SecretKey = ""
	public.ObfuscationKey = ""
	public.SignKey = ""
	public.MLKEMPrivateKey = ""
	public.EdPrivateKey = ""
	public.X25519PrivateKey = ""
	generation := ""
	if len(generations) > 0 {
		generation = generations[0]
	}
	return json.Marshal(appConfigCacheEntry{
		App:                       public,
		AppID:                     app.AppID,
		Generation:                generation,
		EncryptedSessionKey:       app.EncryptedSessionKey,
		SecretKeyEncrypted:        app.SecretKeyEncrypted,
		ObfuscationKeyEncrypted:   app.ObfuscationKeyEncrypted,
		SignKeyEncrypted:          app.SignKeyEncrypted,
		MLKEMPrivateKeyEncrypted:  app.MLKEMPrivateKeyEncrypted,
		EdPrivateKeyEncrypted:     app.EdPrivateKeyEncrypted,
		X25519PrivateKeyEncrypted: app.X25519PrivateKeyEncrypted,
	})
}

func decodeCachedAppConfig(cached string) (*models.App, string, bool) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(cached), &raw); err != nil {
		return nil, "", false
	}
	for _, key := range []string{"secret_key", "obfuscation_key", "sign_key", "mlkem_private_key", "ed_private_key", "x25519_private_key"} {
		if _, exists := raw[key]; exists {
			return nil, "", false
		}
	}
	var entry appConfigCacheEntry
	if err := json.Unmarshal([]byte(cached), &entry); err != nil {
		return nil, "", false
	}
	if entry.AppID == "" || entry.Generation == "" {
		return nil, "", false
	}
	// app_id is declared on both the embedded model and the envelope. The
	// envelope field wins JSON decoding, so restore it explicitly on the model.
	entry.App.AppID = entry.AppID
	if entry.App.SecretKey != "" || entry.App.ObfuscationKey != "" || entry.App.SignKey != "" ||
		entry.App.MLKEMPrivateKey != "" || entry.App.EdPrivateKey != "" || entry.App.X25519PrivateKey != "" {
		return nil, "", false
	}
	entry.App.EncryptedSessionKey = entry.EncryptedSessionKey
	entry.App.SecretKeyEncrypted = entry.SecretKeyEncrypted
	entry.App.ObfuscationKeyEncrypted = entry.ObfuscationKeyEncrypted
	entry.App.SignKeyEncrypted = entry.SignKeyEncrypted
	entry.App.MLKEMPrivateKeyEncrypted = entry.MLKEMPrivateKeyEncrypted
	entry.App.EdPrivateKeyEncrypted = entry.EdPrivateKeyEncrypted
	entry.App.X25519PrivateKeyEncrypted = entry.X25519PrivateKeyEncrypted
	if err := entry.App.AfterFind(nil); err != nil {
		return nil, "", false
	}
	return &entry.App, entry.Generation, true
}

func appConfigCacheUsable(app *models.App) bool {
	if app == nil {
		return false
	}
	if (app.EncryptionMode == "static" || app.EncryptionMode == "dynamic") && app.X25519PrivateKey == "" {
		return false
	}
	return true
}

// InvalidateAppConfig 使应用配置缓存失效
func InvalidateAppConfig(appID string) {
	if Cache != nil {
		setAppCacheGeneration(appID, uuid.NewString())
		cacheDeleteBestEffort(AppCachePrefix+appID, "app_config")
	}
}

func getAppCacheGeneration(appID string) string {
	if Cache == nil {
		return ""
	}
	if generation, err := Cache.Get(AppCacheGenerationPrefix + appID); err == nil && generation != "" {
		return generation
	}
	appCacheGenerationMu.Lock()
	defer appCacheGenerationMu.Unlock()
	if generation, err := Cache.Get(AppCacheGenerationPrefix + appID); err == nil && generation != "" {
		return generation
	}
	const initialGeneration = "0"
	cacheSetBestEffort(AppCacheGenerationPrefix+appID, initialGeneration, "app_config_generation", AppCacheTTL)
	return initialGeneration
}

func setAppCacheGeneration(appID, generation string) {
	appCacheGenerationMu.Lock()
	defer appCacheGenerationMu.Unlock()
	cacheSetBestEffort(AppCacheGenerationPrefix+appID, generation, "app_config_generation", AppCacheTTL)
}
