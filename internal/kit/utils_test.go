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
