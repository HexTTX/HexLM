package termops_test

import (
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/database/models"
	"hexlm/internal/funcsts/funcststest"
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
)

func funcTicket(functionID string) *termv1.DailyPlain {
	return &termv1.DailyPlain{Action: termv1.Action_ACTION_FUNC_TICKET, Body: &termv1.DailyPlain_FuncTicket{FuncTicket: &termv1.FuncTicketReq{FunctionId: functionID}}}
}

func TestFuncTicketHandsOutTheFunctionsCredential(t *testing.T) {
	h := newCloudHarness(t)
	require.NoError(t, h.db.AutoMigrate(&models.FuncAccount{}, &models.FuncCredential{}))
	sts := funcststest.New(t, "s3cret-value")
	t.Cleanup(services.UseFuncSTS(sts.Client()))
	alice := h.signIn(h.createActiveAccount("alice"))

	result, _ := h.act(alice, funcTicket("render"))
	require.Equal(t, termv1.Status_STATUS_RESOURCE_NOT_FOUND, result.Status)

	// A function without the line's account behind it is the owner's setup to fix: 51.
	require.NoError(t, h.db.Create(&models.FuncCredential{
		ID: "f-1", AppID: lineID, FunctionID: "render", Region: "cn-hangzhou", FunctionName: "render_pdf", CreatedAt: h.now, UpdatedAt: h.now,
	}).Error)
	result, _ = h.act(alice, funcTicket("render"))
	require.Equal(t, termv1.Status_STATUS_FUNC_TICKET_REFUSED, result.Status)

	funcs := services.NewFuncService(h.db)
	_, err := funcs.SaveAccount(lineID, services.FuncAccountInput{KeyID: "LTAI5tAbCdEfGh8Q2", Secret: "s3cret-value", RoleArn: "acs:ram::1234567890:role/hexlm-fc"}, "owner", h.now)
	require.NoError(t, err)
	result, body := h.act(alice, funcTicket("render"))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	ticket := body.GetFuncTicket()
	require.Equal(t, models.FuncProviderAliyun, ticket.GetProvider())
	require.Equal(t, "https://1234567890.cn-hangzhou.fc.aliyuncs.com", ticket.GetEndpoint())
	require.Equal(t, "cn-hangzhou", ticket.GetRegion())
	require.Equal(t, "render_pdf", ticket.GetFunctionName())
	require.Equal(t, []string{"AccessKeyId", "AccessKeySecret", "SecurityToken"}, sortedKeys(ticket.GetCredential()))
	require.NotZero(t, ticket.GetExpiresAt())

	// A lock the identity does not hold: 53.
	require.NoError(t, h.db.Create(&models.FuncCredential{
		ID: "f-2", AppID: lineID, FunctionID: "ocr", Region: "cn-hangzhou", FunctionName: "ocr", RequiredFeat: "pro", CreatedAt: h.now, UpdatedAt: h.now,
	}).Error)
	result, _ = h.act(alice, funcTicket("ocr"))
	require.Equal(t, termv1.Status_STATUS_FEATURE_LOCKED, result.Status)

	// The vendor refusing is 51; the vendor down is 65 with a time to retry.
	sts.Set("NoPermission", false)
	require.NoError(t, h.db.Create(&models.EditionBase{AppID: lineID, FeatCodes: "pro"}).Error)
	result, _ = h.act(alice, funcTicket("ocr"))
	require.Equal(t, termv1.Status_STATUS_FUNC_TICKET_REFUSED, result.Status)
	sts.Set("", true)
	result, _ = h.act(alice, funcTicket("ocr"))
	require.Equal(t, termv1.Status_STATUS_TEMPORARILY_UNAVAILABLE, result.Status)
	require.EqualValues(t, h.now.Add(30*time.Second).UnixMilli(), result.Reject.GetRetryAfter())

	// The cloud switch pauses functions with the other primitives.
	require.NoError(t, h.db.Model(&models.App{}).Where("app_id = ?", lineID).Update("cloud_enabled", false).Error)
	result, _ = h.act(alice, funcTicket("render"))
	require.Equal(t, termv1.Status_STATUS_CLOUD_PAUSED, result.Status)
}

func sortedKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for _, key := range []string{"AccessKeyId", "AccessKeySecret", "SecurityToken"} {
		if values[key] != "" {
			keys = append(keys, key)
		}
	}
	return keys
}
