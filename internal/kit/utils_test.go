/******************************************************************************
 *  File: internal/kit/utils_test.go
 *  Description: Unit tests for utils module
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
	"io"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type failingRandomReader struct{}

func (failingRandomReader) Read(_ []byte) (int, error) {
	return 0, io.ErrUnexpectedEOF
}

func withFailingRandomReader(t *testing.T) {
	t.Helper()
	oldReader := randomReader
	randomReader = failingRandomReader{}
	t.Cleanup(func() {
		randomReader = oldReader
	})
}

// TestGenerateAppID 测试生成应用 ID
func TestGenerateAppID(t *testing.T) {
	appID := GenerateAppID()
	assert.NotEmpty(t, appID)
	assert.Contains(t, appID, "-")
	assert.Regexp(t, regexp.MustCompile(`^[A-Za-z0-9]+-[0-9a-f]{4}-[0-9a-f]{4}$`), appID)
}

// TestGenerateUserID 测试生成用户 ID
func TestGenerateUserID(t *testing.T) {
	userID, err := GenerateUserID()
	require.NoError(t, err)
	assert.NotEmpty(t, userID)
	assert.Contains(t, userID, "USR-")
}

// TestGenerateSessionID 测试生成会话 ID
func TestGenerateSessionID(t *testing.T) {
	sessionID, err := GenerateSessionID()
	require.NoError(t, err)
	assert.NotEmpty(t, sessionID)
	assert.Contains(t, sessionID, "SES-")
}

// TestGenerateSecretKey 测试生成密钥
func TestGenerateSecretKey(t *testing.T) {
	secretKey, err := GenerateSecretKey()
	require.NoError(t, err)
	assert.NotEmpty(t, secretKey)
	assert.Len(t, secretKey, 64) // 32 bytes = 64 hex chars
}

func TestGenerateSecretKeyReturnsErrorWhenRandomSourceFails(t *testing.T) {
	withFailingRandomReader(t)

	secretKey, err := GenerateSecretKey()
	require.Error(t, err)
	assert.Empty(t, secretKey)
}

// TestGenerateMLKEM768Keys 测试生成 MLKEM-768 密钥对
func TestGenerateMLKEM768Keys(t *testing.T) {
	pubKey, privKey, err := GenerateMLKEM768Keys()
	require.NoError(t, err)
	assert.NotEmpty(t, pubKey)
	assert.NotEmpty(t, privKey)
	assert.NotEqual(t, pubKey, privKey)
}

// TestGenerateEd25519Keys 测试生成 Ed25519 密钥对
func TestGenerateEd25519Keys(t *testing.T) {
	pubKey, privKey, err := GenerateEd25519Keys()
	require.NoError(t, err)
	assert.NotEmpty(t, pubKey)
	assert.NotEmpty(t, privKey)
	assert.NotEqual(t, pubKey, privKey)
}

// TestGenerateBatchNo 测试生成批次号
func TestGenerateBatchNo(t *testing.T) {
	batchNo, err := GenerateBatchNo()
	require.NoError(t, err)
	assert.NotEmpty(t, batchNo)
	assert.Contains(t, batchNo, "-")
}

func TestGenerateSessionTokenReturnsErrorWhenRandomSourceFails(t *testing.T) {
	withFailingRandomReader(t)

	token, err := GenerateSessionToken()
	require.Error(t, err)
	assert.Empty(t, token)
}

func TestSanitizeSearchKeywordRemovesWildcardsAndPreservesRunes(t *testing.T) {
	keyword := SanitizeSearchKeyword(" 前%台_套餐 ")
	require.Equal(t, "前台套餐", keyword)

	unicodeKeyword := strings.Repeat("界", 51)
	require.Equal(t, strings.Repeat("界", 50), SanitizeSearchKeyword(unicodeKeyword))
	require.Empty(t, SanitizeSearchKeyword("界"))
}

// TestGenerateAppIDUniqueness 测试生成的应用 ID 是否唯一
func TestGenerateAppIDUniqueness(t *testing.T) {
	ids := make(map[string]bool)
	for i := 0; i < 100000; i++ {
		appID := GenerateAppID()
		assert.False(t, ids[appID], "Generated duplicate app ID: %s", appID)
		ids[appID] = true
	}
}

// TestGenerateSecretKeyUniqueness 测试生成的密钥是否唯一
func TestGenerateSecretKeyUniqueness(t *testing.T) {
	keys := make(map[string]bool)
	for i := 0; i < 100; i++ {
		key, err := GenerateSecretKey()
		require.NoError(t, err)
		assert.False(t, keys[key], "Generated duplicate secret key")
		keys[key] = true
	}
}
