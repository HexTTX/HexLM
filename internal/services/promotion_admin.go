package services

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"hexlm/database/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	// ErrPromotionInvalid is a coupon or sale form the console cannot keep.
	ErrPromotionInvalid = errors.New("promotion invalid")
	// ErrPromotionNotFound is a coupon or sale that is not on the line.
	ErrPromotionNotFound = errors.New("promotion not found")
	// ErrCouponCodeTaken is a code another coupon of the line already uses.
	ErrCouponCodeTaken = errors.New("coupon code taken")
	// ErrCouponUsed refuses deleting a coupon an order took; it can only be paused.
	ErrCouponUsed = errors.New("coupon was used")
	// ErrSaleOverlap is a sale sharing a row and some time with another sale of the line.
	ErrSaleOverlap = errors.New("sale overlaps another")
	// ErrSaleStarted refuses changing or deleting a sale that has begun; it can only end early.
	ErrSaleStarted = errors.New("sale already started")
	// ErrSaleNotRunning refuses ending a sale that is not on.
	ErrSaleNotRunning = errors.New("sale not running")
)

const (
	promotionNameMax    = 30
	promotionAmountMax  = PriceAmountMaxMinor
	promotionRateMax    = 9999
	couponTotalLimitMax = 1_000_000
	couponUserLimitMax  = 1000
)

// couponCodePattern is the shape of a stored coupon code.
var couponCodePattern = regexp.MustCompile(`^[A-Z0-9]{4,32}$`)

// Where a coupon or a sale stands for the console's list.
const (
	PromotionStateActive   = "active"
	PromotionStateUpcoming = "upcoming"
	PromotionStatePaused   = "paused"
	PromotionStateEnded    = "ended"
	PromotionStateUsedUp   = "used_up"
)

// SaleOverlapError names the sale a new or changed one would overlap.
type SaleOverlapError struct {
	Name string
}

func (e *SaleOverlapError) Error() string { return fmt.Sprintf("sale overlaps %q", e.Name) }

func (e *SaleOverlapError) Is(target error) bool { return target == ErrSaleOverlap }

// CouponInput is what the console sets on a coupon; Code and AppID only on a new one.
type CouponInput struct {
	Code          string
	Name          string
	Kind          string
	OffMinor      *int64
	RateBps       *int64
	CapMinor      *int64
	MinSpendMinor *int64
	PriceIDs      []string
	TotalLimit    *int64
	PerUserLimit  *int64
	StartAt       time.Time
	EndAt         time.Time
}

// CouponView is a coupon as the console lists it.
type CouponView struct {
	models.Coupon
	PriceIDs []string `json:"price_ids"`
	State    string   `json:"state"`
}

// SaleInput is what the console sets on a sale.
type SaleInput struct {
	Name     string
	RateBps  int64
	PriceIDs []string
	StartAt  time.Time
	EndAt    time.Time
}

// SaleView is a sale as the console lists it.
type SaleView struct {
	models.PriceSale
	PriceIDs []string `json:"price_ids"`
	State    string   `json:"state"`
}

// PromotionService keeps a line's coupons and sales (FD 三十六). Ownership of the line is checked
// by the caller.
type PromotionService struct {
	db *gorm.DB
}

// NewPromotionService creates the service. A DB may be injected for tests.
func NewPromotionService(db ...*gorm.DB) *PromotionService {
	return &PromotionService{db: selectServiceDB(db...)}
}

// CouponLine names the line a coupon belongs to, for the caller to check ownership.
func (s *PromotionService) CouponLine(couponID string) (string, error) {
	var coupon models.Coupon
	err := s.db.Select("app_id").Where("coupon_id = ?", couponID).Take(&coupon).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", ErrPromotionNotFound
	}
	return coupon.AppID, err
}

// SaleLine names the line a sale belongs to, for the caller to check ownership.
func (s *PromotionService) SaleLine(saleID string) (string, error) {
	var sale models.PriceSale
	err := s.db.Select("app_id").Where("sale_id = ?", saleID).Take(&sale).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", ErrPromotionNotFound
	}
	return sale.AppID, err
}

func couponState(coupon *models.Coupon, now time.Time) string {
	switch {
	case !now.Before(coupon.EndAt):
		return PromotionStateEnded
	case coupon.Status == models.CouponStatusPaused:
		return PromotionStatePaused
	case coupon.TotalLimit != nil && coupon.UsedCount >= *coupon.TotalLimit:
		return PromotionStateUsedUp
	case now.Before(coupon.StartAt):
		return PromotionStateUpcoming
	}
	return PromotionStateActive
}

