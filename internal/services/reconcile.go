package services

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/kit/alert"
	"hexlm/payment"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	// reconLookbackDays is how many bill days back a pass looks for days not yet done; it is also
	// how long a day's cap buckets are kept.
	reconLookbackDays = 7
	// reconBillHour is the Beijing hour after which yesterday's bill is pulled; channels publish
	// the bills in the morning.
	reconBillHour  = 10
	billDateLayout = "2006-01-02"
)

// reconChannels are the channels whose bills are matched line by line. The aggregator only hands
// out settlement statements, so its configs are not reconciled.
var reconChannels = []string{models.PayChannelWeChat, models.PayChannelAlipay}

// paidStatuses are the purchase states that took money through a channel.
var paidStatuses = []string{models.PurchaseStatusPaid, models.PurchaseStatusFulfilled, models.PurchaseStatusRefunded}

// ReconcileResult counts what one reconciliation pass did.
type ReconcileResult struct {
	Done, Failed, CasesOpened int
}

// Reconcile is the third line of defense after the callback and the active query. For every
// direct merchant config it takes the bill days of the last seven days that are not Done and
// matches each bill against the local purchases. A day that failed is tried again on a later
// calendar day, so a channel that is down is not asked every pass. Cap buckets older than the
// lookback are dropped in the same pass.
func (s *PaymentFlowService) Reconcile(now time.Time) (ReconcileResult, error) {
	var result ReconcileResult
	today := biztime.GetBizDayStart(now)
	latest := today.AddDate(0, 0, -1)
	if biztime.ToBizTime(now).Hour() < reconBillHour {
		latest = today.AddDate(0, 0, -2)
	}
	earliest := today.AddDate(0, 0, -reconLookbackDays)

	var merchants []models.MerchantConfig
	if err := s.db.Where("pay_channel IN ?", reconChannels).Order("merchant_config_id").Find(&merchants).Error; err != nil {
		return result, err
	}
	for i := range merchants {
		merchant := &merchants[i]
		var runs []models.ReconRun
		if err := s.db.Where("merchant_config_id = ? AND bill_date >= ?", merchant.MerchantConfigID, earliest.Format(billDateLayout)).
			Find(&runs).Error; err != nil {
			return result, err
		}
		previous := map[string]*models.ReconRun{}
		for j := range runs {
			previous[runs[j].BillDate] = &runs[j]
		}
		first := earliest
		if created := biztime.GetBizDayStart(merchant.CreatedAt); created.After(first) {
			first = created
		}
		var failedDays []string
		var firstFailure error
		for day := first; !day.After(latest); day = day.AddDate(0, 0, 1) {
			date := day.Format(billDateLayout)
			run := previous[date]
			if run != nil && (run.Status == models.ReconStatusDone || !biztime.GetBizDayStart(run.UpdatedAt).Before(today)) {
				continue
			}
			rows, opened, dayErr := s.reconcileDay(merchant, day, now)
			result.CasesOpened += opened
			if err := saveReconRun(s.db, merchant.MerchantConfigID, date, run, rows, opened, dayErr, now); err != nil {
				return result, err
			}
			if dayErr != nil {
				result.Failed++
				failedDays = append(failedDays, date)
				if firstFailure == nil {
					firstFailure = dayErr
				}
				continue
			}
			result.Done++
		}
		if len(failedDays) > 0 {
			alert.SendEvent("payment.recon_failed", alert.LevelWarning, "recon_failed:"+merchant.MerchantConfigID+":"+today.Format(billDateLayout),
				"对账没对完", fmt.Sprintf("收款配置 %s 有 %d 个账单日没对完，最早一天是 %s：%s。次日再拉，请到对账差异页看进度。",
					merchant.Name, len(failedDays), failedDays[0], reconFailureText(firstFailure)),
				alert.Field{Key: "user_id", Value: merchant.UserID}, alert.Field{Key: "merchant_config_id", Value: merchant.MerchantConfigID},
				alert.Field{Key: "bill_date", Value: failedDays[0]})
		}
	}
	err := s.db.Where("biz_date < ?", earliest.Format(billDateLayout)).Delete(&models.PayCapBucket{}).Error
	return result, err
}

