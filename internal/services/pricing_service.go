package services

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"hexlm/database/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Price list and tier feature errors.
var (
	ErrPriceNotFound        = errors.New("price row not found")
	ErrPriceTaken           = errors.New("item is already priced on the line")
	ErrPriceListFull        = errors.New("price list of the line is full")
	ErrPriceTypeClosed      = errors.New("item type cannot be priced on the line")
	ErrPriceItemInvalid     = errors.New("invalid priced item")
	ErrPriceEditionInvalid  = errors.New("edition cannot be sold with this item")
	ErrPriceAmountInvalid   = errors.New("invalid price")
	ErrPriceChannelInvalid  = errors.New("invalid sale entry")
	ErrTierFeaturesInvalid  = errors.New("invalid tier features")
	ErrTierFeaturesTimeOnly = errors.New("tier features need a time-billed line")
)

// Bounds of the price list. Amounts are in fen: 0.01 to 1,000,000 yuan.
const (
	PriceListMaxRows      = 100
	PriceAmountMaxMinor   = 100_000_000
	TierFeatureMaxCodes   = 20
	priceCustomMinutesMax = 5_256_000 // ten years
	priceCoinsMax         = 1_000_000_000
	priceRebindCountMax   = 100
	priceFreezeDaysMax    = 365
	priceAdDaysMax        = 3650
)

// TimeTiers lists the seven TIME tiers in the order pages show them.
var TimeTiers = []string{
	models.TimeTierCustom, models.TimeTierDays, models.TimeTierWeek, models.TimeTierMonth,
	models.TimeTierSeason, models.TimeTierYear, models.TimeTierLife,
}

// PriceTypesFor lists the item types a line may price for now, in the order pages group them. A
// time line sells no coins and a coin line no time or freeze; ads go on either;
// seat packs only on a line that takes enterprises; physical
// goods open with the step that can sell them.
func PriceTypesFor(billingMode string, enterprise bool) []string {
	types := []string{models.ItemTypeTime, models.ItemTypeRebind, models.ItemTypeFreeze, models.ItemTypeFeatCode, models.ItemTypeBizAd}
	if billingMode == models.BillingModePoints {
		types = []string{models.ItemTypeCoin, models.ItemTypeRebind, models.ItemTypeFeatCode, models.ItemTypeBizAd}
	}
	if enterprise {
		types = append(types, models.ItemTypeSeatPack)
	}
	return types
}

// PriceInput is what the owner fills in for a new price row. Only the amount and the channels
// change afterwards.
type PriceInput struct {
	ItemType    string
	ItemCode    string
	EditionID   string
	AmountMinor int64
	Channels    []string
}

