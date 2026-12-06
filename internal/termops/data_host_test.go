package termops_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/services"
	"hexlm/internal/termsession"

	"github.com/stretchr/testify/require"
)

func dataPresign(key string, upload bool, size uint64) *termv1.DailyPlain {
	return &termv1.DailyPlain{Action: termv1.Action_ACTION_DATA_PRESIGN, Body: &termv1.DailyPlain_DataPresign{DataPresign: &termv1.DataPresignReq{Key: key, Upload: upload, SizeBytes: size}}}
}

func dataList() *termv1.DailyPlain {
	return &termv1.DailyPlain{Action: termv1.Action_ACTION_DATA_LIST, Body: &termv1.DailyPlain_DataList{DataList: &termv1.DataListReq{}}}
}

func dataDelete(opID, key string) *termv1.DailyPlain {
	return &termv1.DailyPlain{Action: termv1.Action_ACTION_DATA_DELETE, OpId: opID, Body: &termv1.DailyPlain_DataDelete{DataDelete: &termv1.DataDeleteReq{Key: key}}}
}

func TestDataHostActionsSignListAndDelete(t *testing.T) {
	h := newCloudHarness(t)
	require.NoError(t, h.db.AutoMigrate(&models.DataHostCfg{}))
	identity := h.createActiveAccount("alice")
	alice := h.signIn(identity)

	// A line without a quota takes no uploads: 50, the same as a key that is not there.
	result, _ := h.act(alice, dataPresign("saves/one.dat", true, 5))
	require.Equal(t, termv1.Status_STATUS_RESOURCE_NOT_FOUND, result.Status)
	require.NoError(t, h.db.Create(&models.DataHostCfg{AppID: lineID, PerUserBytes: 1 << 20, UpdatedAt: h.now}).Error)
	result, body := h.act(alice, dataPresign("saves/one.dat", true, 5))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.True(t, strings.Contains(body.GetDataPresign().GetUrl(), services.DataHostTransferPath))
	require.NotZero(t, body.GetDataPresign().GetExpiresAt())

	result, _ = h.act(alice, dataPresign("saves/one.dat", true, uint64(config.GetDataHostLimits().MaxFileBytes)+1))
	require.Equal(t, termv1.Status_STATUS_DATA_SIZE_EXCEEDED, result.Status)
	result, _ = h.act(alice, dataPresign("../one.dat", true, 1))
	require.Equal(t, termv1.Status_STATUS_FRAME_MALFORMED, result.Status)
	result, _ = h.act(alice, dataPresign("saves/one.dat", false, 0))
	require.Equal(t, termv1.Status_STATUS_RESOURCE_NOT_FOUND, result.Status)

	require.NoError(t, h.db.Create(&models.DataHostObject{
		ObjectID: "object-1", AppID: lineID, EndUserID: identity.EndUser.EndUserID, Key: "saves/one.dat", SizeBytes: 5, UploadedAt: h.now,
	}).Error)
	result, body = h.act(alice, dataPresign("saves/one.dat", false, 0))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.NotEmpty(t, body.GetDataPresign().GetUrl())

	result, body = h.act(alice, dataList())
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	listing := body.GetDataList()
	require.Len(t, listing.GetObjects(), 1)
	require.Equal(t, "saves/one.dat", listing.GetObjects()[0].GetKey())
	require.EqualValues(t, 5, listing.GetUsedBytes())
	require.EqualValues(t, 1<<20, listing.GetQuotaBytes())
	require.EqualValues(t, config.GetDataHostLimits().MaxUserObjects, listing.GetMaxObjects())

	// Deleting changes something, so it needs an OpID.
	result, _ = h.act(alice, dataDelete("", "saves/one.dat"))
	require.Equal(t, termv1.Status_STATUS_FRAME_MALFORMED, result.Status)
	result, _ = h.act(alice, dataDelete("op-1", "saves/one.dat"))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	result, _ = h.act(alice, dataDelete("op-2", "saves/one.dat"))
	require.Equal(t, termv1.Status_STATUS_RESOURCE_NOT_FOUND, result.Status)

	// The cloud switch pauses data hosting with the other primitives.
	require.NoError(t, h.db.Model(&models.App{}).Where("app_id = ?", lineID).Update("cloud_enabled", false).Error)
	result, _ = h.act(alice, dataList())
	require.Equal(t, termv1.Status_STATUS_CLOUD_PAUSED, result.Status)
}

func TestDataHostPresignBindsToTerminalSession(t *testing.T) {
	h := newCloudHarness(t)
	require.NoError(t, h.db.AutoMigrate(&models.DataHostCfg{}))
	require.NoError(t, h.db.Create(&models.DataHostCfg{AppID: lineID, PerUserBytes: 1 << 20, UpdatedAt: h.now}).Error)
	identity := h.createActiveAccount("alice")
	alice := h.signIn(identity)

	tokenFromURL := func(rawURL string) string {
		t.Helper()
		_, token, ok := strings.Cut(rawURL, services.DataHostTransferPath)
		require.True(t, ok, rawURL)
		return token
	}

	root := filepath.Join(t.TempDir(), "hosted")
	hosting := services.NewDataHostService(h.db).UseDataHostRoot(root)

	res, body := h.act(alice, dataPresign("saves/bound.dat", true, 5))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, res.Status)
	_, err := hosting.Upload(tokenFromURL(body.GetDataPresign().GetUrl()), 5, strings.NewReader("hello"), h.now)
	require.NoError(t, err)

	// Presign another upload and a download while live, then revoke the terminal session.
	res, upBody := h.act(alice, dataPresign("saves/bound2.dat", true, 3))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, res.Status)
	res, dlBody := h.act(alice, dataPresign("saves/bound.dat", false, 0))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, res.Status)

	sessions := h.store.List(termsession.Match{AppIDs: []string{lineID}, EndUserID: identity.EndUser.EndUserID}, h.now)
	require.Len(t, sessions, 1)
	require.True(t, h.store.EndOne(sessions[0].SessionID, termsession.EndRevoked, h.now))

	_, err = hosting.Upload(tokenFromURL(upBody.GetDataPresign().GetUrl()), 3, strings.NewReader("bye"), h.now)
	require.ErrorIs(t, err, services.ErrDataHostTokenInvalid)
	_, _, _, err = hosting.Download(tokenFromURL(dlBody.GetDataPresign().GetUrl()), h.now)
	require.ErrorIs(t, err, services.ErrDataHostTokenInvalid)
}
