package services

import (
	"cmp"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/kit"

	"gorm.io/gorm"
)

// PayCaseResolutionMaxRunes bounds the conclusion written when a case is resolved.
const PayCaseResolutionMaxRunes = 200

const (
	payCasePageSizeDefault = 15
	payCasePageSizeMax     = 100
)

var (
	// ErrPayCaseNotFound is returned for a case that does not exist or belongs to another owner.
	ErrPayCaseNotFound = errors.New("payment case not found")
	// ErrPayCaseResolved is returned when a case is resolved a second time.
	ErrPayCaseResolved = errors.New("payment case already resolved")
	// ErrPayCaseInvalid is returned for a bad filter or a missing or overlong conclusion.
	ErrPayCaseInvalid = errors.New("payment case request invalid")
)

var payCaseKinds = []string{
	models.PayCaseLocalMissing, models.PayCaseRemoteMissing, models.PayCaseClosedButPaid,
	models.PayCaseAmountMismatch, models.PayCaseRefundMissing, models.PayCaseFulfillStuck,
}

// PayCaseFilter narrows the case list: a status (empty for all), a kind (empty for all) and a
// search over the order number, the transaction number and the local purchase code.
type PayCaseFilter struct {
	Status, Kind, Query string
	Page, PageSize      int
}

// PayCaseView is one payment case as the console sees it, with the local purchase beside the
// channel's side.
type PayCaseView struct {
	PayCaseID         string     `json:"pay_case_id"`
	Kind              string     `json:"kind"`
	FoundBy           string     `json:"found_by"`
	Status            string     `json:"status"`
	MerchantConfigID  string     `json:"merchant_config_id"`
	MerchantName      string     `json:"merchant_name"`
	PayChannel        string     `json:"pay_channel"`
	MerchantID        string     `json:"merchant_id"`
	AppID             string     `json:"app_id"`
	AppName           string     `json:"app_name"`
	PurchaseID        string     `json:"purchase_id"`
	DisplayCode       string     `json:"display_code"`
	PurchaseStatus    string     `json:"purchase_status"`
	LocalAmountMinor  *int64     `json:"local_amount_minor"`
	RemoteAmountMinor *int64     `json:"remote_amount_minor"`
	OutTradeNo        string     `json:"out_trade_no"`
	PlatformTxnID     string     `json:"platform_txn_id"`
	PayStartedAt      *time.Time `json:"pay_started_at"`
	PaidAt            *time.Time `json:"paid_at"`
	Detail            string     `json:"detail"`
	FoundAt           time.Time  `json:"found_at"`
	Resolution        string     `json:"resolution"`
	ResolvedByName    string     `json:"resolved_by_name"`
	ResolvedAt        *time.Time `json:"resolved_at"`
}

// ReconProgressView is how far reconciliation got for one merchant config: the latest bill day
// done and the latest one in the lookback that failed. Aggregator configs are not reconciled.
type ReconProgressView struct {
	MerchantConfigID string `json:"merchant_config_id"`
	Name             string `json:"name"`
	PayChannel       string `json:"pay_channel"`
	Wallet           string `json:"wallet"`
	Reconciled       bool   `json:"reconciled"`
	DoneThrough      string `json:"done_through"`
	FailedDate       string `json:"failed_date"`
	FailedReason     string `json:"failed_reason"`
	FailedAttempts   int    `json:"failed_attempts"`
}

// PayCaseService lists and resolves an owner's payment cases and reports reconciliation progress.
type PayCaseService struct {
	db *gorm.DB
}

// NewPayCaseService creates the service. A DB may be injected for tests.
func NewPayCaseService(db ...*gorm.DB) *PayCaseService {
	return &PayCaseService{db: selectServiceDB(db...)}
}

