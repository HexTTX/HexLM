package kit

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidateAccountPasswordPolicy(t *testing.T) {
	require.NoError(t, ValidateAccountPassword("Secret123"))

	cases := []struct {
		name     string
		password string
	}{
		{name: "too short", password: "Sec123"},
		{name: "too long", password: "Secret12345678901"},
		{name: "missing upper", password: "secret123"},
		{name: "missing lower", password: "SECRET123"},
		{name: "missing digit", password: "SecretPass"},
		{name: "unicode uppercase does not replace ascii uppercase", password: "ééééééé1a"},
		{name: "unicode lowercase does not replace ascii lowercase", password: "ÉÉÉÉÉÉÉ1A"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateAccountPassword(tc.password)
			require.Error(t, err)
			require.Equal(t, AccountPasswordPolicyDescription, err.Error())
		})
	}
}
