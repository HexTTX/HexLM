//go:build windows

/******************************************************************************
 *  File: api/system_windows_test.go
 *  Description: Unit tests for system_windows
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-25
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package api

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWindowsPDHInitClosesQueryAfterBaselineCollectionFailure(t *testing.T) {
	var closedQuery uintptr
	client := newWindowsPDHClient(windowsPDHCalls{
		openQuery: func(_ uintptr, _ uintptr, query *uintptr) (uintptr, uintptr, error) {
			*query = 42
			return 0, 0, nil
		},
		addCounter: func(_ uintptr, _ *uint16, _ uintptr, counter *uintptr) (uintptr, uintptr, error) {
			*counter = 84
			return 0, 0, nil
		},
		collectData: func(...uintptr) (uintptr, uintptr, error) { return 0xC0000BBA, 0, nil },
		closeQuery: func(args ...uintptr) (uintptr, uintptr, error) {
			closedQuery = args[0]
			return 0, 0, nil
		},
	})

	err := client.init()
	require.Error(t, err)
	require.Contains(t, err.Error(), "PdhCollectQueryData failed")
	require.Equal(t, uintptr(42), closedQuery)
	require.Zero(t, client.query)
	require.Zero(t, client.counter)
	require.False(t, client.inited)
}

func TestWindowsPDHInitResetsStateWhenCloseFails(t *testing.T) {
	client := newWindowsPDHClient(windowsPDHCalls{
		openQuery: func(_ uintptr, _ uintptr, query *uintptr) (uintptr, uintptr, error) {
			*query = 42
			return 0, 0, nil
		},
		addCounter:  func(uintptr, *uint16, uintptr, *uintptr) (uintptr, uintptr, error) { return 1, 0, nil },
		collectData: func(...uintptr) (uintptr, uintptr, error) { return 0, 0, nil },
		closeQuery:  func(...uintptr) (uintptr, uintptr, error) { return 2, 0, nil },
	})

	err := client.init()
	require.Error(t, err)
	require.Contains(t, err.Error(), "PdhAddCounterW failed: 1")
	require.Contains(t, err.Error(), "PdhCloseQuery failed: 2")
	require.Zero(t, client.query)
	require.Zero(t, client.counter)
	require.False(t, client.inited)
}

func TestWindowsPDHRejectsInvalidCounterStatus(t *testing.T) {
	client := newWindowsPDHClient(windowsPDHCalls{
		collectData: func(...uintptr) (uintptr, uintptr, error) { return 0, 0, nil },
		formattedValue: func(_ uintptr, _ uintptr, _ uintptr, value *PDH_FMT_COUNTERVALUE) (uintptr, uintptr, error) {
			value.CStatus = 0xC0000BC6
			value.DoubleValue = 99
			return 0, 0, nil
		},
	})

	_, err := client.collectCPUUsage()
	require.Error(t, err)
	require.Contains(t, err.Error(), "invalid counter status")
}

func TestWindowsPDHAcceptsDocumentedCounterStatusesAndClampsValue(t *testing.T) {
	for _, status := range []uint32{PDH_CSTATUS_VALID_DATA, PDH_CSTATUS_NEW_DATA} {
		t.Run("status", func(t *testing.T) {
			client := newWindowsPDHClient(windowsPDHCalls{
				collectData: func(...uintptr) (uintptr, uintptr, error) { return 0, 0, nil },
				formattedValue: func(_ uintptr, _ uintptr, _ uintptr, value *PDH_FMT_COUNTERVALUE) (uintptr, uintptr, error) {
					value.CStatus = status
					value.DoubleValue = 125
					return 0, 0, nil
				},
			})

			value, err := client.collectCPUUsage()
			require.NoError(t, err)
			require.Equal(t, 100.0, value)
		})
	}
}

func TestWindowsLinuxMemoryPlaceholderReturnsUnsupportedError(t *testing.T) {
	memory, err := readLinuxMemInfo()
	require.Nil(t, memory)
	require.Error(t, err)
	require.Contains(t, err.Error(), "not supported on Windows platform")
}
