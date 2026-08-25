/******************************************************************************
 *  File: payment/canonical_money_test.go
 *  Description: Unit tests for canonical_money module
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

package payment

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseMinorAmountRejectsLossyDecimals(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  int64
	}{
		{input: "0.01", want: 1},
		{input: "12.30", want: 1230},
		{input: "-1.00", want: -100},
	} {
		got, err := ParseMinorAmount(tc.input)
		require.NoError(t, err, tc.input)
		require.Equal(t, tc.want, got, tc.input)
	}
	for _, input := range []string{"1.001", "0.1.0", ".1", "1.", ".", "", "nan"} {
		_, err := ParseMinorAmount(input)
		require.Error(t, err, input)
	}
}

func TestRegistryRejectsInvalidAndDuplicateProviders(t *testing.T) {
	var registry Registry
	factory := func(ChannelConfig) (Provider, error) { return nil, nil }

	require.NoError(t, registry.Register("demo", factory))
	requirePaymentErrorCode(t, registry.Register("demo", factory), ErrCodeConfigInvalid)
	requirePaymentErrorCode(t, registry.Register("", factory), ErrCodeConfigInvalid)
	requirePaymentErrorCode(t, registry.Register("nil", nil), ErrCodeConfigInvalid)

	require.NoError(t, registry.Register("other", factory))
}

func TestPaymentProviderCapabilitiesExposeSafeRetryFacts(t *testing.T) {
	caps := DefaultProviderCapabilities("alipay")
	require.True(t, caps.CreateIdempotent)
	require.True(t, caps.DefinitivelyUnpaid)
	require.False(t, DefaultProviderCapabilities("unknown").CreateIdempotent)
}
