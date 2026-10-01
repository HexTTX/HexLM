package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func callPayCaseHandler(t *testing.T, handler gin.HandlerFunc, method, target, owner string, params gin.Params, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = request
	c.Set("user_id", owner)
	c.Params = params
	handler(c)
	return recorder
}

func TestPayCaseAPIListsResolvesAndReportsProgress(t *testing.T) {
	db := setupMerchantConfigAPITest(t)
	require.NoError(t, db.AutoMigrate(&models.User{}, &models.PayCase{}, &models.ReconRun{}, &models.OperationLog{}))
	now := time.Now()
	require.NoError(t, db.Create(&models.MerchantConfig{MerchantConfigID: "mc-Wech-at01", UserID: merchantTestOwner, Name: "主商户",
		PayChannel: models.PayChannelWeChat, Wallet: models.WalletWeChat, MerchantID: "1900000001", Status: models.MerchantStatusEnabled,
		CreatedAt: now, UpdatedAt: now}).Error)
	for _, id := range []string{"case-1", "case-2"} {
		require.NoError(t, db.Create(&models.PayCase{PayCaseID: id, UserID: merchantTestOwner, MerchantConfigID: "mc-Wech-at01",
			Kind: models.PayCaseLocalMissing, FoundBy: models.PayCaseFoundByRecon, Status: models.PayCaseStatusOpen,
			OutTradeNo: "pt-" + id, PlatformTxnID: "tx-" + id, FoundAt: now}).Error)
	}

	recorder := callPayCaseHandler(t, GetPayCases, http.MethodGet, "/api/v1/ledger/pay-cases?status=Open&page_size=1", merchantTestOwner, nil, "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var list struct {
		Items []services.PayCaseView `json:"items"`
		Total int64                  `json:"total"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &list))
	require.EqualValues(t, 2, list.Total)
	require.Len(t, list.Items, 1)
	require.Equal(t, "主商户", list.Items[0].MerchantName)

	recorder = callPayCaseHandler(t, GetPayCases, http.MethodGet, "/api/v1/ledger/pay-cases?kind=Nope", merchantTestOwner, nil, "")
	require.Equal(t, http.StatusBadRequest, recorder.Code)

	resolve := func(owner, id, body string) *httptest.ResponseRecorder {
		return callPayCaseHandler(t, ResolvePayCase, http.MethodPost, "/api/v1/ledger/pay-cases/"+id+"/resolve", owner, gin.Params{{Key: "id", Value: id}}, body)
	}
	require.Equal(t, http.StatusBadRequest, resolve(merchantTestOwner, "case-1", `{}`).Code)
	require.Equal(t, http.StatusBadRequest, resolve(merchantTestOwner, "case-1", `{"resolution":""}`).Code)
	require.Equal(t, http.StatusNotFound, resolve("someone-else", "case-1", `{"resolution":"核过了"}`).Code)
	recorder = resolve(merchantTestOwner, "case-1", `{"resolution":"商户后台原路退了"}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var resolved services.PayCaseView
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &resolved))
	require.Equal(t, models.PayCaseStatusResolved, resolved.Status)
	require.Equal(t, http.StatusConflict, resolve(merchantTestOwner, "case-1", `{"resolution":"再结一次"}`).Code)

	var logged models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ?", payCaseAuditModule, "resolve").Take(&logged).Error)
	require.Equal(t, "case-1", logged.TargetID)
	require.Contains(t, logged.Detail, "本地缺单")

	recorder = callPayCaseHandler(t, GetReconProgress, http.MethodGet, "/api/v1/ledger/recon-runs", merchantTestOwner, nil, "")
	require.Equal(t, http.StatusOK, recorder.Code)
	var progress struct {
		Items []services.ReconProgressView `json:"items"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &progress))
	require.Len(t, progress.Items, 1)
	require.True(t, progress.Items[0].Reconciled)
	require.Empty(t, progress.Items[0].DoneThrough, "not reconciled yet")
}
