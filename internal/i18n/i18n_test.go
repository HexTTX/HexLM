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

func TestGetMessageFallsBackToDefaultLocaleAndKey(t *testing.T) {
	t.Parallel()

	RegisterMessages(LocaleZh, map[MessageKey]string{
		"test.zh.only": "中文消息",
	})

	require.Equal(t, "Invalid parameters", GetMessage(LocaleEn, "invalid_params"))
	require.Equal(t, "中文消息", GetMessage(LocaleEn, "test.zh.only"))
	require.Equal(t, "missing.key", GetMessage(LocaleEn, "missing.key"))
}
