package services

import (
	"errors"
	"regexp"
	"strings"

	"hexlm/database/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Bounds of the product line list. The main line counts toward the eight lines shown in the admin console.
const (
	editionMaxCount     = 7
	editionMaxFeatures  = 20
	editionNameMaxLen   = 20
	editionBonusMax     = 1000
	editionRateMinPct   = 50
	editionTrialDaysMax = 30
	editionLevelMax     = levelCountMax
)

var (
	editionCodePattern    = regexp.MustCompile(`^[a-z][a-z0-9-]{1,31}$`)
	editionFeaturePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
)

// EditionView is one edition as the admin console reads and writes it; list order is the rank.
type EditionView struct {
	EditionID     string   `json:"edition_id"`
	Code          string   `json:"code"`
	Name          string   `json:"name"`
	Kind          string   `json:"kind"`
	DeviceBonus   int      `json:"device_bonus"`
	SessionBonus  int      `json:"session_bonus"`
	RebindBonus   int      `json:"rebind_bonus"`
	FeatCodes     []string `json:"feat_codes"`
	DiscountLevel int      `json:"discount_level"`
	DiscountRate  int      `json:"discount_rate"`
	UpgradeLevel  int      `json:"upgrade_level"`
	UpgradeRate   int      `json:"upgrade_rate"`
	TrialLevel    int      `json:"trial_level"`
	TrialDays     int      `json:"trial_days"`
	BetaMinLevel  int      `json:"beta_min_level"`
}

// EditionSet is the main line's own feature codes plus the ranked editions above it, lowest first.
type EditionSet struct {
	BaseFeatCodes []string      `json:"base_feat_codes"`
	Editions      []EditionView `json:"editions"`
}

// GetEditions returns the product lines of one app; a line without rows has only the main line.
func (s *LinePolicyService) GetEditions(appID string) (EditionSet, error) {
	set := EditionSet{BaseFeatCodes: []string{}, Editions: []EditionView{}}

	var base models.EditionBase
	err := s.db.Where("app_id = ?", appID).First(&base).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return set, err
	}
	set.BaseFeatCodes = splitFeatCodes(base.FeatCodes)

	var rows []models.Edition
	if err := s.db.Where("app_id = ?", appID).Order("edition_rank ASC").Find(&rows).Error; err != nil {
		return set, err
	}
	for _, row := range rows {
		set.Editions = append(set.Editions, EditionView{
			EditionID: row.EditionID, Code: row.Code, Name: row.Name, Kind: row.Kind,
			DeviceBonus: row.DeviceBonus, SessionBonus: row.SessionBonus, RebindBonus: row.RebindBonus,
			FeatCodes:     splitFeatCodes(row.FeatCodes),
			DiscountLevel: row.DiscountLevel, DiscountRate: row.DiscountRate,
			UpgradeLevel: row.UpgradeLevel, UpgradeRate: row.UpgradeRate,
			TrialLevel: row.TrialLevel, TrialDays: row.TrialDays, BetaMinLevel: row.BetaMinLevel,
		})
	}
	return set, nil
}