// List returns one page of the owner's cases, newest first, and the total that match.
func (s *PayCaseService) List(userID string, filter PayCaseFilter) ([]PayCaseView, int64, error) {
	if filter.Status != "" && filter.Status != models.PayCaseStatusOpen && filter.Status != models.PayCaseStatusResolved ||
		filter.Kind != "" && !slices.Contains(payCaseKinds, filter.Kind) {
		return nil, 0, ErrPayCaseInvalid
	}
	query := s.db.Model(&models.PayCase{}).Where("pay_cases.user_id = ?", userID)
	if filter.Status != "" {
		query = query.Where("pay_cases.status = ?", filter.Status)
	}
	if filter.Kind != "" {
		query = query.Where("pay_cases.kind = ?", filter.Kind)
	}
	if keyword := kit.SanitizeSearchKeyword(filter.Query); keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("pay_cases.out_trade_no LIKE ? OR pay_cases.platform_txn_id LIKE ? OR pay_cases.purchase_id IN (?)",
			like, like, s.db.Model(&models.Purchase{}).Select("purchase_id").Where("display_code LIKE ?", like))
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	size := filter.PageSize
	if size <= 0 {
		size = payCasePageSizeDefault
	}
	size = min(size, payCasePageSizeMax)
	page := max(filter.Page, 1)
	var rows []models.PayCase
	if err := query.Order("pay_cases.found_at DESC, pay_cases.pay_case_id DESC").Limit(size).Offset((page - 1) * size).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	views, err := s.views(rows)
	return views, total, err
}

// Resolve writes the owner's conclusion and closes the case. It changes nothing on the
// purchase; a resolved case stays resolved.
func (s *PayCaseService) Resolve(userID, payCaseID, resolution string, now time.Time) (*PayCaseView, error) {
	resolution = strings.TrimSpace(resolution)
	if resolution == "" || utf8.RuneCountInString(resolution) > PayCaseResolutionMaxRunes {
		return nil, ErrPayCaseInvalid
	}
	result := s.db.Model(&models.PayCase{}).
		Where("pay_case_id = ? AND user_id = ? AND status = ?", payCaseID, userID, models.PayCaseStatusOpen).
		Updates(map[string]any{"status": models.PayCaseStatusResolved, "resolution": resolution, "resolved_by": userID, "resolved_at": now})
	if result.Error != nil {
		return nil, result.Error
	}
	var row models.PayCase
	if err := s.db.Where("pay_case_id = ? AND user_id = ?", payCaseID, userID).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPayCaseNotFound
		}
		return nil, err
	}
	if result.RowsAffected != 1 {
		return nil, ErrPayCaseResolved
	}
	views, err := s.views([]models.PayCase{row})
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

// ReconProgress reports every merchant config of the owner, direct ones with how far their
// bills got within the lookback.
func (s *PayCaseService) ReconProgress(userID string, now time.Time) ([]ReconProgressView, error) {
	var merchants []models.MerchantConfig
	if err := s.db.Where("user_id = ?", userID).Order("name").Find(&merchants).Error; err != nil {
		return nil, err
	}
	// The same order as the merchant config page: WeChat before Alipay, direct before aggregator.
	rank := func(merchant models.MerchantConfig) int {
		r := 0
		if merchant.Wallet != models.WalletWeChat {
			r += 2
		}
		if !isReconciled(merchant.PayChannel) {
			r++
		}
		return r
	}
	slices.SortStableFunc(merchants, func(a, b models.MerchantConfig) int { return cmp.Compare(rank(a), rank(b)) })
	since := biztime.GetBizDayStart(now).AddDate(0, 0, -reconLookbackDays).Format(billDateLayout)
	views := make([]ReconProgressView, 0, len(merchants))
	for _, merchant := range merchants {
		view := ReconProgressView{
			MerchantConfigID: merchant.MerchantConfigID, Name: merchant.Name, PayChannel: merchant.PayChannel,
			Wallet: merchant.Wallet, Reconciled: isReconciled(merchant.PayChannel),
		}
		if view.Reconciled {
			var done models.ReconRun
			err := s.db.Where("merchant_config_id = ? AND status = ?", merchant.MerchantConfigID, models.ReconStatusDone).
				Order("bill_date DESC").Take(&done).Error
			if err == nil {
				view.DoneThrough = done.BillDate
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, err
			}
			var failed models.ReconRun
			err = s.db.Where("merchant_config_id = ? AND status = ? AND bill_date >= ?", merchant.MerchantConfigID, models.ReconStatusFailed, since).
				Order("bill_date DESC").Take(&failed).Error
			if err == nil {
				view.FailedDate, view.FailedReason, view.FailedAttempts = failed.BillDate, failed.Error, failed.Attempts
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, err
			}
		}
		views = append(views, view)
	}
	return views, nil
}

