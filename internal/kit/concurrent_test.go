/******************************************************************************
 *  File: internal/kit/concurrent_test.go
 *  Description: Unit tests for concurrent module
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

package kit

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// TestConcurrentGenerateAppID 测试并发生成应用 ID
func TestConcurrentGenerateAppID(t *testing.T) {
	const goroutines = 100
	const iterations = 100

	var wg sync.WaitGroup
	ids := make(chan string, goroutines*iterations)
	uniqueIDs := make(map[string]bool)
	var mu sync.Mutex

	startTime := time.Now()

	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < iterations; j++ {
				id := GenerateAppID()
				ids <- id

				mu.Lock()
				if uniqueIDs[id] {
					t.Errorf("Duplicate app ID generated: %s", id)
				}
				uniqueIDs[id] = true
				mu.Unlock()
			}
		}()
	}

	wg.Wait()
	close(ids)

	duration := time.Since(startTime)
	totalIDs := goroutines * iterations

	t.Logf("Generated %d unique IDs in %v (%.2f IDs/ms)", totalIDs, duration, float64(totalIDs)/float64(duration.Milliseconds()))
	assert.Equal(t, totalIDs, len(uniqueIDs), "All IDs should be unique")
}

// TestConcurrentGenerateSecretKey 测试并发生成密钥
func TestConcurrentGenerateSecretKey(t *testing.T) {
	const goroutines = 500
	const iterations = 50

	var wg sync.WaitGroup
	keys := make(chan string, goroutines*iterations)
	uniqueKeys := make(map[string]bool)
	var mu sync.Mutex

	startTime := time.Now()

	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < iterations; j++ {
				key, err := GenerateSecretKey()
				assert.NoError(t, err)
				keys <- key

				mu.Lock()
				if uniqueKeys[key] {
					t.Errorf("Duplicate secret key generated")
				}
				uniqueKeys[key] = true
				mu.Unlock()
			}
		}()
	}

	wg.Wait()
	close(keys)

	duration := time.Since(startTime)
	totalKeys := goroutines * iterations

	t.Logf("Generated %d unique keys in %v (%.2f keys/ms)", totalKeys, duration, float64(totalKeys)/float64(duration.Milliseconds()))
	assert.Equal(t, totalKeys, len(uniqueKeys), "All keys should be unique")
}

// TestConcurrentGenerateMLKEM768Keys 测试并发生成 MLKEM-768 密钥对
func TestConcurrentGenerateMLKEM768Keys(t *testing.T) {
	const goroutines = 100
	const iterations = 10

	var wg sync.WaitGroup
	var successCount int64
	var errorCount int64
	var mu sync.Mutex
	keyPairs := make(map[string]bool)

	startTime := time.Now()

	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < iterations; j++ {
				pubKey, privKey, err := GenerateMLKEM768Keys()
				if err != nil {
					atomic.AddInt64(&errorCount, 1)
					continue
				}

				atomic.AddInt64(&successCount, 1)

				mu.Lock()
				keyPair := pubKey + privKey
				if keyPairs[keyPair] {
					t.Errorf("Duplicate MLKEM-768 key pair generated")
				}
				keyPairs[keyPair] = true
				mu.Unlock()
			}
		}()
	}

	wg.Wait()

	duration := time.Since(startTime)
	totalAttempts := goroutines * iterations

	t.Logf("Generated %d/%d MLKEM-768 key pairs in %v (%.2f pairs/ms)",
		successCount, totalAttempts, duration, float64(successCount)/float64(duration.Milliseconds()))
	t.Logf("Errors: %d", errorCount)

	assert.Equal(t, int64(0), errorCount, "No errors should occur")
	assert.Equal(t, int64(totalAttempts), successCount, "All attempts should succeed")
	assert.Equal(t, int(totalAttempts), len(keyPairs), "All key pairs should be unique")
}

// TestConcurrentGenerateEd25519Keys 测试并发生成 Ed25519 密钥对
func TestConcurrentGenerateEd25519Keys(t *testing.T) {
	const goroutines = 100
	const iterations = 10

	var wg sync.WaitGroup
	var successCount int64
	var errorCount int64
	var mu sync.Mutex
	keyPairs := make(map[string]bool)

	startTime := time.Now()

	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < iterations; j++ {
				pubKey, privKey, err := GenerateEd25519Keys()
				if err != nil {
					atomic.AddInt64(&errorCount, 1)
					continue
				}

				atomic.AddInt64(&successCount, 1)

				mu.Lock()
				keyPair := pubKey + privKey
				if keyPairs[keyPair] {
					t.Errorf("Duplicate Ed25519 key pair generated")
				}
				keyPairs[keyPair] = true
				mu.Unlock()
			}
		}()
	}

	wg.Wait()

	duration := time.Since(startTime)
	totalAttempts := goroutines * iterations

	t.Logf("Generated %d/%d Ed25519 key pairs in %v (%.2f pairs/ms)",
		successCount, totalAttempts, duration, float64(successCount)/float64(duration.Milliseconds()))
	t.Logf("Errors: %d", errorCount)

	assert.Equal(t, int64(0), errorCount, "No errors should occur")
	assert.Equal(t, int64(totalAttempts), successCount, "All attempts should succeed")
	assert.Equal(t, int(totalAttempts), len(keyPairs), "All key pairs should be unique")
}

// TestConcurrentEncryptDecrypt 测试并发加密解密
func TestConcurrentEncryptDecrypt(t *testing.T) {
	const goroutines = 100
	const iterations = 50

	var wg sync.WaitGroup
	var successCount int64
	var errorCount int64

	startTime := time.Now()

	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			plaintext := fmt.Sprintf("test-data-%d", id)
			runEncryptDecryptWorker(t, plaintext, iterations, &successCount, &errorCount)
		}(i)
	}

	wg.Wait()

	duration := time.Since(startTime)
	totalOperations := goroutines * iterations

	t.Logf("Completed %d/%d encrypt/decrypt operations in %v (%.2f ops/ms)",
		successCount, totalOperations, duration, float64(successCount)/float64(duration.Milliseconds()))
	t.Logf("Errors: %d", errorCount)

	assert.Equal(t, int64(0), errorCount, "No errors should occur")
	assert.Equal(t, int64(totalOperations), successCount, "All operations should succeed")
}

func runEncryptDecryptWorker(t *testing.T, plaintext string, iterations int, successCount, errorCount *int64) {
	t.Helper()
	for range iterations {
		if runEncryptDecryptIteration(t, plaintext) {
			atomic.AddInt64(successCount, 1)
			continue
		}
		atomic.AddInt64(errorCount, 1)
	}
}

func runEncryptDecryptIteration(t *testing.T, plaintext string) bool {
	t.Helper()
	encrypted, err := EncryptKey(plaintext)
	if err != nil {
		t.Errorf("Encrypt failed: %v", err)
		return false
	}
	decrypted, err := DecryptKey(encrypted)
	if err != nil {
		t.Errorf("Decrypt failed: %v", err)
		return false
	}
	if decrypted != plaintext {
		t.Errorf("Decrypted data mismatch: expected %s, got %s", plaintext, decrypted)
		return false
	}
	return true
}

// TestConcurrentRateLimiting 测试并发限流
func TestConcurrentRateLimiting(t *testing.T) {
	rl := NewTokenBucketLimiter(10, 100) // capacity 10, rate 100 req/s

	const goroutines = 50
	const requestsPerGoroutine = 20
	totalRequests := goroutines * requestsPerGoroutine

	var wg sync.WaitGroup
	var allowedCount int64
	var deniedCount int64
	var mu sync.Mutex
	allowTimes := make([]time.Time, 0, totalRequests)

	startTime := time.Now()

	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			runRateLimitWorker(t, rl, requestsPerGoroutine, "test-ip", &allowedCount, &deniedCount, &mu, &allowTimes)
		}()
	}

	wg.Wait()

	duration := time.Since(startTime)

	t.Logf("Rate limiting test completed in %v", duration)
	t.Logf("Allowed: %d, Denied: %d, Total: %d", allowedCount, deniedCount, totalRequests)
	t.Logf("Rate: %.2f req/s", float64(allowedCount)/float64(duration.Seconds()))

	// 验证限流效果
	assert.LessOrEqual(t, int64(totalRequests), allowedCount+deniedCount, "Total should match")

	// 验证允许的请求数在合理范围内
	// 100 req/s * duration (s) + burst (10)
	expectedMax := int64(float64(duration.Seconds())*100 + 10)
	assert.LessOrEqual(t, allowedCount, expectedMax, "Allowed requests should not exceed rate limit")
}

func runRateLimitWorker(t *testing.T, rl *TokenBucketLimiter, requests int, ip string, allowedCount, deniedCount *int64, mu *sync.Mutex, allowTimes *[]time.Time) {
	t.Helper()
	for range requests {
		allowed, err := rl.Allow(context.Background(), ip)
		if err != nil {
			t.Errorf("Rate limiter error: %v", err)
			continue
		}
		if allowed {
			atomic.AddInt64(allowedCount, 1)
			mu.Lock()
			*allowTimes = append(*allowTimes, time.Now())
			mu.Unlock()
		} else {
			atomic.AddInt64(deniedCount, 1)
		}
		// 小延迟，模拟真实请求间隔
		time.Sleep(time.Millisecond * 5)
	}
}

// TestConcurrentMultipleIPs 测试多个 IP 并发限流
func TestConcurrentMultipleIPs(t *testing.T) {
	rl := NewTokenBucketLimiter(3, 10) // capacity 3, rate 10 req/s

	const numIPs = 10
	const requestsPerIP = 5

	var wg sync.WaitGroup
	results := make(map[string]int64)
	var mu sync.Mutex

	for ip := 0; ip < numIPs; ip++ {
		ipAddr := fmt.Sprintf("192.168.1.%d", ip+1)
		wg.Add(1)
		go func(addr string) {
			defer wg.Done()
			allowed := runMultipleIPWorker(t, rl, requestsPerIP, addr)
			mu.Lock()
			results[addr] = allowed
			mu.Unlock()
		}(ipAddr)
	}

	wg.Wait()

	t.Logf("Rate limiting results for %d IPs:", numIPs)
	for ip, allowed := range results {
		t.Logf("  %s: %d allowed", ip, allowed)
		// 每个 IP 应该至少允许 3 个请求（burst）
		assert.GreaterOrEqual(t, allowed, int64(3), "Each IP should allow at least burst size")
	}
}

func runMultipleIPWorker(t *testing.T, rl *TokenBucketLimiter, requests int, addr string) int64 {
	t.Helper()
	var allowed int64
	for range requests {
		allowedReq, err := rl.Allow(context.Background(), addr)
		if err != nil {
			t.Errorf("Rate limiter error: %v", err)
			continue
		}
		if allowedReq {
			allowed++
		}
		time.Sleep(time.Millisecond * 10)
	}
	return allowed
}

// TestConcurrentStress 测试高并发压力测试
func TestConcurrentStress(t *testing.T) {
	const goroutines = 1000
	const operationsPerGoroutine = 100

	var wg sync.WaitGroup
	var totalOperations int64
	var errors int64

	startTime := time.Now()

	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < operationsPerGoroutine; j++ {
				if runStressOperation(id, j) {
					atomic.AddInt64(&totalOperations, 1)
					continue
				}
				atomic.AddInt64(&errors, 1)
			}
		}(i)
	}

	wg.Wait()

	duration := time.Since(startTime)
	expectedOperations := int64(goroutines * operationsPerGoroutine)

	t.Logf("Stress test completed:")
	t.Logf("  Total operations: %d/%d", totalOperations, expectedOperations)
	t.Logf("  Duration: %v", duration)
	t.Logf("  Throughput: %.2f ops/ms", float64(totalOperations)/float64(duration.Milliseconds()))
	t.Logf("  Errors: %d", errors)
	t.Logf("  Success rate: %.2f%%", float64(totalOperations)/float64(expectedOperations)*100)

	assert.Equal(t, expectedOperations, totalOperations, "All operations should succeed")
	assert.Equal(t, int64(0), errors, "No errors should occur")
}

func runStressOperation(id, iteration int) bool {
	appID := GenerateAppID()
	secretKey, err := GenerateSecretKey()
	if err != nil {
		return false
	}
	encrypted, err := EncryptKey(fmt.Sprintf("data-%d-%d", id, iteration))
	if err != nil {
		return false
	}
	if _, err = DecryptKey(encrypted); err != nil {
		return false
	}
	return len(appID) > 0 && len(secretKey) == 64
}

// TestConcurrentRaceCondition 测试竞态条件
func TestConcurrentRaceCondition(t *testing.T) {
	const goroutines = 100
	const iterations = 1000

	sharedCounter := int64(0)
	var wg sync.WaitGroup

	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < iterations; j++ {
				atomic.AddInt64(&sharedCounter, 1)
			}
		}()
	}

	wg.Wait()

	expected := int64(goroutines * iterations)
	assert.Equal(t, expected, sharedCounter, "Counter should match expected value without race condition")
}

// BenchmarkGenerateAppID 基准测试：生成应用 ID
func BenchmarkGenerateAppID(b *testing.B) {
	for i := 0; i < b.N; i++ {
		GenerateAppID()
	}
}

// BenchmarkGenerateSecretKey 基准测试：生成密钥
func BenchmarkGenerateSecretKey(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_, _ = GenerateSecretKey()
	}
}

// BenchmarkGenerateMLKEM768Keys 基准测试：生成 MLKEM-768 密钥对
func BenchmarkGenerateMLKEM768Keys(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_, _, _ = GenerateMLKEM768Keys()
	}
}

// BenchmarkGenerateEd25519Keys 基准测试：生成 Ed25519 密钥对
func BenchmarkGenerateEd25519Keys(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_, _, _ = GenerateEd25519Keys()
	}
}

// BenchmarkEncryptDecrypt 基准测试：加密解密
func BenchmarkEncryptDecrypt(b *testing.B) {
	plaintext := "test-data"
	for i := 0; i < b.N; i++ {
		encrypted, _ := EncryptKey(plaintext)
		_, _ = DecryptKey(encrypted)
	}
}

// BenchmarkRateLimiter 基准测试：限流器
func BenchmarkRateLimiter(b *testing.B) {
	rl := NewTokenBucketLimiter(100, 1000)
	ctx := context.Background()

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			_, _ = rl.Allow(ctx, "test-ip")
		}
	})
}
