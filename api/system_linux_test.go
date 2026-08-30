//go:build linux

/******************************************************************************
 *  File: api/system_linux_test.go
 *  Description: Unit tests for system_linux
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-24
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
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseLinuxCPUTimesRejectsMalformedCounter(t *testing.T) {
	data := []byte("cpu 10 bad 20 30 40 50 60\n")

	_, err := parseLinuxCPUTimes(data)
	require.Error(t, err)
	require.Contains(t, err.Error(), "nice")
}

func TestParseLinuxCPUTimesReadsValidCounters(t *testing.T) {
	data := []byte("cpu 10 20 30 40 50 60 70 80\n")

	times, err := parseLinuxCPUTimes(data)
	require.NoError(t, err)
	require.Equal(t, uint64(10), times.User)
	require.Equal(t, uint64(80), times.Steal)
	require.Equal(t, uint64(360), times.Total)
}

func TestParseLinuxCPUTimesSupportsLegacyCountersWithoutSteal(t *testing.T) {
	times, err := parseLinuxCPUTimes([]byte("cpu 10 20 30 40 50 60 70\n"))
	require.NoError(t, err)
	require.Zero(t, times.Steal)
	require.Equal(t, uint64(280), times.Total)
}

func TestCalculateLinuxCPUUsageRejectsCounterRegression(t *testing.T) {
	t1, err := parseLinuxCPUTimes([]byte("cpu 10 20 30 40 50 60 70 80\n"))
	require.NoError(t, err)
	t2, err := parseLinuxCPUTimes([]byte("cpu 10 20 30 39 50 60 70 80\n"))
	require.NoError(t, err)

	_, err = calculateLinuxCPUUsage(t1, t2)
	require.Error(t, err)
	require.True(t, strings.Contains(err.Error(), "regressed"))
}
