package api

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestStoreNoticeAPISavesWhatTheEditorSends(t *testing.T) {
	db := setupCreateAppSecurityTest(t)
	require.NoError(t, db.AutoMigrate(&models.StoreNotice{}))
	createLineTestApp(t, db, "line-notice", "notice-owner", "account")
	createLineTestApp(t, db, "line-foreign", "someone-else", "account")

	call := func(handler gin.HandlerFunc, method, sid, body string) *httpResponse {
		recorder := callPayCaseHandler(t, handler, method, "/api/v1/lines/"+sid+"/store-notice", "notice-owner",
			gin.Params{{Key: "sid", Value: sid}}, body)
		return &httpResponse{code: recorder.Code, body: recorder.Body.Bytes()}
	}

	response := call(GetStoreNotice, http.MethodGet, "line-notice", "")
	require.Equal(t, http.StatusOK, response.code, string(response.body))
	var blank map[string]any
	require.NoError(t, json.Unmarshal(response.body, &blank))
	require.Equal(t, false, blank["enabled"])
	require.Equal(t, "link", blank["contact_mode"])
	require.Contains(t, blank, "market_enabled")
	require.NotContains(t, blank, "app_id", "the editor works on its line already")
	require.Equal(t, http.StatusNotFound, call(GetStoreNotice, http.MethodGet, "line-foreign", "").code, "another owner's line")

	response = call(SaveStoreNotice, http.MethodPut, "line-notice", `{"enabled":true,"title":"","content":"","contact_enabled":false,"contact_mode":"link","contact_label":"","contact_value":""}`)
	require.Equal(t, http.StatusBadRequest, response.code)
	require.Contains(t, string(response.body), "公告开着要有正文或客服入口")
	require.Equal(t, http.StatusBadRequest, call(SaveStoreNotice, http.MethodPut, "line-notice", `{"enabled":true,"group_enabled":true}`).code,
		"fields the notice does not have are refused")

	response = call(SaveStoreNotice, http.MethodPut, "line-notice", `{"enabled":true,"title":"售后","content":"<p>七天<script>x</script></p>","contact_enabled":true,"contact_mode":"link","contact_label":"加入群聊","contact_value":"https://example.com/group"}`)
	require.Equal(t, http.StatusOK, response.code, string(response.body))
	var saved map[string]any
	require.NoError(t, json.Unmarshal(response.body, &saved))
	require.Equal(t, "<p>七天</p>", saved["content"], "the answer carries the content as sanitized")
	require.Equal(t, "加入群聊", saved["contact_label"])

	var logs []models.OperationLog
	require.NoError(t, db.Where("module = ?", storeNoticeAuditModule).Find(&logs).Error)
	require.Len(t, logs, 1)
	require.Equal(t, "保存了 Line line-notice 的商城公告（开着）", logs[0].Detail)
}

func TestStoreNoticeAPIKeepsUploadedPicturesUnderRandomNames(t *testing.T) {
	db := setupCreateAppSecurityTest(t)
	createLineTestApp(t, db, "line-picture", "notice-owner", "account")
	t.Cleanup(func() { _ = os.RemoveAll(services.StoreNoticeImageDir("line-picture")) })

	upload := func(data []byte) *httptest.ResponseRecorder {
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		part, err := form.CreateFormFile("file", "qr.gif")
		require.NoError(t, err)
		_, err = part.Write(data)
		require.NoError(t, err)
		require.NoError(t, form.Close())
		request := httptest.NewRequest(http.MethodPost, "/api/v1/lines/line-picture/store-notice/image", &body)
		request.Header.Set("Content-Type", form.FormDataContentType())
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = request
		c.Set("user_id", "notice-owner")
		c.Params = gin.Params{{Key: "sid", Value: "line-picture"}}
		UploadStoreNoticeImage(c)
		return recorder
	}

	webp := append([]byte("RIFF\x00\x00\x00\x00WEBP"), make([]byte, 16)...)
	response := upload(webp)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	var uploaded struct {
		URL string `json:"url"`
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &uploaded))
	name, ok := strings.CutPrefix(uploaded.URL, services.StoreNoticeImagePrefix)
	require.True(t, ok, uploaded.URL)
	require.True(t, services.IsStoreNoticeImageName(name), "the kind comes from the bytes, not the file name")
	require.True(t, strings.HasSuffix(name, ".webp"))
	require.NotContains(t, uploaded.URL, "line-picture")
	stored, err := os.ReadFile(filepath.Join(services.StoreNoticeImageDir("line-picture"), name))
	require.NoError(t, err)
	require.Equal(t, webp, stored)

	response = upload([]byte("GIF89a not a picture we take"))
	require.Equal(t, http.StatusBadRequest, response.Code)
	require.Contains(t, response.Body.String(), "只收 png、jpg、webp 图片")
}