func saleState(sale *models.PriceSale, now time.Time) string {
	switch {
	case !now.Before(sale.EndAt):
		return PromotionStateEnded
	case now.Before(sale.StartAt):
		return PromotionStateUpcoming
	}
	return PromotionStateActive
}

func newCouponView(coupon models.Coupon, now time.Time) CouponView {
	return CouponView{Coupon: coupon, PriceIDs: priceIDList(coupon.PriceIDs), State: couponState(&coupon, now)}
}

func newSaleView(sale models.PriceSale, now time.Time) SaleView {
	return SaleView{PriceSale: sale, PriceIDs: priceIDList(sale.PriceIDs), State: saleState(&sale, now)}
}

// promotionRows checks the price rows a coupon or sale names: rows of the line sold in the store
// or the app, without repeats. It returns them joined the way they are stored.
func (s *PromotionService) promotionRows(appID string, priceIDs []string) (string, error) {
	if len(priceIDs) == 0 {
		return "", nil
	}
	seen := []string{}
	for _, id := range priceIDs {
		id = strings.TrimSpace(id)
		if id == "" || slices.Contains(seen, id) {
			return "", ErrPromotionInvalid
		}
		seen = append(seen, id)
	}
	var rows []models.Pricing
	if err := s.db.Select("price_id", "channels").Where("app_id = ? AND price_id IN ?", appID, seen).Find(&rows).Error; err != nil {
		return "", err
	}
	if len(rows) != len(seen) {
		return "", ErrPromotionInvalid
	}
	for _, row := range rows {
		channels := strings.Split(row.Channels, ",")
		if !slices.Contains(channels, models.PurchaseChannelStore) && !slices.Contains(channels, models.PurchaseChannelInApp) {
			return "", ErrPromotionInvalid
		}
	}
	return strings.Join(seen, ","), nil
}

func promotionName(name string) (string, bool) {
	name = strings.TrimSpace(name)
	count := utf8.RuneCountInString(name)
	return name, count >= 1 && count <= promotionNameMax && !strings.ContainsAny(name, "\r\n")
}

func optionalWithin(value *int64, low, high int64) bool {
	return value == nil || (*value >= low && *value <= high)
}

// checkCoupon reads a coupon form onto a row, all fields but its key.
func (s *PromotionService) checkCoupon(appID string, input CouponInput, coupon *models.Coupon) error {
	name, ok := promotionName(input.Name)
	if !ok || !input.StartAt.Before(input.EndAt) || !optionalWithin(input.MinSpendMinor, 1, promotionAmountMax) ||
		!optionalWithin(input.TotalLimit, 1, couponTotalLimitMax) || !optionalWithin(input.PerUserLimit, 1, couponUserLimitMax) {
		return ErrPromotionInvalid
	}
	switch input.Kind {
	case models.CouponKindAmount:
		if input.OffMinor == nil || !optionalWithin(input.OffMinor, 1, promotionAmountMax) || input.RateBps != nil || input.CapMinor != nil {
			return ErrPromotionInvalid
		}
	case models.CouponKindRate:
		if input.RateBps == nil || !optionalWithin(input.RateBps, 1, promotionRateMax) || input.OffMinor != nil || !optionalWithin(input.CapMinor, 1, promotionAmountMax) {
			return ErrPromotionInvalid
		}
	default:
		return ErrPromotionInvalid
	}
	priceIDs, err := s.promotionRows(appID, input.PriceIDs)
	if err != nil {
		return err
	}
	coupon.Name, coupon.Kind, coupon.OffMinor, coupon.RateBps, coupon.CapMinor = name, input.Kind, input.OffMinor, input.RateBps, input.CapMinor
	coupon.MinSpendMinor, coupon.PriceIDs, coupon.TotalLimit, coupon.PerUserLimit = input.MinSpendMinor, priceIDs, input.TotalLimit, input.PerUserLimit
	coupon.StartAt, coupon.EndAt = input.StartAt, input.EndAt
	return nil
}

// Coupons lists a line's coupons, newest first, narrowed by state and by a search over the code
// and the name.
func (s *PromotionService) Coupons(appID, state, query string, now time.Time) ([]CouponView, error) {
	if state != "" && !slices.Contains([]string{PromotionStateActive, PromotionStateUpcoming, PromotionStatePaused, PromotionStateEnded, PromotionStateUsedUp}, state) {
		return nil, ErrPromotionInvalid
	}
	db := s.db.Where("app_id = ?", appID)
	if keyword := strings.TrimSpace(query); keyword != "" {
		like := "%" + strings.ToUpper(keyword) + "%"
		db = db.Where("(code LIKE ? OR UPPER(name) LIKE ?)", like, like)
	}
	var coupons []models.Coupon
	if err := db.Order(newestFirst(s.db, "created_at", "coupon_id")).Find(&coupons).Error; err != nil {
		return nil, err
	}
	views := []CouponView{}
	for _, coupon := range coupons {
		view := newCouponView(coupon, now)
		if state == "" || view.State == state {
			views = append(views, view)
		}
	}
	return views, nil
}

