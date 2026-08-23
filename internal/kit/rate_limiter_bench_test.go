/******************************************************************************
 *  File: internal/kit/rate_limiter_bench_test.go
 *  Description: Unit tests for rate_limiter_bench module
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
	"strconv"
	"testing"
	"time"
)

func BenchmarkTokenBucketLimiterAllowSameKey(b *testing.B) {
	limiter := NewTokenBucketLimiter(int64(b.N)+1000, float64(b.N)+1000)
	ctx := context.Background()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		allowed, err := limiter.Allow(ctx, "bench-ip")
		if err != nil {
			b.Fatal(err)
		}
		if !allowed {
			b.Fatal("request should be allowed")
		}
	}
}

func BenchmarkTokenBucketLimiterAllowManyKeys(b *testing.B) {
	limiter := NewTokenBucketLimiterWithMax(100, float64(b.N)+1000, b.N+100)
	ctx := context.Background()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		allowed, err := limiter.Allow(ctx, "bench-ip-"+strconv.Itoa(i))
		if err != nil {
			b.Fatal(err)
		}
		if !allowed {
			b.Fatal("request should be allowed")
		}
	}
}

func BenchmarkSlidingWindowLimiterAllowSameKey(b *testing.B) {
	limiter := NewSlidingWindowLimiter(time.Minute, int64(b.N)+1000)
	ctx := context.Background()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		allowed, err := limiter.Allow(ctx, "bench-ip")
		if err != nil {
			b.Fatal(err)
		}
		if !allowed {
			b.Fatal("request should be allowed")
		}
	}
}