// reconcileDay matches one bill day of one config and reports the bill lines and the new cases.
// Payment lines go through the same booking as callbacks; refund lines the purchase has not
// recorded become cases. Purchases booked that day but absent from the bill are asked about once
// more, since a purchase paid around midnight may sit on the neighbouring day's bill.
func (s *PaymentFlowService) reconcileDay(merchant *models.MerchantConfig, day, now time.Time) (int, int, error) {
	gateway, err := openMerchantGateway(merchant, NotifyURL(merchant.MerchantConfigID))
	if err != nil {
		return 0, 0, fmt.Errorf("打不开这套配置：%w", err)
	}
	records, err := gateway.Bill(day.Format(billDateLayout))
	if err != nil && payment.GetErrorCode(err) != payment.ErrCodeBillNotExist {
		return 0, 0, fmt.Errorf("账单没拉到：%w", err)
	}
	opened := 0
	inBill := map[string]bool{}
	for _, record := range records {
		var newCase bool
		switch record.Kind {
		case payment.BillPayment:
			inBill[record.OutTradeNo] = true
			outcome, err := s.confirmPaid(merchant, record.OutTradeNo, record.TradeNo, record.AmountMinor, record.At, models.PayCaseFoundByRecon, now)
			if err != nil {
				return len(records), opened, err
			}
			newCase = outcome.caseOpened
		case payment.BillRefund:
			if newCase, err = s.checkRefund(merchant, record, now); err != nil {
				return len(records), opened, err
			}
		}
		if newCase {
			opened++
		}
	}

	next := day.AddDate(0, 0, 1)
	paidFrom, paidFromAt := instantCondition(s.db, "paid_at", ">=", day)
	paidTo, paidToAt := instantCondition(s.db, "paid_at", "<", next)
	var paid []models.Purchase
	if err := s.db.Where("merchant_config_id = ? AND status IN ?", merchant.MerchantConfigID, paidStatuses).
		Where(paidFrom, paidFromAt).Where(paidTo, paidToAt).
		Find(&paid).Error; err != nil {
		return len(records), opened, err
	}
	for i := range paid {
		purchase := &paid[i]
		if purchase.OutTradeNo == nil || inBill[*purchase.OutTradeNo] {
			continue
		}
		order, err := gateway.Query(*purchase.OutTradeNo)
		if err == nil && (order.Status == payment.PaymentStatusPaid || order.Status == payment.PaymentStatusRefunded) {
			continue
		}
		if err != nil && payment.GetErrorCode(err) != payment.ErrCodeOrderNotFound {
			return len(records), opened, fmt.Errorf("核单 %s 没核成：%w", *purchase.OutTradeNo, err)
		}
		txnID := ""
		if purchase.PlatformTxnID != nil {
			txnID = *purchase.PlatformTxnID
		}
		newCase, err := recordPayCase(s.db, merchant, purchase, models.PayCaseRemoteMissing, models.PayCaseFoundByRecon,
			*purchase.OutTradeNo, txnID, nil, "本地已收款，账单里没有，渠道也查无此单", now)
		if err != nil {
			return len(records), opened, err
		}
		if newCase {
			opened++
		}
	}

	startFrom, startFromAt := instantCondition(s.db, "pay_started_at", ">=", day)
	startTo, startToAt := instantCondition(s.db, "pay_started_at", "<", next)
	var waiting []models.Purchase
	if err := s.db.Where("merchant_config_id = ? AND status = ?", merchant.MerchantConfigID, models.PurchaseStatusCreated).
		Where(startFrom, startFromAt).Where(startTo, startToAt).Find(&waiting).Error; err != nil {
		return len(records), opened, err
	}
	for i := range waiting {
		purchase := &waiting[i]
		if purchase.OutTradeNo == nil {
			continue
		}
		order, err := gateway.Query(*purchase.OutTradeNo)
		switch {
		case err == nil && order.Status == payment.PaymentStatusPaid:
			outcome, err := s.confirmPaid(merchant, *purchase.OutTradeNo, order.TradeNo, order.AmountMinor, order.PaidAt, models.PayCaseFoundByRecon, now)
			if err != nil {
				return len(records), opened, err
			}
			if outcome.caseOpened {
				opened++
			}
		case err != nil && payment.GetErrorCode(err) == payment.ErrCodeOrderNotFound:
			closed, err := s.closeLocally(purchase, merchant, now)
			if err != nil {
				return len(records), opened, err
			}
			if closed {
				alert.SendEvent("payment.recon_closed", alert.LevelWarning, "recon_closed:"+*purchase.OutTradeNo,
					"对账关了一笔待支付单", "渠道查无此单，这一单没收到钱，已在本地关闭并释放额度。",
					alert.Field{Key: "user_id", Value: merchant.UserID}, alert.Field{Key: "merchant_config_id", Value: merchant.MerchantConfigID},
					alert.Field{Key: "out_trade_no", Value: *purchase.OutTradeNo})
			}
		case err != nil:
			return len(records), opened, fmt.Errorf("核单 %s 没核成：%w", *purchase.OutTradeNo, err)
		}
	}
	return len(records), opened, nil
}

