package services

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupShopOrderSecurityTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	t.Setenv("HEXLM_MASTER_SALT", base64.StdEncoding.EncodeToString([]byte("shop-order-security-test-master-salt")))
	kit.ClearMasterKeyCache()
	db, err := gorm.Open(sqlite.Open("file:"+strings.ReplaceAll(t.Name(), "/", "-")+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.ShopOrderAccess{}, &models.ShopOrderSession{}))
	t.Cleanup(kit.ClearMasterKeyCache)
	return db
}

func TestShopQueryPasswordHashUsesVersionedSHA256BcryptWithoutTruncation(t *testing.T) {
	password := strings.Repeat("界", 64)
	hash, err := HashShopQueryPassword(password)
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(hash, ShopQueryPasswordHashPrefix))
	valid, err := VerifyShopQueryPassword(password, hash)
	require.NoError(t, err)
	require.True(t, valid)
	valid, err = VerifyShopQueryPassword(strings.Repeat("界", 63), hash)
	require.NoError(t, err)
	require.False(t, valid)
	for _, invalid := range []string{"short7", strings.Repeat("a", 65)} {
		_, err := HashShopQueryPassword(invalid)
		require.ErrorIs(t, err, ErrShopQueryPasswordInvalid)
	}
}

func TestShopQueryPasswordFailuresAlwaysUseTheBoundedBcryptPath(t *testing.T) {
	hash, err := HashShopQueryPassword("QueryPass123")
	require.NoError(t, err)

	originalSemaphore := shopBcryptSemaphore
	shopBcryptSemaphore = make(chan struct{}, 1)
	shopBcryptSemaphore <- struct{}{}
	t.Cleanup(func() { shopBcryptSemaphore = originalSemaphore })

	for _, testCase := range []struct {
		name     string
		password string
		hash     string
	}{
		{name: "invalid password length", password: "short", hash: hash},
		{name: "malformed persisted hash", password: "QueryPass123", hash: ShopQueryPasswordHashPrefix + "malformed"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			_, verifyErr := VerifyShopQueryPassword(testCase.password, testCase.hash)
			require.ErrorIs(t, verifyErr, ErrShopQueryPasswordBusy)
		})
	}
	require.ErrorIs(t, DummyShopQueryPasswordCheck("short"), ErrShopQueryPasswordBusy)
}

func TestShopOrderPasswordUnknownOrderPropagatesVerifierCapacity(t *testing.T) {
	db := setupShopOrderSecurityTestDB(t)
	service := NewShopOrderSecurityService(db)
	originalSemaphore := shopBcryptSemaphore
	shopBcryptSemaphore = make(chan struct{}, 1)
	shopBcryptSemaphore <- struct{}{}
	t.Cleanup(func() { shopBcryptSemaphore = originalSemaphore })

	_, err := service.VerifyOrderPassword("missing-order", "QueryPass123")
	require.ErrorIs(t, err, ErrShopQueryPasswordBusy)
}

func TestShopOrderSecurityPersistsProtectedEmailAndRotatesSessions(t *testing.T) {
	db := setupShopOrderSecurityTestDB(t)
	service := NewShopOrderSecurityService(db)
	access, err := service.CreateOrderAccess(ShopOrderAccessInput{
		OrderID:       "shop-order-security-1",
		AppID:         "shop-app-security-1",
		BuyerEmail:    " Buyer.Name@EXAMPLE.COM ",
		QueryPassword: "QueryPass123",
	})
	require.NoError(t, err)
	require.NotContains(t, access.EmailCiphertext, "Buyer.Name")
	require.NotContains(t, access.QueryPasswordHash, "QueryPass123")
	require.Equal(t, "Bu***@example.com", access.EmailPreview)
	decrypted, err := service.DecryptOrderEmail(access)
	require.NoError(t, err)
	require.Equal(t, "Buyer.Name@example.com", decrypted)

	now := time.Now().UTC().Truncate(time.Second)
	var tokens []string
	for i := 0; i < ShopOrderSessionLimit+1; i++ {
		_, token, err := service.IssueOrderSession("shop-order-security-1", "shop-app-security-1", now.Add(time.Duration(i)*time.Second), time.Hour)
		require.NoError(t, err)
		tokens = append(tokens, token)
	}
	_, err = service.ValidateOrderSession("shop-order-security-1", tokens[0], now.Add(10*time.Second))
	require.ErrorIs(t, err, ErrShopOrderSessionInvalid)
	_, err = service.ValidateOrderSession("shop-order-security-1", tokens[len(tokens)-1], now.Add(10*time.Second))
	require.NoError(t, err)
	_, _, err = service.IssueOrderSession("shop-order-security-1", "wrong-app", now.Add(11*time.Second), time.Hour)
	require.ErrorIs(t, err, ErrShopOrderSessionInvalid)
}

