/******************************************************************************
 *  File: internal/kit/password_test.go
 *  Description: Unit tests for password module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-06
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
	"hexlm/config"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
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

func TestHashPasswordUsesConfiguredBcryptCost(t *testing.T) {
	previous := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Password.BcryptCost = bcrypt.MinCost
	t.Cleanup(func() { config.ConfigData = previous })

	hash, err := HashPassword("Secret123")
	require.NoError(t, err)
	cost, err := bcrypt.Cost([]byte(hash))
	require.NoError(t, err)
	require.Equal(t, bcrypt.MinCost, cost)
}

func TestGenerateBcryptHashFallsBackForInvalidConfiguredCost(t *testing.T) {
	previous := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Password.BcryptCost = bcrypt.MaxCost + 1
	t.Cleanup(func() { config.ConfigData = previous })

	hash, err := GenerateBcryptHash([]byte("value"))
	require.NoError(t, err)
	cost, err := bcrypt.Cost(hash)
	require.NoError(t, err)
	require.Equal(t, bcrypt.DefaultCost, cost)
}

func TestGenerateAccountPasswordMeetsThePolicy(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		password, err := GenerateAccountPassword()
		require.NoError(t, err)
		require.NoError(t, ValidateAccountPassword(password))
		require.NotContains(t, password, "0")
		require.NotContains(t, password, "O")
		require.NotContains(t, password, "l")
		seen[password] = true
	}
	require.Len(t, seen, 200)
}
