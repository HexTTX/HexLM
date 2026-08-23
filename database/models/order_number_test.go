/******************************************************************************
 *  File: database/models/order_number_test.go
 *  Description: Unit tests for order_number module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-13
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package models

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestOrderNumberGeneratorAdvancesWithinSameMillisecond(t *testing.T) {
	generator := orderNumberGenerator{}
	now := time.Date(2026, time.August, 13, 6, 50, 1, 123_000_000, time.UTC)

	first := generator.next(now)
	second := generator.next(now)

	require.Equal(t, "ORD20260813065001123000000", first)
	require.Equal(t, "ORD20260813065001123000001", second)
	require.Len(t, first, 26)
	require.LessOrEqual(t, len(first), 32)
}

func TestOrderNumberGeneratorAdvancesLogicalTimeAtSequenceLimit(t *testing.T) {
	now := time.Date(2026, time.August, 13, 6, 50, 1, 123_000_000, time.UTC)
	generator := orderNumberGenerator{
		lastMillisecond: now.UnixMilli(),
		sequence:        orderNumberSequenceLimit - 1,
	}

	orderNo := generator.next(now)

	require.Equal(t, "ORD20260813065001124000000", orderNo)
}

func TestOrderNumberGeneratorIsConcurrentUnique(t *testing.T) {
	const count = 1_000
	generator := orderNumberGenerator{}
	now := time.Date(2026, time.August, 13, 6, 50, 1, 123_000_000, time.UTC)
	orderNos := make(chan string, count)
	var waitGroup sync.WaitGroup
	waitGroup.Add(count)
	for range count {
		go func() {
			defer waitGroup.Done()
			orderNos <- generator.next(now)
		}()
	}
	waitGroup.Wait()
	close(orderNos)

	seen := make(map[string]struct{}, count)
	for orderNo := range orderNos {
		require.Len(t, orderNo, 26)
		require.LessOrEqual(t, len(orderNo), 32)
		_, duplicate := seen[orderNo]
		require.False(t, duplicate, "generated duplicate order number %q", orderNo)
		seen[orderNo] = struct{}{}
	}
	require.Len(t, seen, count)
}