// CreateCoupon adds a coupon to a line; its code is stored upper case and must be new on the line.
func (s *PromotionService) CreateCoupon(appID string, input CouponInput, now time.Time) (*CouponView, error) {
	code := normalizeCouponCode(input.Code)
	if !couponCodePattern.MatchString(code) {
		return nil, ErrPromotionInvalid
	}
	coupon := models.Coupon{CouponID: uuid.NewString(), AppID: appID, Code: code, Status: models.CouponStatusActive, CreatedAt: now, UpdatedAt: now}
	if err := s.checkCoupon(appID, input, &coupon); err != nil {
		return nil, err
	}
	var taken int64
	if err := s.db.Model(&models.Coupon{}).Where("app_id = ? AND code = ?", appID, code).Count(&taken).Error; err != nil {
		return nil, err
	}
	if taken > 0 {
		return nil, ErrCouponCodeTaken
	}
	if err := s.db.Create(&coupon).Error; err != nil {
		return nil, err
	}
	view := newCouponView(coupon, now)
	return &view, nil
}

// Coupon loads one coupon of a line.
func (s *PromotionService) Coupon(appID, couponID string, now time.Time) (*CouponView, error) {
	var coupon models.Coupon
	err := s.db.Where("coupon_id = ? AND app_id = ?", couponID, appID).Take(&coupon).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrPromotionNotFound
	}
	if err != nil {
		return nil, err
	}
	view := newCouponView(coupon, now)
	return &view, nil
}

// UpdateCoupon changes a coupon's terms; orders already placed keep what they were priced at.
func (s *PromotionService) UpdateCoupon(appID, couponID string, input CouponInput, now time.Time) (*CouponView, error) {
	current, err := s.Coupon(appID, couponID, now)
	if err != nil {
		return nil, err
	}
	coupon := current.Coupon
	if err := s.checkCoupon(appID, input, &coupon); err != nil {
		return nil, err
	}
	coupon.UpdatedAt = now
	if err := s.db.Model(&models.Coupon{}).Where("coupon_id = ?", couponID).Select("name", "kind", "off_minor", "rate_bps", "cap_minor",
		"min_spend_minor", "price_ids", "total_limit", "per_user_limit", "start_at", "end_at", "updated_at").Updates(&coupon).Error; err != nil {
		return nil, err
	}
	return s.Coupon(appID, couponID, now)
}

// SetCouponStatus pauses or resumes a coupon.
func (s *PromotionService) SetCouponStatus(appID, couponID, status string, now time.Time) (*CouponView, error) {
	if status != models.CouponStatusActive && status != models.CouponStatusPaused {
		return nil, ErrPromotionInvalid
	}
	if _, err := s.Coupon(appID, couponID, now); err != nil {
		return nil, err
	}
	if err := s.db.Model(&models.Coupon{}).Where("coupon_id = ?", couponID).Updates(map[string]any{"status": status, "updated_at": now}).Error; err != nil {
		return nil, err
	}
	return s.Coupon(appID, couponID, now)
}

// DeleteCoupon removes a coupon no order ever took; one that was used can only be paused.
func (s *PromotionService) DeleteCoupon(appID, couponID string, now time.Time) (*CouponView, error) {
	current, err := s.Coupon(appID, couponID, now)
	if err != nil {
		return nil, err
	}
	var used int64
	if err := s.db.Model(&models.Purchase{}).Where("coupon_id = ?", couponID).Count(&used).Error; err != nil {
		return nil, err
	}
	if used > 0 || current.UsedCount > 0 {
		return nil, ErrCouponUsed
	}
	return current, s.db.Where("coupon_id = ?", couponID).Delete(&models.Coupon{}).Error
}

