/******************************************************************************
 *  File: internal/services/shop_announcement_html_test.go
 *  Description: Unit tests for shop_announcement_html module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-20
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package services

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSanitizeShopAnnouncementHTML(t *testing.T) {
	clean := SanitizeShopAnnouncementHTML(`<p><strong>维护</strong></p><script>alert(1)</script><img src=x onerror=alert(2)><a href="javascript:alert(3)" onclick="alert(4)">客服</a>`)

	require.Contains(t, clean, "<p><strong>维护</strong></p>")
	require.Contains(t, clean, "客服")
	require.NotContains(t, clean, "script")
	require.NotContains(t, clean, "img")
	require.NotContains(t, clean, "onerror")
	require.NotContains(t, clean, "onclick")
	require.NotContains(t, clean, "javascript:")
}

func TestNormalizeShopAnnouncementContentKeepsLegacyText(t *testing.T) {
	require.Equal(t, "<p>维护通知<br>第二行</p>", NormalizeShopAnnouncementContent("  维护通知\r\n第二行  "))
	require.Equal(t, "<p>安全文本</p>", NormalizeShopAnnouncementContent("<p>安全文本</p>"))
	require.Equal(t, "<p>2 &lt; 3<br>u &gt; a<br>release &lt;v1.2&gt;</p>", NormalizeShopAnnouncementContent("2 < 3\nu > a\nrelease <v1.2>"))
	require.Equal(t, "<p>安全文本</p>", NormalizeShopAnnouncementContent("<p>安全文本</p>"))
}

func TestIsSafeShopAnnouncementURL(t *testing.T) {
	for _, value := range []string{"https://example.com/support", "http://example.com/support"} {
		require.True(t, isSafeShopAnnouncementURL(value), value)
	}
	for _, value := range []string{"javascript:alert(1)", "//example.com/support", "https://user:pass@example.com"} {
		require.False(t, isSafeShopAnnouncementURL(value), value)
	}
}