// views joins cases with their configs, lines, purchases and the accounts that resolved them.
func (s *PayCaseService) views(rows []models.PayCase) ([]PayCaseView, error) {
	var merchantIDs, appIDs, purchaseIDs, userIDs []string
	for _, row := range rows {
		merchantIDs = append(merchantIDs, row.MerchantConfigID)
		if row.AppID != nil {
			appIDs = append(appIDs, *row.AppID)
		}
		if row.PurchaseID != nil {
			purchaseIDs = append(purchaseIDs, *row.PurchaseID)
		}
		if row.ResolvedBy != nil {
			userIDs = append(userIDs, *row.ResolvedBy)
		}
	}
	merchants := map[string]models.MerchantConfig{}
	if len(merchantIDs) > 0 {
		var found []models.MerchantConfig
		if err := s.db.Where("merchant_config_id IN ?", merchantIDs).Find(&found).Error; err != nil {
			return nil, err
		}
		for _, merchant := range found {
			merchants[merchant.MerchantConfigID] = merchant
		}
	}
	apps := map[string]string{}
	if len(appIDs) > 0 {
		var found []models.App
		if err := s.db.Unscoped().Select("app_id", "name").Where("app_id IN ?", appIDs).Find(&found).Error; err != nil {
			return nil, err
		}
		for _, app := range found {
			apps[app.AppID] = app.Name
		}
	}
	purchases := map[string]models.Purchase{}
	if len(purchaseIDs) > 0 {
		var found []models.Purchase
		if err := s.db.Where("purchase_id IN ?", purchaseIDs).Find(&found).Error; err != nil {
			return nil, err
		}
		for _, purchase := range found {
			purchases[purchase.PurchaseID] = purchase
		}
	}
	users := map[string]string{}
	if len(userIDs) > 0 {
		var found []models.User
		if err := s.db.Unscoped().Select("user_id", "username", "display_name").Where("user_id IN ?", userIDs).Find(&found).Error; err != nil {
			return nil, err
		}
		for _, user := range found {
			users[user.UserID] = cmp.Or(strings.TrimSpace(user.DisplayName), user.Username)
		}
	}
	views := make([]PayCaseView, 0, len(rows))
	for _, row := range rows {
		merchant := merchants[row.MerchantConfigID]
		view := PayCaseView{
			PayCaseID: row.PayCaseID, Kind: row.Kind, FoundBy: row.FoundBy, Status: row.Status,
			MerchantConfigID: row.MerchantConfigID, MerchantName: merchant.Name, PayChannel: merchant.PayChannel, MerchantID: merchant.MerchantID,
			RemoteAmountMinor: row.RemoteAmountMinor, OutTradeNo: row.OutTradeNo, PlatformTxnID: row.PlatformTxnID,
			Detail: row.Detail, FoundAt: row.FoundAt, Resolution: row.Resolution, ResolvedAt: row.ResolvedAt,
		}
		if row.AppID != nil {
			view.AppID, view.AppName = *row.AppID, apps[*row.AppID]
		}
		if row.PurchaseID != nil {
			if purchase, ok := purchases[*row.PurchaseID]; ok {
				amount := purchase.AmountMinor
				view.PurchaseID, view.DisplayCode, view.PurchaseStatus = purchase.PurchaseID, purchase.DisplayCode, purchase.Status
				view.LocalAmountMinor, view.PayStartedAt, view.PaidAt = &amount, purchase.PayStartedAt, purchase.PaidAt
			}
		}
		if row.ResolvedBy != nil {
			view.ResolvedByName = users[*row.ResolvedBy]
		}
		views = append(views, view)
	}
	return views, nil
}
