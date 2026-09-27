/******************************************************************************
 *  File: internal/services/admin_card_service.go
 *  Description: Business service for admin / card / service, providing AdminCardFilters and related types
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package services

import (
	"context"

	"hexlm/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// cardIDInPredicate / cardIDAndStatusInPredicate 是卡密批量操作的公共 SQL 谓词。
const cardIDInPredicate = "card_id IN ?"
const cardIDAndStatusInPredicate = "card_id IN ? AND status IN ?"
const cardStatusPredicate = "cards.status = ?"

// AdminCardFilters 管理后台卡密筛选条件。
type AdminCardFilters struct {
	AppIDs  []string
	Status  string
	Type    string
	Keyword string
	BatchNo string
}

// AdminCardListResult 卡密列表结果。
type AdminCardListResult struct {
	Total int64
	Items []models.Card
}

// AdminCardStats 卡密统计。
type AdminCardStats struct {
	Total   int64
	Unused  int64
	Used    int64
	Expired int64
}

// AdminCardInvalidStatus 无法执行状态操作的卡密状态。
type AdminCardInvalidStatus struct {
	CardID string
	Status string
}

// AgentCardFilters 代理商卡密筛选条件。
type AgentCardFilters struct {
	AppID       string
	Status      string
	Type        string
	Keyword     string
	SupplyOrder string
}

// AgentCardStats 代理商卡密统计。
type AgentCardStats struct {
	Total     int64
	Unused    int64
	Bound     int64
	Recharged int64
	Expired   int64
	Disabled  int64
	ByApp     []AgentCardAppCount
}

// AgentCardAppCount 代理商卡密按应用聚合。
type AgentCardAppCount struct {
	AppID string `json:"app_id"`
	Count int64  `json:"count"`
}

// AdminCardService 管理后台 / 代理商卡密管理 DB 访问。
type AdminCardService struct {
	db *gorm.DB
}

// NewAdminCardService 创建管理后台卡密服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewAdminCardService(db ...*gorm.DB) *AdminCardService {
	selectedDB := selectServiceDB(db...)
	return &AdminCardService{db: selectedDB}
}

// WithContext returns an immutable request-scoped service instance.
func (s *AdminCardService) WithContext(ctx context.Context) *AdminCardService {
	if ctx == nil {
		return s
	}
	scoped := *s
	scoped.db = s.db.WithContext(ctx)
	return &scoped
}

// ListOwnerAppIDs 查询管理员名下应用 ID。
func (s *AdminCardService) ListOwnerAppIDs(userID string) ([]string, error) {
	var appIDs []string
	if err := s.db.Model(&models.App{}).Where(serviceUserIDScope, userID).Pluck("app_id", &appIDs).Error; err != nil {
		return nil, err
	}
	return appIDs, nil
}

// ListCards 查询管理后台卡密列表。
func (s *AdminCardService) ListCards(filters AdminCardFilters, page, pageSize int) (*AdminCardListResult, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	query := s.applyAdminCardFilters(s.db.Model(&models.Card{}), filters, "")

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	var items []models.Card
	if err := query.Order(serviceCreatedAtDescOrder).
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&items).Error; err != nil {
		return nil, err
	}

	return &AdminCardListResult{Total: total, Items: items}, nil
}

// GetCardUsernames 批量读取卡密使用者用户名。
func (s *AdminCardService) GetCardUsernames(cards []models.Card) (map[string]string, error) {
	userIDs := make([]string, 0)
	seen := make(map[string]struct{})
	for _, card := range cards {
		if card.UsedBy == nil || *card.UsedBy == "" {
			continue
		}
		if _, ok := seen[*card.UsedBy]; ok {
			continue
		}
		seen[*card.UsedBy] = struct{}{}
		userIDs = append(userIDs, *card.UsedBy)
	}

	usersMap := make(map[string]string)
	if len(userIDs) == 0 {
		return usersMap, nil
	}

	var users []models.LicenseUser
	if err := s.db.Where(serviceUserIDsScope, userIDs).Find(&users).Error; err != nil {
		return nil, err
	}
	for _, user := range users {
		usersMap[user.UserID] = user.Username
	}
	return usersMap, nil
}

// GetCardStats 获取管理后台卡密统计。
func (s *AdminCardService) GetCardStats(appIDs []string) (*AdminCardStats, error) {
	stats := &AdminCardStats{}
	if len(appIDs) == 0 {
		return stats, nil
	}

	if err := s.db.Model(&models.Card{}).Where("app_id IN ?", appIDs).Count(&stats.Total).Error; err != nil {
		return nil, err
	}
	if err := s.db.Model(&models.Card{}).Where("app_id IN ? AND status = ?", appIDs, models.CardStatusUnused).Count(&stats.Unused).Error; err != nil {
		return nil, err
	}
	if err := s.db.Model(&models.Card{}).Where("app_id IN ? AND status IN ?", appIDs, []string{models.CardStatusBound, models.CardStatusRecharged}).Count(&stats.Used).Error; err != nil {
		return nil, err
	}
	if err := s.db.Model(&models.Card{}).Where("app_id IN ? AND status = ?", appIDs, models.CardStatusExpired).Count(&stats.Expired).Error; err != nil {
		return nil, err
	}
	return stats, nil
}

// CreateCards 批量创建卡密。
func (s *AdminCardService) CreateCards(cards []models.Card) error {
	return createAdminCards(s.db, cards)
}

func createAdminCards(db *gorm.DB, cards []models.Card) error {
	if len(cards) == 0 {
		return nil
	}
	for i := range cards {
		contract, err := PrepareCardEntitlementContract(cardUsageContractFromCard(&cards[i]))
		if err != nil {
			return err
		}
		cards[i].UsageType = contract.UsageType
		if IsModernProductCardType(cards[i].Type) {
			cards[i].TimeValue = contract.TimeValue
			cards[i].PointsValue = contract.PointsValue
			cards[i].IsPermanent = contract.IsPermanent
			cards[i].IsUnlimitedPoints = contract.IsUnlimitedPoints
			cards[i].UnbindQuota = contract.UnbindQuota
		}
	}
	return db.CreateInBatches(cards, 100).Error
}

// CreateOperationLog 写入操作日志。
func (s *AdminCardService) CreateOperationLog(log *models.OperationLog) error {
	return s.db.Create(log).Error
}

// ListExportCardCodes 查询导出卡密 code。
func (s *AdminCardService) ListExportCardCodes(appID, batchNo, status string, limit int) ([]string, error) {
	if limit <= 0 {
		limit = 10000
	}

	query := s.db.Model(&models.Card{}).Where(serviceAppIDScope, appID)
	if batchNo != "" {
		query = query.Where("batch_no = ?", batchNo)
	}
	if status != "" && status != "all" {
		query = query.Where(serviceStatusScope, status)
	}

	var cards []models.Card
	if err := query.Order(serviceCreatedAtDescOrder).Limit(limit).Find(&cards).Error; err != nil {
		return nil, err
	}

	codes := make([]string, 0, len(cards))
	for _, card := range cards {
		codes = append(codes, card.Code)
	}
	return codes, nil
}

// GetCardByID 读取卡密。
func (s *AdminCardService) GetCardByID(id string) (*models.Card, error) {
	var card models.Card
	if err := s.db.Where("card_id = ?", id).First(&card).Error; err != nil {
		return nil, err
	}
	return &card, nil
}

// GetCardInApps reads one card only when it belongs to the supplied apps.
func (s *AdminCardService) GetCardInApps(id string, appIDs []string) (*models.Card, error) {
	if len(appIDs) == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	var card models.Card
	if err := s.db.Where("card_id = ? AND app_id IN ?", id, appIDs).First(&card).Error; err != nil {
		return nil, err
	}
	return &card, nil
}

// DeleteCard 删除卡密。
func (s *AdminCardService) DeleteCard(card *models.Card) error {
	if err := s.db.Delete(card).Error; err != nil {
		return err
	}
	invalidateClientQueryCardCache(card.AppID, card.Code)
	return nil
}

// CountOwnedCards 统计指定卡密中属于给定应用集合的数量。
func (s *AdminCardService) CountOwnedCards(cardIDs, appIDs []string) (int64, error) {
	var count int64
	if len(cardIDs) == 0 || len(appIDs) == 0 {
		return 0, nil
	}
	if err := s.db.Model(&models.Card{}).Where("card_id IN ? AND app_id IN ?", cardIDs, appIDs).Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

// DeleteCardsByIDs 批量删除卡密。
func (s *AdminCardService) DeleteCardsByIDs(cardIDs []string) error {
	var cards []models.Card
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where(cardIDInPredicate, cardIDs).Find(&cards).Error; err != nil {
			return err
		}
		return tx.Where(cardIDInPredicate, cardIDs).Delete(&models.Card{}).Error
	}); err != nil {
		return err
	}
	invalidateClientQueryCardCaches(cards)
	return nil
}

// DeleteCardsByBatch 按批次删除卡密。
func (s *AdminCardService) DeleteCardsByBatch(appID, batchNo string) (int64, error) {
	var cards []models.Card
	var deleted int64
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("app_id = ? AND batch_no = ?", appID, batchNo).Find(&cards).Error; err != nil {
			return err
		}
		result := tx.Where("app_id = ? AND batch_no = ?", appID, batchNo).Delete(&models.Card{})
		if result.Error != nil {
			return result.Error
		}
		deleted = result.RowsAffected
		return nil
	}); err != nil {
		return 0, err
	}
	invalidateClientQueryCardCaches(cards)
	return deleted, nil
}

// CardCodeExists 检查卡密 code 是否存在。
func (s *AdminCardService) CardCodeExists(code string) (bool, error) {
	var count int64
	if err := s.db.Model(&models.Card{}).Where("code = ?", code).Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// CreateCard 创建单张卡密。
func (s *AdminCardService) CreateCard(card *models.Card) error {
	contract, err := PrepareCardEntitlementContract(cardUsageContractFromCard(card))
	if err != nil {
		return err
	}
	card.UsageType = contract.UsageType
	if IsModernProductCardType(card.Type) {
		card.TimeValue = contract.TimeValue
		card.PointsValue = contract.PointsValue
		card.IsPermanent = contract.IsPermanent
		card.IsUnlimitedPoints = contract.IsUnlimitedPoints
		card.UnbindQuota = contract.UnbindQuota
	}
	return s.db.Create(card).Error
}

// UpdateCard 更新卡密字段并重新读取。
func (s *AdminCardService) UpdateCard(card *models.Card, updates map[string]interface{}) error {
	if len(updates) == 0 {
		return nil
	}
	next := *card
	applyCardUsageUpdates(&next, updates)
	contract, err := PrepareCardEntitlementContract(cardUsageContractFromCard(&next))
	if err != nil {
		return err
	}
	if next.UsageType == "" {
		updates["usage_type"] = contract.UsageType
	}
	if IsModernProductCardType(next.Type) {
		updates["time_value"] = contract.TimeValue
		updates["points_value"] = contract.PointsValue
		updates["is_permanent"] = contract.IsPermanent
		updates["is_unlimited_points"] = contract.IsUnlimitedPoints
		updates["unbind_quota"] = contract.UnbindQuota
	}
	oldCode := card.Code
	if err := s.db.Model(card).Updates(updates).Error; err != nil {
		return err
	}
	if err := s.db.Where("card_id = ?", card.CardID).First(card).Error; err != nil {
		return err
	}
	invalidateClientQueryCardCache(card.AppID, oldCode)
	invalidateClientQueryCardCache(card.AppID, card.Code)
	return nil
}

func applyCardUsageUpdates(card *models.Card, updates map[string]interface{}) {
	if value, ok := updates["type"].(string); ok {
		card.Type = value
	}
	if value, ok := updates["usage_type"].(string); ok {
		card.UsageType = value
	}
	if value, ok := updates["time_value"].(int); ok {
		card.TimeValue = value
	}
	if value, ok := updates["points_value"].(int); ok {
		card.PointsValue = value
	}
	if value, ok := updates["is_permanent"].(bool); ok {
		card.IsPermanent = value
	}
	if value, ok := updates["is_unlimited_points"].(bool); ok {
		card.IsUnlimitedPoints = value
	}
	if value, ok := updates["unbind_quota"].(int); ok {
		card.UnbindQuota = value
	}
}

// GetCardsByIDs 读取卡密集合。
func (s *AdminCardService) GetCardsByIDs(cardIDs []string) ([]models.Card, error) {
	var cards []models.Card
	if err := s.db.Where(cardIDInPredicate, cardIDs).Find(&cards).Error; err != nil {
		return nil, err
	}
	return cards, nil
}

// ExpireCards 批量设为过期。
func (s *AdminCardService) ExpireCards(cardIDs []string) error {
	cards, err := s.GetCardsByIDs(cardIDs)
	if err != nil {
		return err
	}
	if err := s.db.Model(&models.Card{}).Where(cardIDAndStatusInPredicate, cardIDs, []string{models.CardStatusUnused, models.CardStatusExpired}).Update("status", models.CardStatusExpired).Error; err != nil {
		return err
	}
	invalidateClientQueryCardCaches(cards)
	return nil
}

// DisableCards 批量禁用。
func (s *AdminCardService) DisableCards(cardIDs []string) error {
	cards, err := s.GetCardsByIDs(cardIDs)
	if err != nil {
		return err
	}
	if err := s.db.Model(&models.Card{}).Where(cardIDAndStatusInPredicate, cardIDs, []string{models.CardStatusUnused, models.CardStatusBound, models.CardStatusExpired}).Update("status", models.CardStatusDisabled).Error; err != nil {
		return err
	}
	invalidateClientQueryCardCaches(cards)
	return nil
}

// FindInvalidDisableCards 查询不允许禁用的卡密。
func (s *AdminCardService) FindInvalidDisableCards(cardIDs []string) ([]AdminCardInvalidStatus, error) {
	var invalidCards []AdminCardInvalidStatus
	if err := s.db.Model(&models.Card{}).
		Where(cardIDAndStatusInPredicate, cardIDs, []string{models.CardStatusRecharged}).
		Select("card_id, status").
		Find(&invalidCards).Error; err != nil {
		return nil, err
	}
	return invalidCards, nil
}

// CountUsedCards 统计已被使用的卡密数量。
func (s *AdminCardService) CountUsedCards(cardIDs []string) (int64, error) {
	var count int64
	if err := s.db.Model(&models.Card{}).Where("card_id IN ? AND used_by IS NOT NULL", cardIDs).Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

// FindInvalidEnableCards 查询不允许重新启用的卡密。
func (s *AdminCardService) FindInvalidEnableCards(cardIDs []string) ([]AdminCardInvalidStatus, error) {
	var invalidCards []AdminCardInvalidStatus
	if err := s.db.Model(&models.Card{}).
		Where(cardIDAndStatusInPredicate, cardIDs, []string{models.CardStatusBound, models.CardStatusRecharged, models.CardStatusExpired}).
		Select("card_id, status").
		Find(&invalidCards).Error; err != nil {
		return nil, err
	}
	return invalidCards, nil
}

// ListDisabledCards 查询将被启用的禁用卡密。
func (s *AdminCardService) ListDisabledCards(cardIDs []string) ([]models.Card, error) {
	var cards []models.Card
	if err := s.db.Where("card_id IN ? AND status = ?", cardIDs, models.CardStatusDisabled).Find(&cards).Error; err != nil {
		return nil, err
	}
	return cards, nil
}

// EnableDisabledCards 启用已禁用卡密。
func (s *AdminCardService) EnableDisabledCards(cardIDs []string) error {
	cards, err := s.GetCardsByIDs(cardIDs)
	if err != nil {
		return err
	}
	if err := s.db.Model(&models.Card{}).
		Where("card_id IN ? AND status = ?", cardIDs, models.CardStatusDisabled).
		Update("status", models.CardStatusUnused).Error; err != nil {
		return err
	}
	invalidateClientQueryCardCaches(cards)
	return nil
}

// ListAgentCards 查询代理商卡密列表。
func (s *AdminCardService) ListAgentCards(agentID string, filters AgentCardFilters, page, pageSize int) (*AdminCardListResult, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	query := s.applyAgentCardFilters(s.agentCardBaseQuery(agentID), filters)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	var items []models.Card
	if err := query.Select("cards.*").
		Order("cards.created_at DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&items).Error; err != nil {
		return nil, err
	}

	return &AdminCardListResult{Total: total, Items: items}, nil
}

// GetAgentCardStats 查询代理商卡密统计。
func (s *AdminCardService) GetAgentCardStats(agentID, appID string) (*AgentCardStats, error) {
	if appID == "" {
		return s.getAgentCardStats(agentID, nil)
	}
	return s.getAgentCardStats(agentID, []string{appID})
}

// GetAgentCardStatsForApps aggregates an agent's cards inside an already
// authorized non-empty application set.
func (s *AdminCardService) GetAgentCardStatsForApps(agentID string, appIDs []string) (*AgentCardStats, error) {
	if len(appIDs) == 0 {
		return &AgentCardStats{ByApp: []AgentCardAppCount{}}, nil
	}
	return s.getAgentCardStats(agentID, appIDs)
}

func (s *AdminCardService) getAgentCardStats(agentID string, appIDs []string) (*AgentCardStats, error) {
	stats := &AgentCardStats{}
	base := func() *gorm.DB {
		query := s.agentCardBaseQuery(agentID)
		if appIDs != nil {
			query = query.Where("cards.app_id IN ?", appIDs)
		}
		return query
	}

	if err := base().Count(&stats.Total).Error; err != nil {
		return nil, err
	}
	if err := base().Where(cardStatusPredicate, models.CardStatusUnused).Count(&stats.Unused).Error; err != nil {
		return nil, err
	}
	if err := base().Where(cardStatusPredicate, models.CardStatusBound).Count(&stats.Bound).Error; err != nil {
		return nil, err
	}
	if err := base().Where(cardStatusPredicate, models.CardStatusRecharged).Count(&stats.Recharged).Error; err != nil {
		return nil, err
	}
	if err := base().Where(cardStatusPredicate, models.CardStatusExpired).Count(&stats.Expired).Error; err != nil {
		return nil, err
	}
	if err := base().Where(cardStatusPredicate, models.CardStatusDisabled).Count(&stats.Disabled).Error; err != nil {
		return nil, err
	}

	var appCounts []AgentCardAppCount
	if err := base().
		Select("cards.app_id, COUNT(*) as count").
		Group("cards.app_id").
		Find(&appCounts).Error; err != nil {
		return nil, err
	}
	stats.ByApp = appCounts

	return stats, nil
}

func (s *AdminCardService) applyAdminCardFilters(query *gorm.DB, filters AdminCardFilters, tablePrefix string) *gorm.DB {
	column := func(name string) string {
		if tablePrefix == "" {
			return name
		}
		return tablePrefix + "." + name
	}

	if len(filters.AppIDs) > 0 {
		query = query.Where(column("app_id")+" IN ?", filters.AppIDs)
	}
	if filters.Status != "" && filters.Status != "all" {
		query = query.Where(column("status")+" = ?", filters.Status)
	}
	if filters.Type != "" && filters.Type != "all" {
		query = query.Where(column("type")+" = ?", filters.Type)
	}
	if filters.BatchNo != "" {
		query = query.Where(column("batch_no")+" = ?", filters.BatchNo)
	}
	if filters.Keyword != "" {
		query = query.Where(column("code")+" LIKE ?", "%"+filters.Keyword+"%")
	}
	return query
}

func (s *AdminCardService) applyAgentCardFilters(query *gorm.DB, filters AgentCardFilters) *gorm.DB {
	return s.applyAdminCardFilters(query, AdminCardFilters{
		AppIDs:  nonEmptyAppID(filters.AppID),
		Status:  filters.Status,
		Type:    filters.Type,
		Keyword: filters.Keyword,
		BatchNo: filters.SupplyOrder,
	}, "cards")
}

func (s *AdminCardService) agentCardBaseQuery(agentID string) *gorm.DB {
	return s.db.Model(&models.Card{}).
		Where("EXISTS (SELECT 1 FROM agent_audit_records aar WHERE aar.card_id = cards.card_id AND aar.agent_id = ? AND aar.deleted_at IS NULL)", agentID)
}

func nonEmptyAppID(appID string) []string {
	if appID == "" {
		return nil
	}
	return []string{appID}
}
