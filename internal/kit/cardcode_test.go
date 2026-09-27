package kit

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"
)

var groupedCardCode = regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{5}(-[0-9A-HJKMNP-TV-Z]{5}){3}$`)

func TestDeriveCardCodeIsStablePerRowAndPerKey(t *testing.T) {
	first, err := DeriveCardCode("redeem-code-1")
	require.NoError(t, err)
	require.Regexp(t, groupedCardCode, first)

	again, err := DeriveCardCode("redeem-code-1")
	require.NoError(t, err)
	require.Equal(t, first, again, "order pages rely on showing the same number again")

	other, err := DeriveCardCode("redeem-code-2")
	require.NoError(t, err)
	require.NotEqual(t, first, other)

	useFreshServerSecrets(t)
	rotated, err := DeriveCardCode("redeem-code-1")
	require.NoError(t, err)
	require.NotEqual(t, first, rotated, "the number must depend on the card derive key")

	_, err = DeriveCardCode("  ")
	require.Error(t, err)
}

func TestEncodeCardSymbolsReadsFiveBitsPerSymbolMostSignificantFirst(t *testing.T) {
	// Pack the symbol values 0..19 into bits and expect them back in alphabet order.
	digest := make([]byte, 32)
	for index := 0; index < 20; index++ {
		for bit := 0; bit < 5; bit++ {
			if index>>(4-bit)&1 == 1 {
				position := index*5 + bit
				digest[position/8] |= 0x80 >> (position % 8)
			}
		}
	}
	require.Equal(t, "0123456789ABCDEFGHJK", encodeCardSymbols(digest))

	allOnes := make([]byte, 32)
	for index := range allOnes {
		allOnes[index] = 0xff
	}
	require.Equal(t, "ZZZZZZZZZZZZZZZZZZZZ", encodeCardSymbols(allOnes))
}

func TestNormalizeCardCodeFollowsCrockfordDecoding(t *testing.T) {
	normalized, err := NormalizeCardCode(" abcde-12345 fghjk-67890 ")
	require.NoError(t, err)
	require.Equal(t, "ABCDE12345FGHJK67890", normalized)

	substituted, err := NormalizeCardCode("OIL00-11111-22222-33333")
	require.NoError(t, err)
	require.Equal(t, "01100111112222233333", substituted)

	for _, bad := range []string{"", "ABCDE-12345-FGHJK-6789", "ABCDE-12345-FGHJK-678901", "ABCDE-12345-FGHJK-6789U", "ABCDE-12345-FGHJK-6789*", "ABCDE-12345-FGHJK-6789é"} {
		_, err := NormalizeCardCode(bad)
		require.ErrorIs(t, err, ErrCardCodeInvalid, bad)
	}
}

func TestCardCodeHashIsSHA256OfTheNormalizedNumber(t *testing.T) {
	sum := sha256.Sum256([]byte("ABCDE12345FGHJK67890"))
	require.Equal(t, hex.EncodeToString(sum[:]), CardCodeHash("ABCDE12345FGHJK67890"))

	grouped, err := HashCardCode("ABCDE-12345-FGHJK-67890")
	require.NoError(t, err)
	typed, err := HashCardCode("abcde 12345 fghjk 67890")
	require.NoError(t, err)
	require.Equal(t, CardCodeHash("ABCDE12345FGHJK67890"), grouped)
	require.Equal(t, grouped, typed)

	derived, err := DeriveCardCode("redeem-code-1")
	require.NoError(t, err)
	fromDerived, err := HashCardCode(derived)
	require.NoError(t, err)
	normalized, err := NormalizeCardCode(derived)
	require.NoError(t, err)
	require.Equal(t, CardCodeHash(normalized), fromDerived)
	require.Equal(t, FormatCardCode(normalized), derived)
}