// PriceEdition is an edition a price row can sell: only editions for sale, never beta ones.
type PriceEdition struct {
	EditionID string `json:"edition_id"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	Rank      int    `json:"rank"`
}

// PriceList is a line's price rows with what the page needs to add more.
type PriceList struct {
	Items       []models.Pricing
	BillingMode string
	ItemTypes   []string
	Editions    []PriceEdition
	FeatCodes   []string
}

// PricingService keeps the price list and the tier feature maps of the lines.
type PricingService struct {
	db *gorm.DB
}

// NewPricingService creates the service. A DB may be injected for tests.
func NewPricingService(db ...*gorm.DB) *PricingService {
	return &PricingService{db: selectServiceDB(db...)}
}

// WithContext returns a service whose database work honors ctx.
func (s *PricingService) WithContext(ctx context.Context) *PricingService {
	if ctx == nil {
		return s
	}
	return &PricingService{db: s.db.WithContext(ctx)}
}

// List returns the price rows of a line with the item types, editions and feature codes a new
// row may use.
func (s *PricingService) List(appID string) (*PriceList, error) {
	app, err := s.line(appID)
	if err != nil {
		return nil, err
	}
	list := &PriceList{BillingMode: app.BillingMode, ItemTypes: PriceTypesFor(app.BillingMode, app.EnterpriseEnabled), Items: []models.Pricing{}}
	if err := s.db.Where("app_id = ?", appID).Order("created_at, price_id").Find(&list.Items).Error; err != nil {
		return nil, err
	}
	if list.Editions, err = s.saleEditions(appID); err != nil {
		return nil, err
	}
	if list.FeatCodes, err = LineFeatCodes(s.db, appID); err != nil {
		return nil, err
	}
	return list, nil
}

// Get loads one price row.
func (s *PricingService) Get(priceID string) (*models.Pricing, error) {
	var row models.Pricing
	err := s.db.Where("price_id = ?", priceID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrPriceNotFound
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// Create adds a price row. Item type, item code and edition are its key: the same item can be
// priced once per edition.
func (s *PricingService) Create(appID string, in PriceInput, now time.Time) (*models.Pricing, error) {
	app, err := s.line(appID)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(PriceTypesFor(app.BillingMode, app.EnterpriseEnabled), in.ItemType) {
		return nil, ErrPriceTypeClosed
	}
	itemCode, err := normalizePriceItem(in.ItemType, in.ItemCode)
	if err != nil {
		return nil, err
	}
	if err := s.checkPriceEdition(appID, in.ItemType, in.EditionID); err != nil {
		return nil, err
	}
	channels, err := normalizePriceChannels(in.ItemType, in.Channels)
	if err != nil {
		return nil, err
	}
	if in.AmountMinor < 1 || in.AmountMinor > PriceAmountMaxMinor {
		return nil, ErrPriceAmountInvalid
	}
	row := models.Pricing{
		PriceID: uuid.NewString(), AppID: appID, ItemType: in.ItemType, ItemCode: itemCode, EditionID: in.EditionID,
		AmountMinor: in.AmountMinor, Currency: models.CurrencyCNY, Channels: channels, CreatedAt: now, UpdatedAt: now,
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		line := tx.Model(&models.Pricing{}).Where("app_id = ?", appID)
		var taken int64
		if err := line.Session(&gorm.Session{}).Where("item_type = ? AND item_code = ? AND edition_id = ?", row.ItemType, row.ItemCode, row.EditionID).
			Count(&taken).Error; err != nil {
			return err
		}
		if taken > 0 {
			return ErrPriceTaken
		}
		var held int64
		if err := line.Session(&gorm.Session{}).Count(&held).Error; err != nil {
			return err
		}
		if held >= PriceListMaxRows {
			return ErrPriceListFull
		}
		return tx.Create(&row).Error
	})
	if isUniqueViolationOn(err, "prices", "idx_prices_key", "edition_id") {
		return nil, ErrPriceTaken
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// Update changes the amount and the sale entries of a price row.
func (s *PricingService) Update(priceID string, amountMinor int64, channelList []string, now time.Time) (*models.Pricing, error) {
	if amountMinor < 1 || amountMinor > PriceAmountMaxMinor {
		return nil, ErrPriceAmountInvalid
	}
	row, err := s.Get(priceID)
	if err != nil {
		return nil, err
	}
	channels, err := normalizePriceChannels(row.ItemType, channelList)
	if err != nil {
		return nil, err
	}
	result := s.db.Model(&models.Pricing{}).Where("price_id = ?", priceID).
		Updates(map[string]any{"amount_minor": amountMinor, "channels": channels, "updated_at": now})
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, ErrPriceNotFound
	}
	return s.Get(priceID)
}

// Delete removes a price row and returns what it was.
func (s *PricingService) Delete(priceID string) (*models.Pricing, error) {
	row, err := s.Get(priceID)
	if err != nil {
		return nil, err
	}
	result := s.db.Where("price_id = ?", priceID).Delete(&models.Pricing{})
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, ErrPriceNotFound
	}
	return row, nil
}

// TierFeatures returns the feature codes of each of the seven TIME tiers of a line; a tier
// without features maps to an empty list.
func (s *PricingService) TierFeatures(appID string) (map[string][]string, error) {
	if _, err := s.billingMode(appID); err != nil {
		return nil, err
	}
	tiers := make(map[string][]string, len(TimeTiers))
	for _, tier := range TimeTiers {
		tiers[tier] = []string{}
	}
	var rows []models.TierFeatureMap
	if err := s.db.Where("app_id = ?", appID).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		if _, ok := tiers[row.Tier]; ok {
			tiers[row.Tier] = splitFeatCodes(row.FeatCodes)
		}
	}
	return tiers, nil
}

// SaveTierFeatures replaces the tier feature maps of a time line with tiers, which names every
// tier to keep; a tier left out or left empty loses its features.
func (s *PricingService) SaveTierFeatures(appID string, tiers map[string][]string, now time.Time) (map[string][]string, error) {
	billingMode, err := s.billingMode(appID)
	if err != nil {
		return nil, err
	}
	if billingMode == models.BillingModePoints {
		return nil, ErrTierFeaturesTimeOnly
	}
	cleaned := make(map[string][]string, len(tiers))
	for tier, codes := range tiers {
		if !slices.Contains(TimeTiers, tier) {
			return nil, fmt.Errorf("%w: unknown tier %q", ErrTierFeaturesInvalid, tier)
		}
		kept := []string{}
		for _, code := range codes {
			code = strings.TrimSpace(code)
			if !ValidFeatCode(code) {
				return nil, fmt.Errorf("%w: feature code %q", ErrTierFeaturesInvalid, code)
			}
			if !slices.Contains(kept, code) {
				kept = append(kept, code)
			}
		}
		if len(kept) > TierFeatureMaxCodes {
			return nil, fmt.Errorf("%w: more than %d codes on %s", ErrTierFeaturesInvalid, TierFeatureMaxCodes, tier)
		}
		cleaned[tier] = kept
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("app_id = ?", appID).Delete(&models.TierFeatureMap{}).Error; err != nil {
			return err
		}
		for _, tier := range TimeTiers {
			if len(cleaned[tier]) == 0 {
				continue
			}
			row := models.TierFeatureMap{
				MapID: uuid.NewString(), AppID: appID, Tier: tier, FeatCodes: strings.Join(cleaned[tier], ","), UpdatedAt: now,
			}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	InvalidateLineRightsCache(appID)
	return s.TierFeatures(appID)
}

// TierFeatureCodes returns the features one TIME tier of a line unlocks.
func TierFeatureCodes(db *gorm.DB, appID, tier string) ([]string, error) {
	if tier == "" {
		return nil, nil
	}
	var row models.TierFeatureMap
	err := db.Select("feat_codes").Where("app_id = ? AND tier = ?", appID, tier).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return splitFeatCodes(row.FeatCodes), nil
}

// LineFeatCodes lists every feature code a line uses, sorted: those of the main line and its
// editions, those its TIME tiers bundle and those it sells one by one. A lock on a cloud entry
// and a bundle or a single sale may name any of them.
func LineFeatCodes(db *gorm.DB, appID string) ([]string, error) {
	set := map[string]bool{}
	editions, err := NewLinePolicyService(db).GetEditions(appID)
	if err != nil {
		return nil, err
	}
	for _, code := range editions.BaseFeatCodes {
		set[code] = true
	}
	for _, edition := range editions.Editions {
		for _, code := range edition.FeatCodes {
			set[code] = true
		}
	}
	var bundles []string
	if err := db.Model(&models.TierFeatureMap{}).Where("app_id = ?", appID).Pluck("feat_codes", &bundles).Error; err != nil {
		return nil, err
	}
	for _, bundle := range bundles {
		for _, code := range splitFeatCodes(bundle) {
			set[code] = true
		}
	}
	var sold []string
	if err := db.Model(&models.Pricing{}).Where("app_id = ? AND item_type = ?", appID, models.ItemTypeFeatCode).
		Pluck("item_code", &sold).Error; err != nil {
		return nil, err
	}
	for _, itemCode := range sold {
		if code, ok := strings.CutPrefix(itemCode, featItemPrefix+":"); ok {
			set[code] = true
		}
	}
	codes := make([]string, 0, len(set))
	for code := range set {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	return codes, nil
}

func (s *PricingService) billingMode(appID string) (string, error) {
	app, err := s.line(appID)
	if err != nil {
		return "", err
	}
	return app.BillingMode, nil
}

// line reads what the price list needs of a line: how it bills and whether it takes enterprises.
func (s *PricingService) line(appID string) (*models.App, error) {
	var app models.App
	err := s.db.Select("app_id", "billing_mode", "enterprise_enabled").Where("app_id = ?", appID).Take(&app).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrPriceNotFound
	}
	if err != nil {
		return nil, err
	}
	return &app, nil
}

func (s *PricingService) saleEditions(appID string) ([]PriceEdition, error) {
	var rows []models.Edition
	if err := s.db.Where("app_id = ? AND kind = ?", appID, models.EditionKindSale).Order("edition_rank ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	editions := make([]PriceEdition, 0, len(rows))
	for _, row := range rows {
		editions = append(editions, PriceEdition{EditionID: row.EditionID, Code: row.Code, Name: row.Name, Rank: row.Rank})
	}
	return editions, nil
}

// checkPriceEdition accepts no edition, or a sale edition of the line on a time or coin row: the
// other item types do not carry an edition.
func (s *PricingService) checkPriceEdition(appID, itemType, editionID string) error {
	if editionID == "" {
		return nil
	}
	if itemType != models.ItemTypeTime && itemType != models.ItemTypeCoin {
		return ErrPriceEditionInvalid
	}
	var count int64
	if err := s.db.Model(&models.Edition{}).Where("edition_id = ? AND app_id = ? AND kind = ?", editionID, appID, models.EditionKindSale).
		Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return ErrPriceEditionInvalid
	}
	return nil
}

// normalizePriceItem checks an item code against its type and the price list's bounds and
// returns it in its one written form, so the same item cannot be priced twice under two names.
func normalizePriceItem(itemType, itemCode string) (string, error) {
	itemCode = strings.TrimSpace(itemCode)
	if itemType == models.ItemTypeSeatPack {
		days, err := ParseSeatDays(itemCode)
		if err != nil {
			return "", ErrPriceItemInvalid
		}
		return fmt.Sprintf("%s:%d", seatItemPrefix, days), nil
	}
	if itemType == models.ItemTypeBizAd {
		days, err := ParseAdDays(itemCode)
		if err != nil || days > priceAdDaysMax {
			return "", ErrPriceItemInvalid
		}
		return fmt.Sprintf("%s:%d", adItemPrefix, days), nil
	}
	if itemType == models.ItemTypeRebind {
		count, err := ParseRebindCount(itemCode)
		if err != nil || count > priceRebindCountMax {
			return "", ErrPriceItemInvalid
		}
		if count == 1 {
			return rebindItemPrefix, nil
		}
		return fmt.Sprintf("%s:%d", rebindItemPrefix, count), nil
	}
	grant, err := ParseItemCode(itemCode)
	if err != nil {
		return "", ErrPriceItemInvalid
	}
	switch {
	case itemType == models.ItemTypeTime && grant.Kind == GrantTime:
		if grant.Tier == models.TimeTierCustom && grant.Seconds/60 > priceCustomMinutesMax {
			return "", ErrPriceItemInvalid
		}
	case itemType == models.ItemTypeCoin && grant.Kind == GrantCoin:
		if grant.Coins > priceCoinsMax {
			return "", ErrPriceItemInvalid
		}
	case itemType == models.ItemTypeFreeze && grant.Kind == GrantFreeze:
		if grant.Seconds/day > priceFreezeDaysMax {
			return "", ErrPriceItemInvalid
		}
	case itemType == models.ItemTypeFeatCode && grant.Kind == GrantFeat:
	default:
		return "", ErrPriceItemInvalid
	}
	return itemCode, nil
}

// normalizePriceChannels keeps each sale entry once, in PriceChannels order. No entry at all is
// allowed: the row is then not on sale anywhere. Ads and seat packs are sold only on owner-made
// orders: neither has a buyer the store could know.
func normalizePriceChannels(itemType string, channels []string) (string, error) {
	consoleOnly := itemType == models.ItemTypeBizAd || itemType == models.ItemTypeSeatPack
	if consoleOnly && slices.ContainsFunc(channels, func(channel string) bool { return channel != models.PurchaseChannelDirect }) {
		return "", ErrPriceChannelInvalid
	}
	kept := []string{}
	for _, channel := range models.PriceChannels {
		if slices.Contains(channels, channel) {
			kept = append(kept, channel)
		}
	}
	for _, channel := range channels {
		if !slices.Contains(models.PriceChannels, channel) {
			return "", ErrPriceChannelInvalid
		}
	}
	return strings.Join(kept, ","), nil
}
