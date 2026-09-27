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
)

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
