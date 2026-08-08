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
	for _, input := range []string{"1.001", "0.1.0", "", "nan"} {
		_, err := ParseMinorAmount(input)
		require.Error(t, err, input)
	}
}

func TestPaymentProviderCapabilitiesExposeSafeRetryFacts(t *testing.T) {
	caps := DefaultProviderCapabilities("alipay")
	require.True(t, caps.CreateIdempotent)
	require.True(t, caps.DefinitivelyUnpaid)
	require.False(t, DefaultProviderCapabilities("unknown").CreateIdempotent)
}
