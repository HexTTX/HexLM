package api

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"strings"
	"testing"

	"github.com/HexTTX/HexLM/sdk/go/codesign"
	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func newCodeSignKey(t *testing.T) (string, ed25519.PrivateKey) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	return codesign.EncodePublicKey(public), private
}

func setCodeSignKeyForTest(t *testing.T, appID, userID string, body map[string]any) (int, map[string]any) {
	t.Helper()
	response := invokeJSONHandler(t, SetCodeSignKey, http.MethodPut, "/apps/"+appID+"/code-sign-key", body, asVersionUser(userID, appID))
	return response.Code, decodeJSONBody(t, response)
}

func countAudits(t *testing.T, db *gorm.DB, action, target string) int64 {
	t.Helper()
	var count int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ? AND action = ? AND target_id = ?", "app_version", action, target).Count(&count).Error)
	return count
}

func TestCodeSignKeysAreRegisteredAndReplacedWithTheFingerprint(t *testing.T) {
	db, _, app := setupVersionHandlerTest(t)
	first, _ := newCodeSignKey(t)
	code, _ := setCodeSignKeyForTest(t, app.AppID, "someone-else", map[string]any{"public_key": first})
	require.Equal(t, http.StatusForbidden, code)
	code, body := setCodeSignKeyForTest(t, app.AppID, versionTestOwner, map[string]any{"public_key": "not a key"})
	require.Equal(t, http.StatusBadRequest, code)
	require.Equal(t, "公钥要是签名工具打出的那一串", body["error"])

	code, body = setCodeSignKeyForTest(t, app.AppID, versionTestOwner, map[string]any{"public_key": first})
	require.Equal(t, http.StatusOK, code)
	fingerprint := body["code_sign_fp"].(string)
	require.Len(t, fingerprint, 32)
	require.Empty(t, body["previous_fp"])

	list := invokeJSONHandler(t, GetVersions, http.MethodGet, "/apps/"+app.AppID+"/versions", nil, asVersionUser(versionTestOwner, app.AppID))
	require.Equal(t, fingerprint, decodeJSONBody(t, list)["code_sign_fp"], "the list names the line's key")

	second, _ := newCodeSignKey(t)
	code, body = setCodeSignKeyForTest(t, app.AppID, versionTestOwner, map[string]any{"public_key": second})
	require.Equal(t, http.StatusBadRequest, code, "replacing needs the start of the current fingerprint")
	require.Equal(t, "要输入现用公钥指纹的前 8 位", body["error"])
	code, body = setCodeSignKeyForTest(t, app.AppID, versionTestOwner, map[string]any{"public_key": first, "confirm": fingerprint[:8]})
	require.Equal(t, http.StatusBadRequest, code)
	require.Equal(t, "跟现用公钥相同", body["error"])
	code, body = setCodeSignKeyForTest(t, app.AppID, versionTestOwner, map[string]any{"public_key": second, "confirm": strings.ToUpper(fingerprint[:8])})
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, fingerprint, body["previous_fp"])

	require.EqualValues(t, 2, countAudits(t, db, "code_sign_key", app.AppID))
	var replaced models.OperationLog
	require.NoError(t, db.Where("action = ? AND detail LIKE ?", "code_sign_key", "更换%").First(&replaced).Error)
	require.Contains(t, replaced.Detail, "更换代码签名公钥，指纹 "+fingerprint[:8]+" → ")
}

func TestManifestsAreCheckedBeforeTheyAreKept(t *testing.T) {
	db, _, app := setupVersionHandlerTest(t)
	key, private := newCodeSignKey(t)
	code, _ := setCodeSignKeyForTest(t, app.AppID, versionTestOwner, map[string]any{"public_key": key})
	require.Equal(t, http.StatusOK, code)
	_, published := publishVersionForTest(t, app.AppID, map[string]any{"version_number": "1.2.0", "version_code": 120, "platform": "windows"})
	versionID := published["version_id"].(string)
	require.NotEmpty(t, published["code_sign_fp"])

	raw, err := codesign.Encode(&codesign.Manifest{
		Format: codesign.Format, SoftwareID: app.AppID, VersionID: versionID, VersionNumber: "1.2.0", VersionCode: 120,
		Platform: "windows", DownloadURL: "https://cdn.example.com/setup.exe", SizeBytes: 4096,
		SHA256: strings.Repeat("ab", 32), MinVersionCode: 100,
	})
	require.NoError(t, err)
	body := map[string]any{
		"manifest":     base64.StdEncoding.EncodeToString(raw),
		"manifest_sig": base64.StdEncoding.EncodeToString(codesign.Sign(private, raw)),
	}
	post := func(handler func(*gin.Context), suffix, userID string, body map[string]any) (int, map[string]any) {
		response := invokeJSONHandler(t, handler, http.MethodPost, "/apps/versions/"+versionID+suffix, body, asVersionUser(userID, versionID))
		return response.Code, decodeJSONBody(t, response)
	}

	code, checked := post(CheckVersionManifest, "/manifest/check", versionTestOwner, body)
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, "https://cdn.example.com/setup.exe", checked["download_url"])
	require.EqualValues(t, 4096, checked["size_bytes"])
	require.EqualValues(t, 100, checked["min_version_code"])
	require.Zero(t, countAudits(t, db, "manifest", versionID), "checking keeps nothing")

	code, _ = post(SubmitVersionManifest, "/manifest", "someone-else", body)
	require.Equal(t, http.StatusNotFound, code, "another owner's version reads as missing")
	code, refused := post(SubmitVersionManifest, "/manifest", versionTestOwner, map[string]any{"manifest": "%%%", "manifest_sig": "x"})
	require.Equal(t, http.StatusBadRequest, code)
	require.Equal(t, "请选择签名工具写出的清单与签名文件", refused["error"])
	_, otherKey := newCodeSignKey(t)
	code, refused = post(SubmitVersionManifest, "/manifest", versionTestOwner, map[string]any{
		"manifest": body["manifest"], "manifest_sig": base64.StdEncoding.EncodeToString(codesign.Sign(otherKey, raw)),
	})
	require.Equal(t, http.StatusBadRequest, code)
	require.Contains(t, refused["error"], "签名验不过")

	code, stored := post(SubmitVersionManifest, "/manifest", versionTestOwner, body)
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, "https://cdn.example.com/setup.exe", stored["download_url"])
	require.NotContains(t, stored, "manifest", "the raw manifest stays on the server")
	code, _ = post(SubmitVersionManifest, "/manifest", versionTestOwner, body)
	require.Equal(t, http.StatusOK, code)
	var details []string
	require.NoError(t, db.Model(&models.OperationLog{}).Where("action = ? AND target_id = ?", "manifest", versionID).Pluck("detail", &details).Error)
	require.ElementsMatch(t, []string{"交清单: 1.2.0", "重交清单: 1.2.0"}, details)

	revoke := invokeJSONHandler(t, RevokeVersion, http.MethodPost, "/apps/versions/"+versionID+"/revoke", nil, asVersionUser(versionTestOwner, versionID))
	require.Equal(t, http.StatusOK, revoke.Code)
	code, _ = post(SubmitVersionManifest, "/manifest", versionTestOwner, body)
	require.Equal(t, http.StatusConflict, code)
}
