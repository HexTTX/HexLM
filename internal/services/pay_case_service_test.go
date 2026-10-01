package services

import (
	"strings"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func TestPayCaseListFiltersSearchesAndJoinsTheLocalPurchase(t *testing.T) {
	f := setupPaymentFlow(t)
	cases := NewPayCaseService(f.db)
	purchase := f.purchase(t, models.PurchaseChannelStore, 2990, "")
	appID, purchaseID := purchase.AppID, purchase.PurchaseID
	remote := int64(1)
	add := func(id, kind, status, outTradeNo string, foundAt time.Time, withPurchase bool) {
		row := models.PayCase{PayCaseID: id, UserID: "owner-1", MerchantConfigID: f.merchant.MerchantConfigID, Kind: kind,
			FoundBy: models.PayCaseFoundByRecon, Status: status, OutTradeNo: outTradeNo, PlatformTxnID: "tx-" + id, FoundAt: foundAt}
		if withPurchase {
			row.AppID, row.PurchaseID, row.RemoteAmountMinor = &appID, &purchaseID, &remote
		}
		require.NoError(t, f.db.Create(&row).Error)
	}
	add("case-1", models.PayCaseAmountMismatch, models.PayCaseStatusOpen, "ptAlpha", flowNow, true)
	add("case-2", models.PayCaseLocalMissing, models.PayCaseStatusOpen, "ptBravo", flowNow.Add(time.Minute), false)
	add("case-3", models.PayCaseRemoteMissing, models.PayCaseStatusResolved, "ptCharlie", flowNow.Add(2*time.Minute), false)
	require.NoError(t, f.db.Create(&models.PayCase{PayCaseID: "case-other", UserID: "owner-2", MerchantConfigID: "mc-Othe-r001",
		Kind: models.PayCaseLocalMissing, FoundBy: models.PayCaseFoundByRecon, Status: models.PayCaseStatusOpen, OutTradeNo: "ptAlpha2", FoundAt: flowNow}).Error)

	all, total, err := cases.List("owner-1", PayCaseFilter{})
	require.NoError(t, err)
	require.EqualValues(t, 3, total, "only the owner's cases")
	require.Equal(t, []string{"case-3", "case-2", "case-1"}, []string{all[0].PayCaseID, all[1].PayCaseID, all[2].PayCaseID}, "newest first")

	open, total, err := cases.List("owner-1", PayCaseFilter{Status: models.PayCaseStatusOpen})
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Len(t, open, 2)

	byKind, _, err := cases.List("owner-1", PayCaseFilter{Kind: models.PayCaseAmountMismatch})
	require.NoError(t, err)
	require.Len(t, byKind, 1)
	view := byKind[0]
	require.Equal(t, "微信", view.MerchantName)
	require.Equal(t, models.PayChannelWeChat, view.PayChannel)
	require.Equal(t, "绘图工坊", view.AppName)
	require.Equal(t, purchase.DisplayCode, view.DisplayCode)
	require.Equal(t, models.PurchaseStatusCreated, view.PurchaseStatus)
	require.EqualValues(t, 2990, *view.LocalAmountMinor)
	require.EqualValues(t, 1, *view.RemoteAmountMinor)

	found, _, err := cases.List("owner-1", PayCaseFilter{Query: "Bravo"})
	require.NoError(t, err)
	require.Len(t, found, 1)
	require.Equal(t, "case-2", found[0].PayCaseID)
	found, _, err = cases.List("owner-1", PayCaseFilter{Query: purchase.DisplayCode})
	require.NoError(t, err)
	require.Len(t, found, 1, "the local purchase code finds its case")
	require.Equal(t, "case-1", found[0].PayCaseID)

	paged, total, err := cases.List("owner-1", PayCaseFilter{Page: 2, PageSize: 2})
	require.NoError(t, err)
	require.EqualValues(t, 3, total)
	require.Len(t, paged, 1)

	_, _, err = cases.List("owner-1", PayCaseFilter{Kind: "Whatever"})
	require.ErrorIs(t, err, ErrPayCaseInvalid)
	_, _, err = cases.List("owner-1", PayCaseFilter{Status: "Closed"})
	require.ErrorIs(t, err, ErrPayCaseInvalid)
}

func TestPayCaseResolveWritesTheConclusionOnce(t *testing.T) {
	f := setupPaymentFlow(t)
	cases := NewPayCaseService(f.db)
	require.NoError(t, f.db.Create(&models.User{UserID: "owner-1", Username: "owner", DisplayName: "会长甲", Role: models.UserRoleSuperAdmin}).Error)
	require.NoError(t, f.db.Create(&models.PayCase{PayCaseID: "case-1", UserID: "owner-1", MerchantConfigID: f.merchant.MerchantConfigID,
		Kind: models.PayCaseLocalMissing, FoundBy: models.PayCaseFoundByCallback, Status: models.PayCaseStatusOpen, OutTradeNo: "ptAlpha", FoundAt: flowNow}).Error)

	_, err := cases.Resolve("owner-1", "case-1", "   ", flowNow)
	require.ErrorIs(t, err, ErrPayCaseInvalid)
	_, err = cases.Resolve("owner-1", "case-1", strings.Repeat("核", PayCaseResolutionMaxRunes+1), flowNow)
	require.ErrorIs(t, err, ErrPayCaseInvalid)
	_, err = cases.Resolve("owner-2", "case-1", "核对过了", flowNow)
	require.ErrorIs(t, err, ErrPayCaseNotFound, "another owner's case is the same as none")

	view, err := cases.Resolve("owner-1", "case-1", "  到商户后台原路退了  ", flowNow.Add(time.Hour))
	require.NoError(t, err)
	require.Equal(t, models.PayCaseStatusResolved, view.Status)
	require.Equal(t, "到商户后台原路退了", view.Resolution)
	require.Equal(t, "会长甲", view.ResolvedByName)
	require.True(t, view.ResolvedAt.Equal(flowNow.Add(time.Hour)))

	_, err = cases.Resolve("owner-1", "case-1", "再结一次", flowNow)
	require.ErrorIs(t, err, ErrPayCaseResolved, "a resolved case stays resolved")
}

func TestReconProgressShowsHowFarEachConfigGot(t *testing.T) {
	f := setupPaymentFlow(t)
	require.NoError(t, f.db.Create(&models.MerchantConfig{MerchantConfigID: "mc-Aggr-eg01", UserID: "owner-1", Name: "云购",
		PayChannel: models.PayChannelAggregator, Wallet: models.WalletWeChat, MerchantID: "10000001", MerchantKey: "k",
		Status: models.MerchantStatusEnabled, CreatedAt: flowNow, UpdatedAt: flowNow}).Error)
	for _, run := range []models.ReconRun{
		{MerchantConfigID: f.merchant.MerchantConfigID, BillDate: "2026-09-29", Status: models.ReconStatusFailed, Attempts: 1, Error: "旧的", UpdatedAt: flowNow},
		{MerchantConfigID: f.merchant.MerchantConfigID, BillDate: "2026-09-30", Status: models.ReconStatusFailed, Attempts: 3, Error: "渠道没有答应", UpdatedAt: flowNow},
		{MerchantConfigID: f.merchant.MerchantConfigID, BillDate: "2026-10-01", Status: models.ReconStatusDone, Attempts: 1, UpdatedAt: flowNow},
	} {
		require.NoError(t, f.db.Create(&run).Error)
	}

	progress, err := NewPayCaseService(f.db).ReconProgress("owner-1", flowNow)
	require.NoError(t, err)
	require.Len(t, progress, 2)
	require.Equal(t, f.merchant.MerchantConfigID, progress[0].MerchantConfigID, "direct WeChat before the aggregator")
	byID := map[string]ReconProgressView{}
	for _, view := range progress {
		byID[view.MerchantConfigID] = view
	}
	direct := byID[f.merchant.MerchantConfigID]
	require.True(t, direct.Reconciled)
	require.Equal(t, "2026-10-01", direct.DoneThrough)
	require.Equal(t, "2026-09-30", direct.FailedDate, "the latest day that did not get done")
	require.Equal(t, "渠道没有答应", direct.FailedReason)
	require.Equal(t, 3, direct.FailedAttempts)
	require.False(t, byID["mc-Aggr-eg01"].Reconciled)

	other, err := NewPayCaseService(f.db).ReconProgress("owner-2", flowNow)
	require.NoError(t, err)
	require.Empty(t, other)
}