// checkSale reads a sale form and refuses one sharing a row and some time with another sale of the
// line.
func (s *PromotionService) checkSale(appID, saleID string, input SaleInput, sale *models.PriceSale, now time.Time) error {
	name, ok := promotionName(input.Name)
	if !ok || input.RateBps < 1 || input.RateBps > promotionRateMax || !input.StartAt.Before(input.EndAt) || !input.EndAt.After(now) {
		return ErrPromotionInvalid
	}
	priceIDs, err := s.promotionRows(appID, input.PriceIDs)
	if err != nil {
		return err
	}
	beginsBefore, endAt := instantCondition(s.db, "start_at", "<", input.EndAt)
	endsAfter, startAt := instantCondition(s.db, "end_at", ">", input.StartAt)
	var others []models.PriceSale
	if err := s.db.Where("app_id = ? AND sale_id <> ?", appID, saleID).Where(beginsBefore, endAt).Where(endsAfter, startAt).
		Find(&others).Error; err != nil {
		return err
	}
	mine := priceIDList(priceIDs)
	for _, other := range others {
		theirs := priceIDList(other.PriceIDs)
		if len(mine) == 0 || len(theirs) == 0 || slices.ContainsFunc(mine, func(id string) bool { return slices.Contains(theirs, id) }) {
			return &SaleOverlapError{Name: other.Name}
		}
	}
	sale.Name, sale.RateBps, sale.PriceIDs, sale.StartAt, sale.EndAt = name, input.RateBps, priceIDs, input.StartAt, input.EndAt
	return nil
}

// Sales lists a line's sales, latest start first.
func (s *PromotionService) Sales(appID string, now time.Time) ([]SaleView, error) {
	var sales []models.PriceSale
	if err := s.db.Where("app_id = ?", appID).Order(newestFirst(s.db, "start_at", "sale_id")).Find(&sales).Error; err != nil {
		return nil, err
	}
	views := []SaleView{}
	for _, sale := range sales {
		views = append(views, newSaleView(sale, now))
	}
	return views, nil
}

// Sale loads one sale of a line.
func (s *PromotionService) Sale(appID, saleID string, now time.Time) (*SaleView, error) {
	var sale models.PriceSale
	err := s.db.Where("sale_id = ? AND app_id = ?", saleID, appID).Take(&sale).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrPromotionNotFound
	}
	if err != nil {
		return nil, err
	}
	view := newSaleView(sale, now)
	return &view, nil
}

// CreateSale adds a sale to a line.
func (s *PromotionService) CreateSale(appID string, input SaleInput, now time.Time) (*SaleView, error) {
	sale := models.PriceSale{SaleID: uuid.NewString(), AppID: appID, CreatedAt: now, UpdatedAt: now}
	if err := s.checkSale(appID, sale.SaleID, input, &sale, now); err != nil {
		return nil, err
	}
	if err := s.db.Create(&sale).Error; err != nil {
		return nil, err
	}
	view := newSaleView(sale, now)
	return &view, nil
}

// UpdateSale changes a sale that has not begun.
func (s *PromotionService) UpdateSale(appID, saleID string, input SaleInput, now time.Time) (*SaleView, error) {
	current, err := s.Sale(appID, saleID, now)
	if err != nil {
		return nil, err
	}
	if current.State != PromotionStateUpcoming {
		return nil, ErrSaleStarted
	}
	sale := current.PriceSale
	if err := s.checkSale(appID, saleID, input, &sale, now); err != nil {
		return nil, err
	}
	sale.UpdatedAt = now
	if err := s.db.Model(&models.PriceSale{}).Where("sale_id = ?", saleID).Select("name", "rate_bps", "price_ids", "start_at", "end_at", "updated_at").
		Updates(&sale).Error; err != nil {
		return nil, err
	}
	return s.Sale(appID, saleID, now)
}

// EndSale ends a running sale now; the rows sell at their price again at once.
func (s *PromotionService) EndSale(appID, saleID string, now time.Time) (*SaleView, error) {
	current, err := s.Sale(appID, saleID, now)
	if err != nil {
		return nil, err
	}
	if current.State != PromotionStateActive {
		return nil, ErrSaleNotRunning
	}
	if err := s.db.Model(&models.PriceSale{}).Where("sale_id = ?", saleID).Updates(map[string]any{"end_at": now, "updated_at": now}).Error; err != nil {
		return nil, err
	}
	return s.Sale(appID, saleID, now)
}

// DeleteSale removes a sale that has not begun.
func (s *PromotionService) DeleteSale(appID, saleID string, now time.Time) (*SaleView, error) {
	current, err := s.Sale(appID, saleID, now)
	if err != nil {
		return nil, err
	}
	if current.State != PromotionStateUpcoming {
		return nil, ErrSaleStarted
	}
	return current, s.db.Where("sale_id = ?", saleID).Delete(&models.PriceSale{}).Error
}
