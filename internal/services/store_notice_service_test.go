package services

import (
	"strings"
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func setupStoreNotice(t *testing.T) (*storeFixture, *StoreNoticeService) {
	t.Helper()
	f := setupStore(t)
	require.NoError(t, f.db.AutoMigrate(&models.StoreNotice{}))
	return f, NewStoreNoticeService(f.db)
}

func TestStoreNoticeHTMLKeepsOnlyTheSmallFormatting(t *testing.T) {
	clean := SanitizeStoreNoticeHTML(`<p><strong>售后</strong></p><script>alert(1)</script><img src=x onerror=alert(2)>` +
		`<a href="javascript:alert(3)" onclick="alert(4)">客服</a><a href="https://example.com/help" target="_blank">帮助</a>`)
	require.Contains(t, clean, "<p><strong>售后</strong></p>")
	require.Contains(t, clean, `<a href="https://example.com/help">帮助</a>`)
	for _, gone := range []string{"script", "img", "onerror", "onclick", "javascript:", "target"} {
		require.NotContains(t, clean, gone)
	}

	require.Equal(t, "<p>售后说明<br>第二行</p>", normalizeStoreNoticeContent("  售后说明\r\n第二行  "))
	require.Equal(t, "<p>2 &lt; 3<br>release &lt;v1.2&gt;</p>", normalizeStoreNoticeContent("2 < 3\nrelease <v1.2>"))
	require.Equal(t, 5, storeNoticeTextLength("<p>a &amp; b</p>"), "entities count as the characters they stand for")

	for _, address := range []string{"https://example.com/support", "http://example.com/support"} {
		require.True(t, isHTTPURL(address), address)
	}
	for _, address := range []string{"javascript:alert(1)", "//example.com/support", "https://user:pass@example.com"} {
		require.False(t, isHTTPURL(address), address)
	}
}

func TestStoreNoticeSaveOverwritesTheLineRow(t *testing.T) {
	_, notices := setupStoreNotice(t)

	blank, err := notices.Get("line-1")
	require.NoError(t, err)
	require.False(t, blank.Enabled)
	require.Equal(t, models.StoreNoticeContactLink, blank.ContactMode)

	_, err = notices.Save(models.StoreNotice{AppID: "line-1", Enabled: true, Content: "首版"})
	require.NoError(t, err)
	saved, err := notices.Save(models.StoreNotice{AppID: "line-1", Enabled: true, Title: " 售后 ", Content: "<p>七天内<em>可退</em></p>"})
	require.NoError(t, err)
	require.Equal(t, "售后", saved.Title)
	require.Equal(t, "<p>七天内<em>可退</em></p>", saved.Content)
	require.Equal(t, models.StoreNoticeContactLink, saved.ContactMode, "a mode left out reads as a link")

	var count int64
	require.NoError(t, notices.db.Model(&models.StoreNotice{}).Count(&count).Error)
	require.EqualValues(t, 1, count)
}

func TestStoreNoticeSaveSaysWhatIsWrong(t *testing.T) {
	_, notices := setupStoreNotice(t)
	picture := StoreNoticeImagePrefix + strings.Repeat("a", 32) + ".png"

	for words, notice := range map[string]models.StoreNotice{
		"公告开着要有正文或客服入口":                {Enabled: true, Content: "<p> </p>"},
		"客服入口开着要有图片或地址":                {ContactEnabled: true, ContactMode: models.StoreNoticeContactLink},
		"标题最多 200 字":                   {Title: strings.Repeat("标", 201)},
		"正文最多 5000 字":                  {Content: strings.Repeat("字", 5001)},
		"按钮文字最多 50 字":                  {ContactLabel: strings.Repeat("字", 51)},
		"客服地址要以 http:// 或 https:// 开头": {ContactMode: models.StoreNoticeContactLink, ContactValue: "javascript:alert(1)"},
		"客服图片要重新上传":                    {ContactMode: models.StoreNoticeContactUpload, ContactValue: "/api/shop/announcement/asset/line-1/qr_1_" + strings.Repeat("a", 32) + ".png"},
		"客服入口的方式不对":                    {ContactMode: "qq"},
	} {
		notice.AppID = "line-1"
		_, err := notices.Save(notice)
		require.ErrorIs(t, err, ErrStoreNoticeInvalid, words)
		var invalid *StoreNoticeInvalid
		require.ErrorAs(t, err, &invalid)
		require.Equal(t, words, invalid.Words)
	}

	_, err := notices.Save(models.StoreNotice{AppID: "line-1", Enabled: true, ContactEnabled: true, ContactMode: models.StoreNoticeContactUpload, ContactValue: picture})
	require.NoError(t, err, "a contact alone is enough")
}

func TestStoreNoticeShowsOnlyWhileOnAndTheStoreOpen(t *testing.T) {
	f, notices := setupStoreNotice(t)

	view, err := notices.Public(f.ownerStore)
	require.NoError(t, err)
	require.Equal(t, StoreNoticeView{}, *view, "no notice saved")

	draft := models.StoreNotice{AppID: "line-1", Title: "售后", Content: "<p>七天内可退</p>", ContactEnabled: true,
		ContactMode: models.StoreNoticeContactLink, ContactValue: "https://example.com/help"}
	_, err = notices.Save(draft)
	require.NoError(t, err)
	view, err = notices.Public(f.ownerStore)
	require.NoError(t, err)
	require.Equal(t, StoreNoticeView{}, *view, "a draft never shows")

	draft.Enabled = true
	_, err = notices.Save(draft)
	require.NoError(t, err)
	view, err = notices.Public(f.agentStore)
	require.NoError(t, err)
	require.Equal(t, StoreNoticeView{Title: "售后", Content: "<p>七天内可退</p>",
		Contact: &StoreNoticeContact{Mode: models.StoreNoticeContactLink, Label: "联系客服", Value: "https://example.com/help"}}, *view)

	require.NoError(t, f.db.Model(&models.App{}).Where("app_id = ?", "line-1").Update("market_enabled", false).Error)
	view, err = notices.Public(f.ownerStore)
	require.NoError(t, err)
	require.Equal(t, StoreNoticeView{}, *view, "a closed store shows no notice")

	_, err = notices.Public("stNoSuchLink000001")
	require.ErrorIs(t, err, ErrStoreLinkNotFound)
}

func TestStoreNoticeImagesAreFoundByTheSavedAddress(t *testing.T) {
	_, notices := setupStoreNotice(t)
	name, err := NewStoreNoticeImageName("webp")
	require.NoError(t, err)
	require.True(t, IsStoreNoticeImageName(name))

	_, err = notices.ImageLine(name)
	require.ErrorIs(t, err, ErrStoreNoticeImageNotFound, "uploaded but never saved")

	_, err = notices.Save(models.StoreNotice{AppID: "line-1", ContactMode: models.StoreNoticeContactUpload, ContactValue: StoreNoticeImagePrefix + name})
	require.NoError(t, err)
	line, err := notices.ImageLine(name)
	require.NoError(t, err)
	require.Equal(t, "line-1", line)

	for _, bad := range []string{"../line-1/" + name, strings.ToUpper(name), "qr_1_" + name} {
		_, err = notices.ImageLine(bad)
		require.ErrorIs(t, err, ErrStoreNoticeImageNotFound, bad)
	}
	require.Empty(t, StoreNoticeImageDir(""))
	require.Empty(t, StoreNoticeImageDir(".."))
	require.Empty(t, StoreNoticeImageDir("a/b"))
}
