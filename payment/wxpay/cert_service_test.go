/******************************************************************************
 *  File: payment/wxpay/cert_service_test.go
 *  Description: Unit tests for cert_service module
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

package wxpay

import (
	"context"
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"
	"hexlm/internal/kit/kittest"
	"hexlm/payment"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type certSchedulerAlertCapture struct {
	mu       sync.Mutex
	payloads []alert.Payload
}

func (c *certSchedulerAlertCapture) Send(payload alert.Payload) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.payloads = append(c.payloads, payload)
	return nil
}

var platformCertTestDBSequence atomic.Uint64

func setupPlatformCertTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	dsn := fmt.Sprintf("file:%s-%d?mode=memory&cache=shared", t.Name(), platformCertTestDBSequence.Add(1))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, sqlDB.Close())
	})
	require.NoError(t, db.AutoMigrate(&models.MerchantConfig{}))
	return db
}

const certTestAPIV3Key = "12345678901234567890123456789012"

// certificateServer answers /v3/certificates with the given certificates encrypted under the
// APIv3 key, the way WeChat Pay hands them out.
func certificateServer(t *testing.T, certPEMBySerial map[string]string) *httptest.Server {
	t.Helper()
	block, err := aes.NewCipher([]byte(certTestAPIV3Key))
	require.NoError(t, err)
	gcm, err := cipher.NewGCM(block)
	require.NoError(t, err)
	data := []map[string]any{}
	for serial, certPEM := range certPEMBySerial {
		const nonce = "0123456789ab"
		ciphertext := base64.StdEncoding.EncodeToString(gcm.Seal(nil, []byte(nonce), []byte(certPEM), []byte("certificate")))
		data = append(data, map[string]any{
			"serial_no":      serial,
			"effective_time": time.Now().Add(-time.Hour).Format(time.RFC3339),
			"expire_time":    time.Now().Add(24 * time.Hour).Format(time.RFC3339),
			"encrypt_certificate": map[string]string{
				"algorithm": "AEAD_AES_256_GCM", "ciphertext": ciphertext, "associated_data": "certificate", "nonce": nonce,
			},
		})
	}
	body, err := json.Marshal(map[string]any{"data": data})
	require.NoError(t, err)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v3/certificates" || !strings.HasPrefix(r.Header.Get("Authorization"), `WECHATPAY2-SHA256-RSA2048 mchid="mch-id"`) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(server.Close)
	return server
}

func TestRefreshedChannelKeyKeepsTheDownloadedCertificates(t *testing.T) {
	merchantKey, _ := generateWxpayTestKey(t)
	certPEM, _ := generateWxpayPlatformCertificate(t)
	service := NewPlatformCertService()
	service.GatewayURL = certificateServer(t, map[string]string{"PLATFORM-1": certPEM}).URL

	channelKey, err := service.RefreshedChannelKey(&payment.WxpayConfig{
		MchID: "mch-id", SerialNo: "merchant-serial", PrivateKey: merchantKey, APIV3Key: certTestAPIV3Key,
	})
	require.NoError(t, err)
	var certs []payment.PlatformCert
	require.NoError(t, json.Unmarshal([]byte(channelKey), &certs))
	require.Len(t, certs, 1)
	require.Equal(t, "PLATFORM-1", certs[0].SerialNo)
	require.Equal(t, certPEM, certs[0].Certificate)
}

func TestRefreshedChannelKeyFailsWithoutAUsableCertificate(t *testing.T) {
	merchantKey, _ := generateWxpayTestKey(t)
	service := NewPlatformCertService()
	service.GatewayURL = certificateServer(t, nil).URL

	_, err := service.RefreshedChannelKey(&payment.WxpayConfig{
		MchID: "mch-id", SerialNo: "merchant-serial", PrivateKey: merchantKey, APIV3Key: certTestAPIV3Key,
	})
	require.ErrorContains(t, err, "no usable platform certificate")
}

func TestPlatformCertServiceSignRequestUsesSHA256Identifier(t *testing.T) {
	privatePEM, publicKey := generateWxpayTestKey(t)
	service := NewPlatformCertService()
	signatureText := service.signRequest(&payment.WxpayConfig{PrivateKey: privatePEM}, "GET", "/v3/certificates", "1700000000", "nonce", "")
	signature, err := base64.StdEncoding.DecodeString(signatureText)
	require.NoError(t, err)
	message := "GET\n/v3/certificates\n1700000000\nnonce\n\n"
	hashed := sha256.Sum256([]byte(message))
	require.NoError(t, rsa.VerifyPKCS1v15(publicKey, crypto.SHA256, hashed[:], signature))

	fourLineHash := sha256.Sum256([]byte("GET\n/v3/certificates\n1700000000\nnonce\n"))
	require.Error(t, rsa.VerifyPKCS1v15(publicKey, crypto.SHA256, fourLineHash[:], signature))

	bodySigText := service.signRequest(&payment.WxpayConfig{PrivateKey: privatePEM}, "POST", "/v3/test", "1700000000", "nonce", `{"a":1}`)
	bodySig, err := base64.StdEncoding.DecodeString(bodySigText)
	require.NoError(t, err)
	bodyHash := sha256.Sum256([]byte("POST\n/v3/test\n1700000000\nnonce\n{\"a\":1}\n"))
	require.NoError(t, rsa.VerifyPKCS1v15(publicKey, crypto.SHA256, bodyHash[:], bodySig))

	require.Empty(t, service.signRequest(&payment.WxpayConfig{PrivateKey: "invalid"}, "GET", "/v3/certificates", "1700000000", "nonce", ""))
}

func TestSchedulerWritesRefreshedCertsOnlyUnderItsLease(t *testing.T) {
	kittest.IsolateServerSecrets(t)
	db := setupPlatformCertTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.SchedulerLease{}))
	merchantKey, _ := generateWxpayTestKey(t)
	certPEM, _ := generateWxpayPlatformCertificate(t)
	encryptedKey, err := kit.EncryptKey(merchantKey)
	require.NoError(t, err)
	encryptedV3, err := kit.EncryptKey(certTestAPIV3Key)
	require.NoError(t, err)
	updatedAt := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	merchant := models.MerchantConfig{
		MerchantConfigID: "mcTest0001", UserID: "owner-1", Name: "公司 A", PayChannel: models.PayChannelWeChat,
		Wallet: models.WalletWeChat, MerchantID: "mch-id", AppID: "wx-app", MerchantKey: encryptedKey,
		MerchantKeySerial: "merchant-serial", ApiV3Key: encryptedV3, VerifyMode: models.VerifyModePlatformCert,
		Status: models.MerchantStatusEnabled, CreatedAt: updatedAt, UpdatedAt: updatedAt,
	}
	require.NoError(t, db.Create(&merchant).Error)
	service := NewPlatformCertService(db)
	service.GatewayURL = certificateServer(t, map[string]string{"PLATFORM-1": certPEM}).URL
	scheduler := &PlatformCertScheduler{db: db}
	scheduler.leaseValid.Store(true)
	stored := func() models.MerchantConfig {
		var row models.MerchantConfig
		require.NoError(t, db.First(&row, "merchant_config_id = ?", merchant.MerchantConfigID).Error)
		return row
	}

	scheduler.refreshMerchantCerts("instance-a", service, &merchant)
	require.Empty(t, stored().ChannelKey, "no lease row, no write")

	acquired, err := core.AcquireSchedulerLease(db, "wxpay_platform_cert", "instance-a", time.Now(), time.Minute)
	require.NoError(t, err)
	require.True(t, acquired)
	scheduler.refreshMerchantCerts("instance-a", service, &merchant)
	row := stored()
	require.Contains(t, row.ChannelKey, "PLATFORM-1")
	require.True(t, row.UpdatedAt.Equal(updatedAt), "a certificate refresh is not an edit of the config")

	require.NoError(t, db.Model(&models.MerchantConfig{}).Where("merchant_config_id = ?", merchant.MerchantConfigID).
		UpdateColumn("channel_key", "changed by the owner").Error)
	scheduler.refreshMerchantCerts("instance-a", service, &merchant)
	require.Equal(t, "changed by the owner", stored().ChannelKey, "a config changed meanwhile is left alone")
}

func TestMerchantWxpayConfigOpensKeysByVerifyMode(t *testing.T) {
	kittest.IsolateServerSecrets(t)
	encryptedKey, err := kit.EncryptKey("private-pem")
	require.NoError(t, err)
	encryptedV3, err := kit.EncryptKey(certTestAPIV3Key)
	require.NoError(t, err)
	merchant := &models.MerchantConfig{
		MerchantConfigID: "mcTest0002", PayChannel: models.PayChannelWeChat, MerchantID: "mch-id", AppID: "wx-app",
		MerchantKey: encryptedKey, ApiV3Key: encryptedV3, MerchantKeySerial: "merchant-serial",
		VerifyMode: models.VerifyModePubKey, ChannelKeyID: "PUB_KEY_ID_0001", ChannelKey: "public-pem",
	}
	config, err := MerchantWxpayConfig(merchant)
	require.NoError(t, err)
	require.Equal(t, "private-pem", config.PrivateKey)
	require.Equal(t, certTestAPIV3Key, config.APIV3Key)
	require.Equal(t, "PUB_KEY_ID_0001", config.PublicKeyID)
	require.Equal(t, "public-pem", config.PublicKey)
	require.Empty(t, config.PlatformCerts)

	merchant.VerifyMode, merchant.ChannelKeyID = models.VerifyModePlatformCert, ""
	merchant.ChannelKey = `[{"serial_no":"PLATFORM-1","certificate":"cert-pem"}]`
	config, err = MerchantWxpayConfig(merchant)
	require.NoError(t, err)
	require.Empty(t, config.PublicKey)
	require.Len(t, config.PlatformCerts, 1)

	merchant.PayChannel = models.PayChannelAlipay
	_, err = MerchantWxpayConfig(merchant)
	require.Error(t, err)
}

func TestPlatformCertSchedulerHandlePanicSendsAlert(t *testing.T) {
	capture := &certSchedulerAlertCapture{}
	restore := alert.SetSenderForTest(capture)
	t.Cleanup(func() {
		restore()
		alert.ResetForTest()
	})

	(&PlatformCertScheduler{}).handlePanic("boom")

	require.Eventually(t, func() bool {
		capture.mu.Lock()
		defer capture.mu.Unlock()
		return len(capture.payloads) == 1 && capture.payloads[0].Title == "platform cert scheduler panic"
	}, time.Second, 2*time.Millisecond)
}

func TestPlatformCertSchedulerRenewsLeaseUntilRefreshCompletes(t *testing.T) {
	db := setupPlatformCertTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.SchedulerLease{}))
	started := make(chan struct{})
	finish := make(chan struct{})
	done := make(chan bool, 1)
	scheduler := &PlatformCertScheduler{
		db:                 db,
		leaseTTL:           100 * time.Millisecond,
		leaseRenewInterval: 10 * time.Millisecond,
		refreshWork: func() {
			close(started)
			<-finish
		},
	}

	go func() { done <- scheduler.refreshAllCertsIfLeaseOwner() }()
	<-started
	time.Sleep(150 * time.Millisecond)

	claimedByOther, err := core.AcquireSchedulerLease(db, "wxpay_platform_cert", "other-instance", time.Now(), time.Minute)
	require.NoError(t, err)
	require.False(t, claimedByOther)

	close(finish)
	require.True(t, <-done)
	claimedByOther, err = core.AcquireSchedulerLease(db, "wxpay_platform_cert", "other-instance", time.Now(), time.Minute)
	require.NoError(t, err)
	require.True(t, claimedByOther)
}

func TestPlatformCertSchedulerStopsAndCanRestart(t *testing.T) {
	db := setupPlatformCertTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.SchedulerLease{}))

	StartPlatformCertScheduler(db)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	StopPlatformCertScheduler()
	require.NoError(t, WaitPlatformCertScheduler(ctx))

	certSchedulerMu.Lock()
	require.Nil(t, globalCertScheduler)
	certSchedulerMu.Unlock()

	StartPlatformCertScheduler(db)
	StopPlatformCertScheduler()
	require.NoError(t, WaitPlatformCertScheduler(ctx))
}
