/******************************************************************************
 *  File: payment/types_test.go
 *  Description: Unit tests for types module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-30
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package payment

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAlipayConfigValidateRequiresCoreFields(t *testing.T) {
	err := (&AlipayConfig{}).Validate()
	requirePaymentErrorCode(t, err, ErrCodeConfigInvalid)
	require.Contains(t, err.Error(), "app_id is required")

	err = (&AlipayConfig{AppID: "app-id"}).Validate()
	requirePaymentErrorCode(t, err, ErrCodeConfigInvalid)
	require.Contains(t, err.Error(), "private_key is required")

	err = (&AlipayConfig{AppID: "app-id", PrivateKey: "private"}).Validate()
	requirePaymentErrorCode(t, err, ErrCodeConfigInvalid)
	require.Contains(t, err.Error(), "public_key is required")

	require.NoError(t, (&AlipayConfig{AppID: "app-id", PrivateKey: "private", PublicKey: "public"}).Validate())
}

func TestWxpayConfigValidateRequiresCoreFields(t *testing.T) {
	err := (&WxpayConfig{}).Validate()
	requirePaymentErrorCode(t, err, ErrCodeConfigInvalid)
	require.Contains(t, err.Error(), "app_id is required")

	err = (&WxpayConfig{AppID: "wx-app"}).Validate()
	requirePaymentErrorCode(t, err, ErrCodeConfigInvalid)
	require.Contains(t, err.Error(), "mch_id is required")

	err = (&WxpayConfig{AppID: "wx-app", MchID: "mch-id"}).Validate()
	requirePaymentErrorCode(t, err, ErrCodeConfigInvalid)
	require.Contains(t, err.Error(), "api_v3_key is required")

	require.NoError(t, (&WxpayConfig{AppID: "wx-app", MchID: "mch-id", APIV3Key: "12345678901234567890123456789012"}).Validate())
}

func TestWxpayConfigAddUpdateFindAndRemoveCerts(t *testing.T) {
	now := time.Now()
	expiredAt := now.Add(-time.Hour)
	validAt := now.Add(48 * time.Hour)
	config := &WxpayConfig{}

	config.AddOrUpdateCert(PlatformCert{
		SerialNo:     "serial-1",
		Certificate:  "old-cert",
		ExpireAt:     &expiredAt,
		DownloadedAt: now.Add(-2 * time.Hour),
	})
	config.AddOrUpdateCert(PlatformCert{
		SerialNo:     "serial-2",
		Certificate:  "valid-cert",
		ExpireAt:     &validAt,
		DownloadedAt: now.Add(-time.Hour),
	})
	config.AddOrUpdateCert(PlatformCert{
		SerialNo:     "serial-1",
		Certificate:  "updated-cert",
		ExpireAt:     &validAt,
		DownloadedAt: now,
	})

	require.Len(t, config.PlatformCerts, 2)
	require.Equal(t, "updated-cert", config.GetCertBySerial("serial-1").Certificate)
	require.Nil(t, config.GetCertBySerial("missing"))
	require.True(t, config.HasValidCert())

	config.PlatformCerts[0].ExpireAt = &expiredAt
	config.RemoveExpiredCerts()

	require.Len(t, config.PlatformCerts, 1)
	require.Equal(t, "serial-2", config.PlatformCerts[0].SerialNo)
	require.True(t, config.HasValidCert())
}

func TestWxpayConfigGetCertStatusFormatsValidity(t *testing.T) {
	downloadedAt := time.Date(2026, 5, 15, 8, 30, 0, 0, time.UTC)
	effectiveAt := time.Now().Add(-time.Hour)
	expireAt := time.Now().Add(49 * time.Hour)
	config := &WxpayConfig{
		PlatformCerts: []PlatformCert{
			{
				SerialNo:     "serial-status",
				EffectiveAt:  &effectiveAt,
				ExpireAt:     &expireAt,
				DownloadedAt: downloadedAt,
			},
		},
	}

	statuses := config.GetCertStatus()

	require.Len(t, statuses, 1)
	require.Equal(t, "serial-status", statuses[0].SerialNo)
	require.False(t, statuses[0].IsExpired)
	require.GreaterOrEqual(t, statuses[0].DaysUntilExpiry, 1)
	require.Equal(t, downloadedAt.Format("2006-01-02 15:04:05"), statuses[0].DownloadedAt)
	require.NotEmpty(t, statuses[0].EffectiveAt)
	require.NotEmpty(t, statuses[0].ExpireAt)
}

func TestPlatformCertIsUsableAtHonorsEffectiveAndExpiryTimes(t *testing.T) {
	now := time.Date(2026, 5, 15, 8, 30, 0, 0, time.UTC)
	expireAt := now.Add(2 * time.Hour)
	future := now.Add(time.Hour)
	past := now.Add(-time.Hour)

	require.False(t, (PlatformCert{EffectiveAt: &future, ExpireAt: &expireAt}).IsUsableAt(now))
	require.True(t, (PlatformCert{EffectiveAt: &past, ExpireAt: &expireAt}).IsUsableAt(now))
	require.False(t, (PlatformCert{EffectiveAt: &past, ExpireAt: &now}).IsUsableAt(now))
}

func requirePaymentErrorCode(t *testing.T, err error, code ErrorCode) {
	t.Helper()
	require.Error(t, err)
	require.True(t, IsPaymentError(err))
	require.Equal(t, code, GetErrorCode(err))
}