func TestShopOrderRecoveryInvalidatesOldGenerationAndLocksAfterFailures(t *testing.T) {
	db := setupShopOrderSecurityTestDB(t)
	service := NewShopOrderSecurityService(db)
	_, err := service.CreateOrderAccess(ShopOrderAccessInput{
		OrderID:       "shop-order-security-recovery",
		AppID:         "shop-app-security-recovery",
		BuyerEmail:    "buyer@example.com",
		QueryPassword: "QueryPass123",
	})
	require.NoError(t, err)
	now := time.Now().UTC().Truncate(time.Second)
	access, err := service.BeginRecovery("shop-order-security-recovery", "buyer@EXAMPLE.com", now.Add(2*time.Minute))
	require.NoError(t, err)
	require.NotNil(t, access)
	code, err := service.RecoveryCode(access)
	require.NoError(t, err)
	require.ErrorIs(t, service.ResetQueryPassword(access.OrderID, access.RecoveryGenerationID, "000000", "NewQueryPass123", now.Add(3*time.Minute)), ErrShopRecoveryInvalid)
	for i := 0; i < ShopRecoveryMaxFailures-1; i++ {
		wrongCode := "111111"
		if wrongCode == code {
			wrongCode = "111112"
		}
		err = service.ResetQueryPassword(access.OrderID, access.RecoveryGenerationID, wrongCode, "NewQueryPass123", now.Add(4*time.Minute+time.Duration(i)*time.Second))
		require.ErrorIs(t, err, ErrShopRecoveryInvalid)
	}
	var failedAccess models.ShopOrderAccess
	require.NoError(t, db.Where("order_id = ?", access.OrderID).First(&failedAccess).Error)
	require.Equal(t, ShopRecoveryMaxFailures, failedAccess.RecoveryCodeFailedAttempts)
	err = service.ResetQueryPassword(access.OrderID, access.RecoveryGenerationID, code, "NewQueryPass123", now.Add(5*time.Minute))
	require.ErrorIs(t, err, ErrShopRecoveryInvalid)

	newAccess, err := service.BeginRecovery(access.OrderID, "buyer@example.com", now.Add(20*time.Minute))
	require.NoError(t, err)
	require.NotNil(t, newAccess)
	require.NotEqual(t, access.RecoveryGenerationID, newAccess.RecoveryGenerationID)
	newCode, err := service.RecoveryCode(newAccess)
	require.NoError(t, err)
	require.NoError(t, service.ResetQueryPassword(access.OrderID, newAccess.RecoveryGenerationID, newCode, "NewQueryPass123", now.Add(21*time.Minute)))
	valid, err := VerifyShopQueryPassword("NewQueryPass123", newAccess.QueryPasswordHash)
	require.NoError(t, err)
	require.False(t, valid, "the in-memory access row predates the atomic password update")

	var stored models.ShopOrderAccess
	require.NoError(t, db.Where("order_id = ?", access.OrderID).First(&stored).Error)
	valid, err = VerifyShopQueryPassword("NewQueryPass123", stored.QueryPasswordHash)
	require.NoError(t, err)
	require.True(t, valid)
}

func TestShopOrderRecoverySendLimitResetsAfterWindow(t *testing.T) {
	db := setupShopOrderSecurityTestDB(t)
	service := NewShopOrderSecurityService(db)
	_, err := service.CreateOrderAccess(ShopOrderAccessInput{
		OrderID:       "shop-order-security-window",
		AppID:         "shop-app-security-window",
		BuyerEmail:    "buyer@example.com",
		QueryPassword: "QueryPass123",
	})
	require.NoError(t, err)
	now := time.Now().UTC().Truncate(time.Second)
	for i := 0; i < ShopRecoveryMaxSends; i++ {
		_, err = service.BeginRecovery("shop-order-security-window", "buyer@example.com", now.Add(time.Duration(i)*ShopRecoverySendCooldown+ShopRecoverySendCooldown))
		require.NoError(t, err)
	}
	_, err = service.BeginRecovery("shop-order-security-window", "buyer@example.com", now.Add(2*time.Hour))
	require.ErrorIs(t, err, ErrShopRecoveryRateLimited)
	access, err := service.BeginRecovery("shop-order-security-window", "buyer@example.com", now.Add(ShopRecoverySendWindow+ShopRecoverySendCooldown+time.Second))
	require.NoError(t, err)
	require.NotNil(t, access)
	require.Equal(t, 1, access.RecoveryCodeSendCount)
}
