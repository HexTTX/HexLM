package services

import (
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func TestParseItemCodeReadsTheBillingGearGrammar(t *testing.T) {
	cases := []struct {
		code  string
		grant Grant
	}{
		{"Days", Grant{Kind: GrantTime, Tier: models.TimeTierDays, Seconds: day}},
		{"Week", Grant{Kind: GrantTime, Tier: models.TimeTierWeek, Seconds: 7 * day}},
		{"Mont", Grant{Kind: GrantTime, Tier: models.TimeTierMonth, Seconds: 30 * day}},
		{"Seas", Grant{Kind: GrantTime, Tier: models.TimeTierSeason, Seconds: 90 * day}},
		{" Year ", Grant{Kind: GrantTime, Tier: models.TimeTierYear, Seconds: 365 * day}},
		{"Life", Grant{Kind: GrantTime, Tier: models.TimeTierLife, Permanent: true}},
		{"Time-Cstm:90", Grant{Kind: GrantTime, Tier: models.TimeTierCustom, Seconds: 90 * 60}},
		{"King:1000", Grant{Kind: GrantCoin, Tier: "King", Coins: 1000}},
		{"Coin-Cstm:5", Grant{Kind: GrantCoin, Tier: "Coin-Cstm", Coins: 5}},
		{"Freeze:15", Grant{Kind: GrantFreeze, Seconds: 15 * day}},
		{"Feat:export_pdf", Grant{Kind: GrantFeat, Feat: "export_pdf"}},
	}
	for _, tc := range cases {
		grant, err := ParseItemCode(tc.code)
		require.NoError(t, err, tc.code)
		require.Equal(t, tc.grant, grant, tc.code)
		require.NoError(t, grant.validate(), tc.code)
	}
}

func TestParseItemCodeRejectsMalformedCodes(t *testing.T) {
	for _, code := range []string{"", "Bogus", "Time-Cstm", "Time-Cstm:0", "Days:3", "Life:1", "King", "King:0", "King:-1", "King:abc", "Gold:1099511627777",
		"Freeze", "Freeze:0", "Freeze:abc", "Freeze:12725830", "Feat", "Feat:", "Feat:Export", "Feat:9lives", "Feat:a b"} {
		_, err := ParseItemCode(code)
		require.ErrorIs(t, err, ErrItemCodeInvalid, code)
	}
	for _, code := range []string{"ReBind", "ReBind:10"} {
		_, err := ParseItemCode(code)
		require.ErrorIs(t, err, ErrItemCodeNotRedeemable, code)
	}
}

func TestGrantValidateRejectsEmptyAmounts(t *testing.T) {
	for _, grant := range []Grant{
		{Kind: GrantTime, Tier: models.TimeTierWeek},
		{Kind: GrantTime, Tier: "Fortnight", Seconds: day},
		{Kind: GrantCoin},
		{Kind: GrantCoin, Coins: -3},
		{Kind: GrantFreeze},
		{Kind: "gift", Seconds: day},
	} {
		require.ErrorIs(t, grant.validate(), ErrItemCodeInvalid, "%+v", grant)
	}
}

func TestHigherTimeTierOnlyGoesUp(t *testing.T) {
	require.Equal(t, models.TimeTierWeek, higherTimeTier("", models.TimeTierWeek))
	require.Equal(t, models.TimeTierYear, higherTimeTier(models.TimeTierWeek, models.TimeTierYear))
	require.Equal(t, models.TimeTierYear, higherTimeTier(models.TimeTierYear, models.TimeTierWeek))
	require.Equal(t, models.TimeTierDays, higherTimeTier(models.TimeTierCustom, models.TimeTierDays))
}