// SaveEditions validates and replaces the whole product line list of one app in one transaction.
// Editions sent with a known edition_id keep it; new ones get a fresh id; editions left out are removed.
func (s *LinePolicyService) SaveEditions(appID, userID string, set EditionSet) (EditionSet, error) {
	if err := validateEditionSet(set); err != nil {
		return EditionSet{}, err
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var existing []string
		if err := tx.Model(&models.Edition{}).Where("app_id = ?", appID).Pluck("edition_id", &existing).Error; err != nil {
			return err
		}
		known := make(map[string]bool, len(existing))
		for _, id := range existing {
			known[id] = true
		}

		base := models.EditionBase{AppID: appID, FeatCodes: strings.Join(set.BaseFeatCodes, ","), UpdatedBy: userID}
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "app_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"updated_at", "feat_codes", "updated_by"}),
		}).Create(&base).Error; err != nil {
			return err
		}

		// Delete and re-insert, so reordering never collides with the unique rank index.
		if err := tx.Where("app_id = ?", appID).Delete(&models.Edition{}).Error; err != nil {
			return err
		}
		for index, view := range set.Editions {
			id := view.EditionID
			if !known[id] {
				id = uuid.NewString()
			}
			row := models.Edition{
				EditionID: id, AppID: appID, Rank: index + 1,
				Code: view.Code, Name: strings.TrimSpace(view.Name), Kind: view.Kind,
				DeviceBonus: view.DeviceBonus, SessionBonus: view.SessionBonus, RebindBonus: view.RebindBonus,
				FeatCodes:     strings.Join(view.FeatCodes, ","),
				DiscountLevel: view.DiscountLevel, DiscountRate: view.DiscountRate,
				UpgradeLevel: view.UpgradeLevel, UpgradeRate: view.UpgradeRate,
				TrialLevel: view.TrialLevel, TrialDays: view.TrialDays, BetaMinLevel: view.BetaMinLevel,
			}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return EditionSet{}, err
	}
	InvalidateLineRightsCache(appID)
	return s.GetEditions(appID)
}

func validateEditionSet(set EditionSet) error {
	if len(set.Editions) > editionMaxCount {
		return linePolicyInvalid("除主线外最多 7 条线路")
	}
	if err := validateFeatCodes(set.BaseFeatCodes, "主线"); err != nil {
		return err
	}
	codes := make(map[string]bool, len(set.Editions))
	for _, view := range set.Editions {
		label := "线路「" + view.Code + "」"
		if !editionCodePattern.MatchString(view.Code) || view.Code == "main" {
			return linePolicyInvalid("线路标识须以小写字母开头，2 到 32 位，且不能是 main")
		}
		if codes[view.Code] {
			return linePolicyInvalid("线路标识重复：" + view.Code)
		}
		codes[view.Code] = true
		name := strings.TrimSpace(view.Name)
		if name == "" || len([]rune(name)) > editionNameMaxLen {
			return linePolicyInvalid(label + "的名称须为 1 到 20 字")
		}
		if view.Kind != models.EditionKindSale && view.Kind != models.EditionKindBeta {
			return linePolicyInvalid(label + "的类型只能是售卖或内测")
		}
		for _, bonus := range []int{view.DeviceBonus, view.SessionBonus, view.RebindBonus} {
			if bonus < 0 || bonus > editionBonusMax {
				return linePolicyInvalid(label + "的加成须为 0 到 1000 之间的整数")
			}
		}
		if err := validateFeatCodes(view.FeatCodes, label); err != nil {
			return err
		}
		for _, level := range []int{view.DiscountLevel, view.UpgradeLevel, view.TrialLevel, view.BetaMinLevel} {
			if level != 0 && (level < 2 || level > editionLevelMax) {
				return linePolicyInvalid(label + "的等级须为不启用或 V2 到 V10")
			}
		}
		for _, rate := range []int{view.DiscountRate, view.UpgradeRate} {
			if rate < editionRateMinPct || rate > 100 {
				return linePolicyInvalid(label + "的折扣须在 50% 到 100% 之间")
			}
		}
		if view.TrialDays < 1 || view.TrialDays > editionTrialDaysMax {
			return linePolicyInvalid(label + "的试用天数须为 1 到 30 天")
		}
	}
	return nil
}

func validateFeatCodes(codes []string, label string) error {
	if len(codes) > editionMaxFeatures {
		return linePolicyInvalid(label + "最多 20 个功能标识")
	}
	seen := make(map[string]bool, len(codes))
	for _, code := range codes {
		if !editionFeaturePattern.MatchString(code) {
			return linePolicyInvalid(label + "的功能标识须以小写字母开头，最多 32 位")
		}
		if seen[code] {
			return linePolicyInvalid(label + "的功能标识重复：" + code)
		}
		seen[code] = true
	}
	return nil
}

func splitFeatCodes(raw string) []string {
	codes := []string{}
	for code := range strings.SplitSeq(raw, ",") {
		if code != "" {
			codes = append(codes, code)
		}
	}
	return codes
}