// checkRefund records a refund line the purchase has not recorded: either the refund callback
// and query both failed, or the owner refunded in the channel's console.
func (s *PaymentFlowService) checkRefund(merchant *models.MerchantConfig, record payment.BillRecord, now time.Time) (bool, error) {
	var purchase models.Purchase
	err := s.db.Where("out_trade_no = ? AND merchant_config_id = ?", record.OutTradeNo, merchant.MerchantConfigID).Take(&purchase).Error
	amount := record.AmountMinor
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return recordPayCase(s.db, merchant, nil, models.PayCaseRefundMissing, models.PayCaseFoundByRecon,
			record.OutTradeNo, record.TradeNo, &amount, "渠道退了款，本地没有这个单号", now)
	}
	if err != nil || purchase.Status == models.PurchaseStatusRefunded {
		return false, err
	}
	return recordPayCase(s.db, merchant, &purchase, models.PayCaseRefundMissing, models.PayCaseFoundByRecon,
		record.OutTradeNo, record.TradeNo, &amount, "渠道已退款，本地这一单还是"+purchaseStatusWords(purchase.Status), now)
}

// saveReconRun writes how far a bill day got. Attempts and the cases opened add up over the
// days the bill day is tried.
func saveReconRun(db *gorm.DB, merchantConfigID, date string, previous *models.ReconRun, rows, opened int, dayErr error, now time.Time) error {
	run := models.ReconRun{
		MerchantConfigID: merchantConfigID, BillDate: date, Status: models.ReconStatusDone,
		Attempts: 1, BillRows: rows, CasesOpened: opened, UpdatedAt: now,
	}
	if previous != nil {
		run.Attempts += previous.Attempts
		run.CasesOpened += previous.CasesOpened
	}
	if dayErr != nil {
		run.Status, run.Error = models.ReconStatusFailed, truncateRunes(reconFailureText(dayErr), 500)
	}
	return db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&run).Error
}

// reconFailureText words a failed bill day for the owner.
func reconFailureText(err error) string {
	if err == nil {
		return ""
	}
	var paymentErr *payment.PaymentError
	if !errors.As(err, &paymentErr) {
		return err.Error()
	}
	reason := map[payment.ErrorCode]string{
		payment.ErrCodeSignFailed:      "渠道不认这套密钥",
		payment.ErrCodeVerifyFailed:    "应答验签不过",
		payment.ErrCodeRequestFailed:   "渠道没有答应",
		payment.ErrCodeResponseInvalid: "账单内容不对",
		payment.ErrCodeConfigInvalid:   "密钥格式不对",
	}[paymentErr.Code]
	if reason == "" {
		return err.Error()
	}
	return reason + "（" + err.Error() + "）"
}

// isReconciled reports whether a config's channel is reconciled at all.
func isReconciled(channel string) bool {
	return slices.Contains(reconChannels, channel)
}
