/******************************************************************************
 *  File: internal/services/shop_order_security_test.go
 *  Description: Unit tests for shop_order_security module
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

package services

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"sync"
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
	require.NoError(t, db.AutoMigrate(&models.ShopOrderAccess{}, &models.ShopOrderPasswordFailure{}, &models.ShopOrderSession{}))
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

func TestShopOrderSessionLastUsedTouchIsThrottled(t *testing.T) {
	db := setupShopOrderSecurityTestDB(t)
	service := NewShopOrderSecurityService(db)
	now := time.Now().UTC().Truncate(time.Second)
	_, err := service.CreateOrderAccess(ShopOrderAccessInput{
		OrderID: "shop-order-session-touch", AppID: "shop-app-session-touch",
		BuyerEmail: "buyer@example.com", QueryPassword: "QueryPass123",
	})
	require.NoError(t, err)
	session, token, err := service.IssueOrderSession("shop-order-session-touch", "shop-app-session-touch", now, time.Hour)
	require.NoError(t, err)

	_, err = service.ValidateOrderSession(session.OrderID, token, now)
	require.NoError(t, err)
	var firstTouch models.ShopOrderSession
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&firstTouch).Error)
	require.NotNil(t, firstTouch.LastUsedAt)

	_, err = service.ValidateOrderSession(session.OrderID, token, now.Add(ShopOrderSessionTouchInterval/2))
	require.NoError(t, err)
	var throttledTouch models.ShopOrderSession
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&throttledTouch).Error)
	require.WithinDuration(t, *firstTouch.LastUsedAt, *throttledTouch.LastUsedAt, time.Millisecond)

	lastTouch := now.Add(ShopOrderSessionTouchInterval + time.Second)
	_, err = service.ValidateOrderSession(session.OrderID, token, lastTouch)
	require.NoError(t, err)
	var refreshedTouch models.ShopOrderSession
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&refreshedTouch).Error)
	require.WithinDuration(t, lastTouch, *refreshedTouch.LastUsedAt, time.Millisecond)
}

func TestShopOrderSessionValidationRechecksRecentlyUsedSession(t *testing.T) {
	db := setupShopOrderSecurityTestDB(t)
	service := NewShopOrderSecurityService(db)
	now := time.Now().UTC().Truncate(time.Second)
	_, err := service.CreateOrderAccess(ShopOrderAccessInput{
		OrderID: "shop-order-session-revocation", AppID: "shop-app-session-revocation",
		BuyerEmail: "buyer@example.com", QueryPassword: "QueryPass123",
	})
	require.NoError(t, err)
	session, token, err := service.IssueOrderSession("shop-order-session-revocation", "shop-app-session-revocation", now, time.Hour)
	require.NoError(t, err)
	_, err = service.ValidateOrderSession(session.OrderID, token, now)
	require.NoError(t, err)
	var recentlyUsed models.ShopOrderSession
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&recentlyUsed).Error)

	revokedAt := now.Add(10 * time.Second)
	require.NoError(t, db.Model(&models.ShopOrderSession{}).
		Where("session_id = ?", session.SessionID).
		Update("revoked_at", revokedAt).Error)
	err = service.touchOrderSession(context.Background(), &recentlyUsed, now.Add(ShopOrderSessionTouchInterval/2))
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

func TestShopOrderRecoveryCooldownUsesLastSentAt(t *testing.T) {
	db := setupShopOrderSecurityTestDB(t)
	service := NewShopOrderSecurityService(db)
	_, err := service.CreateOrderAccess(ShopOrderAccessInput{
		OrderID: "shop-order-security-cooldown", AppID: "shop-app-security-cooldown",
		BuyerEmail: "buyer@example.com", QueryPassword: "QueryPass123",
	})
	require.NoError(t, err)
	now := time.Now().UTC().Truncate(time.Second)
	access, err := service.BeginRecovery("shop-order-security-cooldown", "buyer@example.com", now)
	require.NoError(t, err)
	require.NotNil(t, access)
	require.NotNil(t, access.RecoveryCodeLastSentAt)

	// A failed-code write updates the generic row timestamp, but must not move
	// the send cooldown forward from the actual delivery time.
	require.ErrorIs(t, service.ResetQueryPassword(access.OrderID, access.RecoveryGenerationID, "000000", "NewQueryPass123", now.Add(30*time.Second)), ErrShopRecoveryInvalid)
	updatedAt := now.Add(5 * time.Minute)
	require.NoError(t, db.Model(&models.ShopOrderAccess{}).
		Where("access_id = ?", access.AccessID).
		Update("updated_at", updatedAt).Error)

	resent, err := service.BeginRecovery(access.OrderID, "buyer@example.com", now.Add(ShopRecoverySendCooldown+time.Second))
	require.NoError(t, err)
	require.NotNil(t, resent)
	require.NotEqual(t, access.RecoveryGenerationID, resent.RecoveryGenerationID)
}

func TestShopOrderPasswordFailureKeyUsesOpaqueDomainSeparatedDigests(t *testing.T) {
	setupShopOrderSecurityTestDB(t)
	orderID := "raw-order-identifier"
	sourceIP := "203.0.113.42"
	key, err := shopOrderPasswordFailureKey(sourceIP, orderID)
	require.NoError(t, err)
	require.NotContains(t, key, orderID)
	require.NotContains(t, key, sourceIP)

	otherIPKey, err := shopOrderPasswordFailureKey("203.0.113.43", orderID)
	require.NoError(t, err)
	require.NotEqual(t, key, otherIPKey)
	otherOrderKey, err := shopOrderPasswordFailureKey(sourceIP, "another-order")
	require.NoError(t, err)
	require.NotEqual(t, key, otherOrderKey)
}

func TestShopOrderPasswordFailureLimitCoversUnknownOrdersAndSeparatesSources(t *testing.T) {
	db := setupShopOrderSecurityTestDB(t)
	service := NewShopOrderSecurityService(db)
	service.passwordFailureStore = newShopOrderPasswordFailureStore(16)
	now := time.Now().UTC().Truncate(time.Second)
	orderID := "missing-order-for-password-limit"
	sourceIP := "203.0.113.50"

	for attempt := 0; attempt < ShopOrderPasswordMaxFailures; attempt++ {
		currentService := service
		if attempt == ShopOrderPasswordMaxFailures-1 {
			currentService = NewShopOrderSecurityService(db)
		}
		_, err := currentService.VerifyOrderPasswordFromIPAtContext(context.Background(), orderID, "WrongPass123", sourceIP, now.Add(time.Duration(attempt)*time.Second))
		if attempt == ShopOrderPasswordMaxFailures-1 {
			require.ErrorIs(t, err, ErrShopQueryPasswordRateLimited)
		} else {
			require.ErrorIs(t, err, ErrShopQueryPasswordInvalid)
		}
	}

	// A locked bucket rejects both the same unknown order and a correct-looking
	// password without revealing whether the order exists.
	_, err := service.VerifyOrderPasswordFromIPAtContext(context.Background(), orderID, "AnotherPass123", sourceIP, now.Add(6*time.Second))
	require.ErrorIs(t, err, ErrShopQueryPasswordRateLimited)

	// The same source may still query a different order, and another source may
	// still query this order.
	_, err = service.VerifyOrderPasswordFromIPAtContext(context.Background(), "different-missing-order", "WrongPass123", sourceIP, now.Add(7*time.Second))
	require.ErrorIs(t, err, ErrShopQueryPasswordInvalid)
	_, err = service.VerifyOrderPasswordFromIPAtContext(context.Background(), orderID, "WrongPass123", "203.0.113.51", now.Add(8*time.Second))
	require.ErrorIs(t, err, ErrShopQueryPasswordInvalid)

	// Cooldown expiry starts a fresh streak.
	_, err = service.VerifyOrderPasswordFromIPAtContext(context.Background(), orderID, "WrongPass123", sourceIP, now.Add(ShopOrderPasswordCooldown+5*time.Second))
	require.ErrorIs(t, err, ErrShopQueryPasswordInvalid)
}

func TestShopOrderPasswordSuccessClearsFailureStreak(t *testing.T) {
	db := setupShopOrderSecurityTestDB(t)
	service := NewShopOrderSecurityService(db)
	service.passwordFailureStore = newShopOrderPasswordFailureStore(16)
	_, err := service.CreateOrderAccess(ShopOrderAccessInput{
		OrderID:       "known-order-password-limit",
		AppID:         "known-order-password-app",
		BuyerEmail:    "buyer@example.com",
		QueryPassword: "test-password",
	})
	require.NoError(t, err)
	now := time.Now().UTC().Truncate(time.Second)
	sourceIP := "198.51.100.20"

	for attempt := 0; attempt < ShopOrderPasswordMaxFailures-1; attempt++ {
		_, err = service.VerifyOrderPasswordFromIPAtContext(context.Background(), "known-order-password-limit", "WrongPass123", sourceIP, now.Add(time.Duration(attempt)*time.Second))
		require.ErrorIs(t, err, ErrShopQueryPasswordInvalid)
	}
	access, err := service.VerifyOrderPasswordFromIPAtContext(context.Background(), "known-order-password-limit", "test-password", sourceIP, now.Add(4*time.Second))
	require.NoError(t, err)
	require.NotNil(t, access)

	// Four new failures must remain below the threshold, proving the success
	// removed the previous four-failure streak.
	for attempt := 0; attempt < ShopOrderPasswordMaxFailures-1; attempt++ {
		_, err = service.VerifyOrderPasswordFromIPAtContext(context.Background(), "known-order-password-limit", "WrongPass123", sourceIP, now.Add(5*time.Second+time.Duration(attempt)*time.Second))
		require.ErrorIs(t, err, ErrShopQueryPasswordInvalid)
	}
	_, err = service.VerifyOrderPasswordFromIPAtContext(context.Background(), "known-order-password-limit", "WrongPass123", sourceIP, now.Add(9*time.Second))
	require.ErrorIs(t, err, ErrShopQueryPasswordRateLimited)
}

func TestShopEmailOrderLookupScopesByAppAndLimitsRecentOrders(t *testing.T) {
	db := setupShopOrderSecurityTestDB(t)
	service := NewShopOrderSecurityService(db)
	service.passwordFailureStore = newShopOrderPasswordFailureStore(32)
	for index := 0; index < ShopEmailOrderLookupLimit+1; index++ {
		_, err := service.CreateOrderAccess(ShopOrderAccessInput{
			OrderID:       fmt.Sprintf("email-order-%d", index),
			AppID:         "email-lookup-app",
			BuyerEmail:    "buyer@example.test",
			QueryPassword: "EmailPass123",
		})
		require.NoError(t, err)
	}
	_, err := service.CreateOrderAccess(ShopOrderAccessInput{
		OrderID:       "email-order-other-app",
		AppID:         "email-lookup-other-app",
		BuyerEmail:    "buyer@example.test",
		QueryPassword: "EmailPass123",
	})
	require.NoError(t, err)

	matched, err := service.VerifyOrdersByEmailFromIPAtContext(context.Background(), "email-lookup-app", " buyer@EXAMPLE.TEST ", "EmailPass123", "198.51.100.80", time.Now().UTC())
	require.NoError(t, err)
	require.Len(t, matched, ShopEmailOrderLookupLimit)
	for _, access := range matched {
		require.Equal(t, "email-lookup-app", access.AppID)
	}

	_, err = service.VerifyOrdersByEmailFromIPAtContext(context.Background(), "email-lookup-other-app", "buyer@example.test", "EmailPass123", "198.51.100.80", time.Now().UTC())
	require.NoError(t, err)
}

func TestShopEmailOrderLookupUsesOneErrorForUnknownEmailOrPassword(t *testing.T) {
	db := setupShopOrderSecurityTestDB(t)
	service := NewShopOrderSecurityService(db)
	service.passwordFailureStore = newShopOrderPasswordFailureStore(32)
	_, err := service.CreateOrderAccess(ShopOrderAccessInput{
		OrderID:       "email-error-order",
		AppID:         "email-error-app",
		BuyerEmail:    "buyer@example.test",
		QueryPassword: "EmailPass123",
	})
	require.NoError(t, err)

	_, unknownErr := service.VerifyOrdersByEmailFromIPAtContext(context.Background(), "email-error-app", "unknown@example.test", "EmailPass123", "198.51.100.81", time.Now().UTC())
	_, wrongPasswordErr := service.VerifyOrdersByEmailFromIPAtContext(context.Background(), "email-error-app", "buyer@example.test", "WrongPass123", "198.51.100.82", time.Now().UTC())
	require.ErrorIs(t, unknownErr, ErrShopQueryPasswordInvalid)
	require.ErrorIs(t, wrongPasswordErr, ErrShopQueryPasswordInvalid)
}

func TestShopOrderPasswordFailureStoreIsBoundedAndConcurrent(t *testing.T) {
	setupShopOrderSecurityTestDB(t)
	store := newShopOrderPasswordFailureStore(8)
	now := time.Now().UTC().Truncate(time.Second)
	const workers = 64
	var waitGroup sync.WaitGroup
	waitGroup.Add(workers)
	for worker := 0; worker < workers; worker++ {
		go func(worker int) {
			defer waitGroup.Done()
			for attempt := 0; attempt < 4; attempt++ {
				store.recordFailure(fmt.Sprintf("opaque-key-%d", worker%32), now.Add(time.Duration(attempt)*time.Millisecond))
			}
		}(worker)
	}
	waitGroup.Wait()

	store.mu.Lock()
	entryCount := len(store.entries)
	store.mu.Unlock()
	require.LessOrEqual(t, entryCount, 8)
}
