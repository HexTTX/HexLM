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

func TestResolveLocaleFromHeader(t *testing.T) {
	t.Parallel()

	require.Equal(t, LocaleZh, ResolveLocaleFromHeader("zh-CN,zh;q=0.9,en;q=0.8"))
	require.Equal(t, LocaleEn, ResolveLocaleFromHeader("en-US,en;q=0.9"))
	require.Equal(t, DefaultLocale, ResolveLocaleFromHeader("fr-FR,fr;q=0.9"))
	require.Equal(t, DefaultLocale, ResolveLocaleFromHeader(""))
}

func TestResolveLocaleFromHeaderHonorsQualityAndOrder(t *testing.T) {
	require.Equal(t, LocaleZh, ResolveLocaleFromHeader("en;q=0, zh;q=1"))
	require.Equal(t, LocaleEn, ResolveLocaleFromHeader("fr-FR, en;q=0.9"))
	require.Equal(t, LocaleEn, ResolveLocaleFromHeader("en;q=0.8, zh;q=0.8"))
	require.Equal(t, DefaultLocale, ResolveLocaleFromHeader("en;q=0, zh;q=0"))
}

func TestResolveLocaleFromHeaderSkipsEmptySegments(t *testing.T) {
	t.Parallel()

	// 空段（连续逗号）被忽略，不参与排序。
	require.Equal(t, LocaleEn, ResolveLocaleFromHeader("en-US,,en;q=0.9"))
	require.Equal(t, LocaleZh, ResolveLocaleFromHeader(",,zh-CN,zh;q=0.9,,"))
}

func TestGetMessageFallsBackToDefaultLocaleAndKey(t *testing.T) {
	t.Parallel()

	RegisterMessages(LocaleZh, map[MessageKey]string{
		"test.zh.only": "中文消息",
	})

	require.Equal(t, "Invalid parameters", GetMessage(LocaleEn, "invalid_params"))
	require.Equal(t, "中文消息", GetMessage(LocaleEn, "test.zh.only"))
	require.Equal(t, "missing.key", GetMessage(LocaleEn, "missing.key"))
}

func TestParseLanguageQualityBounds(t *testing.T) {
	t.Parallel()

	// 无参数时默认质量为 1 且合法。
	quality, valid := parseLanguageQuality(nil)
	require.Equal(t, 1.0, quality)
	require.True(t, valid)

	// 非 q 参数被忽略。
	quality, valid = parseLanguageQuality([]string{"level=2"})
	require.Equal(t, 1.0, quality)
	require.True(t, valid)

	// 合法 q 值覆盖默认。
	quality, valid = parseLanguageQuality([]string{"q=0.5", "level=2"})
	require.Equal(t, 0.5, quality)
	require.True(t, valid)

	// 多个 q 参数时最后一个生效。
	quality, valid = parseLanguageQuality([]string{"q=0.5", "q=0.25"})
	require.Equal(t, 0.25, quality)
	require.True(t, valid)

	// 超出 [0,1] 的 q 值标记为非法。
	quality, valid = parseLanguageQuality([]string{"q=1.5"})
	require.Equal(t, 1.5, quality)
	require.False(t, valid)

	quality, valid = parseLanguageQuality([]string{"q=-0.1"})
	require.Equal(t, -0.1, quality)
	require.False(t, valid)

	// 无法解析的 q 值回退为 0 且保持合法。
	quality, valid = parseLanguageQuality([]string{"q=abc"})
	require.Zero(t, quality)
	require.True(t, valid)

	// 大小写不敏感的 q 键。
	quality, valid = parseLanguageQuality([]string{"Q=0.7"})
	require.Equal(t, 0.7, quality)
	require.True(t, valid)
}
