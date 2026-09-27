/******************************************************************************
 *  File: internal/i18n/i18n_test.go
 *  Description: Unit tests for i18n module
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

package i18n

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGetMessageFallsBackToDefaultLocaleAndKey(t *testing.T) {
	t.Parallel()

	RegisterMessages(LocaleZh, map[MessageKey]string{
		"test.zh.only": "中文消息",
	})

	require.Equal(t, "Invalid parameters", GetMessage(LocaleEn, "invalid_params"))
	require.Equal(t, "中文消息", GetMessage(LocaleEn, "test.zh.only"))
	require.Equal(t, "missing.key", GetMessage(LocaleEn, "missing.key"))
}
