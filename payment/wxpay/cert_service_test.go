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
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit/alert"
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
	require.NoError(t, db.AutoMigrate(&models.PaymentChannel{}))
	return db
}

func insertPaymentChannel(t *testing.T, db *gorm.DB, channel models.PaymentChannel) {
	t.Helper()
	require.NoError(t, db.Create(&channel).Error)
}

func marshalWxpayConfig(t *testing.T, config payment.WxpayConfig) string {
	t.Helper()
	data, err := json.Marshal(config)
	require.NoError(t, err)
	return string(data)
}

func TestPlatformCertServiceGetChannelCertStatusUsesInjectedDB(t *testing.T) {
	globalDB := setupPlatformCertTestDB(t)
	injectedDB := setupPlatformCertTestDB(t)

	oldDB := core.DB
	core.DB = globalDB
	t.Cleanup(func() {
		core.DB = oldDB
	})

	insertPaymentChannel(t, globalDB, models.PaymentChannel{
		ID:     "shared-channel",
		Name:   "Card",
		Code:   "card",
		Type:   "card",
		Status: models.PaymentChannelStatusActive,
		UserID: "admin-1",
	})

	expireAt := time.Now().Add(72 * time.Hour).Truncate(time.Second)
	insertPaymentChannel(t, injectedDB, models.PaymentChannel{
		ID:     "shared-channel",
		Name:   "Wxpay",
		Code:   "wxpay",
		Type:   "online",
		Status: models.PaymentChannelStatusActive,
		UserID: "admin-1",
		Config: marshalWxpayConfig(t, payment.WxpayConfig{
			PlatformCerts: []payment.PlatformCert{
				{
					SerialNo:     "CERT-INJECTED",
					Certificate:  "pem",
					ExpireAt:     &expireAt,
					DownloadedAt: time.Now().Truncate(time.Second),
				},
			},
		}),
	})

	statuses, err := NewPlatformCertService(injectedDB).GetChannelCertStatus("shared-channel")
	require.NoError(t, err)
	require.Len(t, statuses, 1)
	require.Equal(t, "CERT-INJECTED", statuses[0].SerialNo)
}

func TestPlatformCertServiceSignRequestUsesSHA256Identifier(t *testing.T) {
	privatePEM, publicKey := generateWxpayTestKey(t)
	service := NewPlatformCertService()
	signatureText := service.signRequest(&payment.WxpayConfig{PrivateKey: privatePEM}, "GET", "/v3/certificates", "1700000000", "nonce", "")
	signature, err := base64.StdEncoding.DecodeString(signatureText)
	require.NoError(t, err)
	message := "GET\n/v3/certificates\n1700000000\nnonce\n"
	hashed := sha256.Sum256([]byte(message))
	require.NoError(t, rsa.VerifyPKCS1v15(publicKey, crypto.SHA256, hashed[:], signature))

	require.Empty(t, service.signRequest(&payment.WxpayConfig{PrivateKey: "invalid"}, "GET", "/v3/certificates", "1700000000", "nonce", ""))
}

func TestPlatformCertServiceGetChannelCertStatusReturnsNilForNonWxpay(t *testing.T) {
	db := setupPlatformCertTestDB(t)
	insertPaymentChannel(t, db, models.PaymentChannel{
		ID:     "alipay-channel",
		Name:   "Alipay",
		Code:   "alipay",
		Type:   "online",
		Status: models.PaymentChannelStatusActive,
		UserID: "admin-1",
	})

	statuses, err := NewPlatformCertService(db).GetChannelCertStatus("alipay-channel")
	require.NoError(t, err)
	require.Nil(t, statuses)
}

func TestPlatformCertServiceGetChannelCertStatusMissingChannel(t *testing.T) {
	db := setupPlatformCertTestDB(t)

	statuses, err := NewPlatformCertService(db).GetChannelCertStatus("missing-channel")
	require.Nil(t, statuses)
	require.Error(t, err)
	require.Contains(t, err.Error(), "channel not found")
}

func TestPlatformCertServiceRefreshChannelCertRejectsNonWxpayBeforeDownload(t *testing.T) {
	db := setupPlatformCertTestDB(t)
	insertPaymentChannel(t, db, models.PaymentChannel{
		ID:     "alipay-channel",
		Name:   "Alipay",
		Code:   "alipay",
		Type:   "online",
		Status: models.PaymentChannelStatusActive,
		UserID: "admin-1",
	})

	err := NewPlatformCertService(db).RefreshChannelCert("alipay-channel")
	require.Error(t, err)
	require.True(t, strings.Contains(err.Error(), "only wxpay channels support cert refresh"))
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
