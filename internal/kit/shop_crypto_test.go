/******************************************************************************
 *  File: internal/kit/shop_crypto_test.go
 *  Description: Unit tests for shop_crypto module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-08
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package kit

import (
	"encoding/base64"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestShopSecretUsesDomainSeparatedAuthenticatedEncryption(t *testing.T) {
	t.Setenv("HEXLM_MASTER_SALT", base64.StdEncoding.EncodeToString([]byte("shop-crypto-test-master-salt-32")))
	ClearMasterKeyCache()
	t.Cleanup(ClearMasterKeyCache)

	ciphertext, err := EncryptShopSecret("buyer@example.com", "buyer-email")
	require.NoError(t, err)
	require.NotContains(t, ciphertext, "buyer@example.com")
	plaintext, err := DecryptShopSecret(ciphertext, "buyer-email")
	require.NoError(t, err)
	require.Equal(t, "buyer@example.com", plaintext)
	_, err = DecryptShopSecret(ciphertext, "other-domain")
	require.Error(t, err)

	digestA, err := ShopDomainDigest("buyer@example.com", "buyer-email")
	require.NoError(t, err)
	digestB, err := ShopDomainDigest("buyer@example.com", "other-domain")
	require.NoError(t, err)
	require.NotEqual(t, digestA, digestB)

	encryptionKey, err := DeriveShopDomainKey(shopEncryptionKeyDomainPrefix + "buyer-email")
	require.NoError(t, err)
	digestKey, err := DeriveShopDomainKey(shopDigestKeyDomainPrefix + "buyer-email")
	require.NoError(t, err)
	require.NotEqual(t, encryptionKey, digestKey)
}

func TestShopEmailNormalizationAndMasking(t *testing.T) {
	normalized, err := NormalizeShopBuyerEmail("  Buyer.Name@EXAMPLE.COM  ")
	require.NoError(t, err)
	require.Equal(t, "Buyer.Name@example.com", normalized)
	require.Equal(t, "Bu***@example.com", MaskShopBuyerEmail(normalized))
	for _, invalid := range []string{"", "missing-at.example.com", "a@b", "a@@b.com", "a..b@example.com", "a@.example.com"} {
		_, err := NormalizeShopBuyerEmail(invalid)
		require.Error(t, err, invalid)
	}
}

func TestShopRecoveryCodeIsDeterministicPerGenerationAndExpiry(t *testing.T) {
	t.Setenv("HEXLM_MASTER_SALT", base64.StdEncoding.EncodeToString([]byte("shop-recovery-test-master-salt")))
	ClearMasterKeyCache()
	t.Cleanup(ClearMasterKeyCache)

	expiresAt := time.Date(2026, 8, 8, 12, 0, 0, 0, time.UTC)
	first, err := DeriveShopRecoveryCode("order-1", "generation-1", expiresAt)
	require.NoError(t, err)
	second, err := DeriveShopRecoveryCode("order-1", "generation-1", expiresAt)
	require.NoError(t, err)
	require.Equal(t, first, second)
	require.Len(t, first, 6)
	otherGeneration, err := DeriveShopRecoveryCode("order-1", "generation-2", expiresAt)
	require.NoError(t, err)
	require.NotEqual(t, first, otherGeneration)
	otherExpiry, err := DeriveShopRecoveryCode("order-1", "generation-1", expiresAt.Add(time.Minute))
	require.NoError(t, err)
	require.NotEqual(t, first, otherExpiry)
}

func TestShopTokenHashDoesNotNormalizeBearerValue(t *testing.T) {
	require.NotEqual(t, ShopTokenHash("token"), ShopTokenHash(" token"))
	require.Len(t, ShopTokenHash("token"), 64)
	require.True(t, ConstantTimeStringEqual("same", "same"))
	require.False(t, ConstantTimeStringEqual("same", "different"))
}
