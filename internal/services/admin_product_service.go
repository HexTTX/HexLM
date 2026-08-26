/******************************************************************************
 *  File: internal/services/admin_product_service.go
 *  Description: Business service for admin / service, providing ProductCardContract and related types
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
	"crypto/sha256"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"gorm.io/gorm"
)

var (
	ErrPermanentEntitlementRequiresTimeProduct         = errors.New("永久权益仅支持时长卡")
	ErrUnlimitedPointsEntitlementRequiresPointsProduct = errors.New("无限点数权益仅支持点数卡")
	ErrEntitlementKindsConflict                        = errors.New("永久权益和无限点数权益不能同时设置")
	ErrInvalidProductCardContract                      = errors.New("商品卡密契约无效")
	ErrInvalidProductStatus                            = errors.New("商品状态无效")
	ErrProductMutationNotApplied                       = errors.New("商品写入未应用")
)

const adminProductProductIDScope = "product_id = ?"

// ProductCardContract describes the complete card snapshot produced by a product.
type ProductCardContract struct {
	ProductType       string
	CardUsageType     string
	TimeValue         int
	PointsValue       int
	IsPermanent       bool
	IsUnlimitedPoints bool
	UnbindQuota       int
}

// ProductCardContractFromProduct returns the immutable card fields carried by a product.
func ProductCardContractFromProduct(product *models.Product) ProductCardContract {
	return ProductCardContract{
		ProductType:       product.Type,
		CardUsageType:     product.CardUsageType,
		TimeValue:         product.TimeValue,
		PointsValue:       product.PointsValue,
		IsPermanent:       product.IsPermanent,
		IsUnlimitedPoints: product.IsUnlimitedPoints,
		UnbindQuota:       product.UnbindQuota,
	}
}

// ProductCardContractFromSupplyOrder returns the frozen card fields carried by a supply order.
func ProductCardContractFromSupplyOrder(order *models.SupplyOrder) ProductCardContract {
	return ProductCardContract{
		ProductType:       order.ProductType,
		CardUsageType:     order.CardUsageType,
		TimeValue:         order.TimeValue,
		PointsValue:       order.PointsValue,
		IsPermanent:       order.IsPermanent,
		IsUnlimitedPoints: order.IsUnlimitedPoints,
		UnbindQuota:       order.UnbindQuota,
	}
}

// ProductCardContractFromOrder returns the frozen card fields carried by a sales order.
func ProductCardContractFromOrder(order *models.Order) ProductCardContract {
	return ProductCardContract{
		ProductType:       order.ProductType,
		CardUsageType:     order.CardUsageType,
		TimeValue:         order.TimeValue,
		PointsValue:       order.PointsValue,
		IsPermanent:       order.IsPermanent,
		IsUnlimitedPoints: order.IsUnlimitedPoints,
		UnbindQuota:       order.UnbindQuota,
	}
}

// AdminProductFilters 管理后台商品列表筛选条件。
type AdminProductFilters struct {
	AppID   string
	Status  string
	Type    string
	Keyword string
}

// AdminProductListResult 管理后台商品列表结果。
type AdminProductListResult struct {
	Total int64
	Items []models.Product
}

// AdminProductStats 管理后台商品统计。
type AdminProductStats struct {
	Total    int64
	Active   int64
	Inactive int64
	Soldout  int64
}

// AdminProductCreateInput 管理后台创建商品参数。
type AdminProductCreateInput struct {
	AppID               string
	Name                string
	Description         string
	Type                string
	Price               float64
	OriginalPrice       float64
	TimeValue           int
	PointsValue         int
	IsPermanent         bool
	IsUnlimitedPoints   bool
	CardUsageType       string
	UnbindQuota         int
	Stock               int
	Status              string
	SortOrder           int
	MaxQuantityPerOrder int
}

// AdminProductUpdateInput 管理后台更新商品参数。
type AdminProductUpdateInput struct {
	Name                *string
	Description         *string
	Type                *string
	Price               *float64
	OriginalPrice       *float64
	TimeValue           *int
	PointsValue         *int
	IsPermanent         *bool
	IsUnlimitedPoints   *bool
	CardUsageType       *string
	UnbindQuota         *int
	Stock               *int
	Status              *string
	SortOrder           *int
	MaxQuantityPerOrder *int
}

// AdminProductService 管理后台商品查询 / 写入服务。
type AdminProductService struct {
	db *gorm.DB
}

type adminProductListCacheEntry struct {
	Generation string                  `json:"generation"`
	Result     *AdminProductListResult `json:"result"`
}

// NewAdminProductService 创建管理后台商品服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewAdminProductService(db ...*gorm.DB) *AdminProductService {
	selectedDB := selectServiceDB(db...)
	return &AdminProductService{db: selectedDB}
}

// ListProductsWithCache 查询商品列表，并保留旧商品列表缓存行为。
func (s *AdminProductService) ListProductsWithCache(userID string, filters AdminProductFilters, page, pageSize int) (*AdminProductListResult, error) {
	filters = normalizeAdminProductFilters(filters)
	page, pageSize = normalizeAdminProductPagination(page, pageSize)
	appIDs, err := s.adminProductAppIDs(userID, filters.AppID)
	if err != nil {
		return nil, err
	}
	if len(appIDs) == 0 {
		return &AdminProductListResult{Items: []models.Product{}}, nil
	}
	cacheKey := productScopeCacheKey(userID, appIDs, filters, page, pageSize)
	generation := productListCacheGeneration(appIDs)

	var cachedEntry adminProductListCacheEntry
	if err := core.CacheGet(cacheKey, &cachedEntry); err == nil && cachedEntry.Result != nil && cachedEntry.Generation == generation {
		if cachedEntry.Result.Items == nil {
			cachedEntry.Result.Items = []models.Product{}
		}
		return cachedEntry.Result, nil
	}

	result, err := s.listProductsByAppIDs(appIDs, filters, page, pageSize)
	if err != nil {
		return nil, err
	}

	// Only publish a result when the generation remained unchanged throughout
	// the read. A mutation that races after this check can still leave an old
	// entry briefly, but its generation tag makes subsequent reads reject it.
	if productListCacheGeneration(appIDs) == generation {
		_ = core.CacheSet(cacheKey, adminProductListCacheEntry{
			Generation: generation,
			Result:     result,
		}, 3*time.Minute)
	}
	return result, nil
}

// ListProducts 查询管理后台可见商品列表。
func (s *AdminProductService) ListProducts(userID string, filters AdminProductFilters, page, pageSize int) (*AdminProductListResult, error) {
	filters = normalizeAdminProductFilters(filters)
	page, pageSize = normalizeAdminProductPagination(page, pageSize)
	appIDs, err := s.adminProductAppIDs(userID, filters.AppID)
	if err != nil {
		return nil, err
	}
	if len(appIDs) == 0 {
		return &AdminProductListResult{Items: []models.Product{}}, nil
	}

	return s.listProductsByAppIDs(appIDs, filters, page, pageSize)
}

func (s *AdminProductService) listProductsByAppIDs(appIDs []string, filters AdminProductFilters, page, pageSize int) (*AdminProductListResult, error) {
	query := s.applyProductFilters(s.db.Model(&models.Product{}).Where("app_id IN ?", appIDs), filters)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	var products []models.Product
	if err := query.Order("sort_order ASC, created_at DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&products).Error; err != nil {
		return nil, err
	}

	return &AdminProductListResult{Total: total, Items: products}, nil
}

// GetProductStats 统计管理后台可见商品状态。
func (s *AdminProductService) GetProductStats(userID, appID string) (AdminProductStats, error) {
	appIDs, err := s.adminProductAppIDs(userID, appID)
	if err != nil {
		return AdminProductStats{}, err
	}
	if len(appIDs) == 0 {
		return AdminProductStats{}, nil
	}

	var stats AdminProductStats
	if err := s.db.Model(&models.Product{}).Where("app_id IN ?", appIDs).Count(&stats.Total).Error; err != nil {
		return AdminProductStats{}, err
	}
	if err := s.db.Model(&models.Product{}).Where("app_id IN ? AND status = ?", appIDs, models.ProductStatusActive).Count(&stats.Active).Error; err != nil {
		return AdminProductStats{}, err
	}
	if err := s.db.Model(&models.Product{}).Where("app_id IN ? AND status = ?", appIDs, models.ProductStatusInactive).Count(&stats.Inactive).Error; err != nil {
		return AdminProductStats{}, err
	}
	if err := s.db.Model(&models.Product{}).Where("app_id IN ? AND status = ?", appIDs, models.ProductStatusSoldout).Count(&stats.Soldout).Error; err != nil {
		return AdminProductStats{}, err
	}

	return stats, nil
}

// GetProductByID 按商品 ID 查询商品。
func (s *AdminProductService) GetProductByID(productID string) (*models.Product, error) {
	var product models.Product
	if err := s.db.Where(adminProductProductIDScope, productID).First(&product).Error; err != nil {
		return nil, err
	}
	return &product, nil
}

// CreateProduct 创建商品。
func (s *AdminProductService) CreateProduct(input AdminProductCreateInput) (*models.Product, error) {
	contract, err := PrepareProductCardContract(ProductCardContract{
		ProductType:       input.Type,
		CardUsageType:     input.CardUsageType,
		TimeValue:         input.TimeValue,
		PointsValue:       input.PointsValue,
		IsPermanent:       input.IsPermanent,
		IsUnlimitedPoints: input.IsUnlimitedPoints,
		UnbindQuota:       input.UnbindQuota,
	})
	if err != nil {
		return nil, err
	}

	status := input.Status
	if status == "" {
		status = models.ProductStatusActive
	}
	if !isValidProductStatus(status) {
		return nil, ErrInvalidProductStatus
	}
	stock := input.Stock
	if stock == 0 {
		stock = -1
	}

	product := &models.Product{
		AppID:               input.AppID,
		Name:                input.Name,
		Description:         input.Description,
		Type:                input.Type,
		Price:               input.Price,
		OriginalPrice:       input.OriginalPrice,
		TimeValue:           contract.TimeValue,
		PointsValue:         contract.PointsValue,
		IsPermanent:         contract.IsPermanent,
		IsUnlimitedPoints:   contract.IsUnlimitedPoints,
		CardUsageType:       contract.CardUsageType,
		UnbindQuota:         contract.UnbindQuota,
		Stock:               stock,
		Status:              status,
		SortOrder:           input.SortOrder,
		MaxQuantityPerOrder: maxQuantityPerOrder(input.MaxQuantityPerOrder),
	}

	result := s.db.Create(product)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected > 0 {
		s.ClearProductListCache(input.AppID)
	}
	return product, nil
}

// UpdateProduct 更新商品字段。
func (s *AdminProductService) UpdateProduct(product *models.Product, input AdminProductUpdateInput) (*models.Product, error) {
	if input.Status != nil && !isValidProductStatus(*input.Status) {
		return nil, ErrInvalidProductStatus
	}
	requested := productCardContractForUpdate(product, input)
	contract, err := PrepareProductCardContract(requested)
	if err != nil {
		return nil, err
	}
	normalizeAdminProductUpdateInput(product, &input, requested, contract)

	updates := buildAdminProductUpdates(input)
	if len(updates) > 0 {
		result := s.db.Model(product).Updates(updates)
		if result.Error != nil {
			return nil, result.Error
		}
		if result.RowsAffected == 0 {
			if err := s.reloadProductAfterNoRows(product); err != nil {
				return nil, err
			}
			return product, nil
		}
		s.ClearProductListCache(product.AppID)
	}
	if err := s.reloadProduct(product); err != nil {
		return nil, err
	}
	return product, nil
}

func (s *AdminProductService) reloadProduct(product *models.Product) error {
	return s.db.Where(adminProductProductIDScope, product.ProductID).First(product).Error
}

func (s *AdminProductService) reloadProductAfterNoRows(product *models.Product) error {
	err := s.reloadProduct(product)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrProductMutationNotApplied
	}
	return err
}

func productCardContractForUpdate(product *models.Product, input AdminProductUpdateInput) ProductCardContract {
	return ProductCardContract{
		ProductType:       adminProductStringValue(input.Type, product.Type),
		CardUsageType:     adminProductStringValue(input.CardUsageType, product.CardUsageType),
		TimeValue:         adminProductIntValue(input.TimeValue, product.TimeValue),
		PointsValue:       adminProductIntValue(input.PointsValue, product.PointsValue),
		IsPermanent:       adminProductBoolValue(input.IsPermanent, product.IsPermanent),
		IsUnlimitedPoints: adminProductBoolValue(input.IsUnlimitedPoints, product.IsUnlimitedPoints),
		UnbindQuota:       adminProductIntValue(input.UnbindQuota, product.UnbindQuota),
	}
}

func adminProductStringValue(update *string, current string) string {
	if update != nil {
		return *update
	}
	return current
}

func adminProductIntValue(update *int, current int) int {
	if update != nil {
		return *update
	}
	return current
}

func adminProductBoolValue(update *bool, current bool) bool {
	if update != nil {
		return *update
	}
	return current
}

func normalizeAdminProductUpdateInput(product *models.Product, input *AdminProductUpdateInput, requested, contract ProductCardContract) {
	if contract.TimeValue != requested.TimeValue {
		input.TimeValue = &contract.TimeValue
	}
	if contract.PointsValue != requested.PointsValue {
		input.PointsValue = &contract.PointsValue
	}
	if input.CardUsageType == nil && product.CardUsageType == "" {
		input.CardUsageType = &contract.CardUsageType
	}
}

// DeleteProduct 删除商品。
func (s *AdminProductService) DeleteProduct(product *models.Product) error {
	result := s.db.Delete(product)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrProductMutationNotApplied
	}
	s.ClearProductListCache(product.AppID)
	return nil
}

// UpdateProductStatus 更新商品状态。
func (s *AdminProductService) UpdateProductStatus(product *models.Product, status string) error {
	if !isValidProductStatus(status) {
		return ErrInvalidProductStatus
	}
	result := s.db.Model(product).Update("status", status)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		var current models.Product
		if err := s.db.Where(adminProductProductIDScope, product.ProductID).First(&current).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrProductMutationNotApplied
			}
			return err
		}
	}
	product.Status = status
	if result.RowsAffected > 0 {
		s.ClearProductListCache(product.AppID)
	}
	return nil
}

func isValidProductStatus(status string) bool {
	switch status {
	case models.ProductStatusActive, models.ProductStatusInactive, models.ProductStatusSoldout:
		return true
	default:
		return false
	}
}

// ClearProductListCache 清除指定应用商品列表缓存。
func (s *AdminProductService) ClearProductListCache(appID string) {
	_ = core.CacheDeleteByPattern(fmt.Sprintf("products:%s:*", appID))
	invalidateScopedProductListCache()
	if generation, err := kit.GenerateShopGenerationID(); err == nil {
		_ = core.CacheSet(productListCacheGenerationKey(appID), generation, 24*time.Hour)
	}
}

func invalidateScopedProductListCache() {
	_ = core.CacheDeleteByPattern("products:scope:*")
}

func productListCacheGenerationKey(appID string) string {
	return "products:generation:" + appID
}

func productListCacheGeneration(appIDs []string) string {
	canonical := append([]string(nil), appIDs...)
	sort.Strings(canonical)
	parts := make([]string, 0, len(canonical))
	for _, appID := range canonical {
		generation := ""
		_ = core.CacheGet(productListCacheGenerationKey(appID), &generation)
		parts = append(parts, appID+"="+generation)
	}
	return strings.Join(parts, "|")
}

func (s *AdminProductService) adminProductAppIDs(userID, appID string) ([]string, error) {
	var appIDs []string
	if err := s.db.Model(&models.App{}).Where("user_id = ?", userID).Pluck("app_id", &appIDs).Error; err != nil {
		return nil, err
	}
	if appID == "" {
		return appIDs, nil
	}
	for _, ownedAppID := range appIDs {
		if ownedAppID == appID {
			return []string{appID}, nil
		}
	}
	return []string{}, nil
}

func (s *AdminProductService) applyProductFilters(query *gorm.DB, filters AdminProductFilters) *gorm.DB {
	if filters.Status != "" && filters.Status != "all" {
		query = query.Where("status = ?", filters.Status)
	}
	if filters.Type != "" && filters.Type != "all" {
		query = query.Where("type = ?", filters.Type)
	}
	if filters.Keyword != "" {
		query = query.Where("name LIKE ?", "%"+filters.Keyword+"%")
	}
	return query
}

func normalizeAdminProductFilters(filters AdminProductFilters) AdminProductFilters {
	if filters.Keyword != "" {
		filters.Keyword = kit.SanitizeSearchKeyword(filters.Keyword)
	}
	return filters
}

func normalizeAdminProductPagination(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	return page, pageSize
}

func productScopeCacheKey(userID string, appIDs []string, filters AdminProductFilters, page, pageSize int) string {
	canonicalScope := append([]string(nil), appIDs...)
	sort.Strings(canonicalScope)
	digest := sha256.Sum256([]byte(fmt.Sprintf("%q:%q", userID, canonicalScope)))
	return fmt.Sprintf("products:scope:%x:%s:%s:%s:%s:%d:%d", digest, filters.AppID, filters.Status, filters.Type, filters.Keyword, page, pageSize)
}

func buildAdminProductUpdates(input AdminProductUpdateInput) map[string]interface{} {
	updates := make(map[string]interface{})
	if input.Name != nil {
		updates["name"] = *input.Name
	}
	if input.Description != nil {
		updates["description"] = *input.Description
	}
	if input.Type != nil {
		updates["type"] = *input.Type
	}
	if input.Price != nil {
		updates["price"] = *input.Price
	}
	if input.OriginalPrice != nil {
		updates["original_price"] = *input.OriginalPrice
	}
	if input.TimeValue != nil {
		updates["time_value"] = *input.TimeValue
	}
	if input.PointsValue != nil {
		updates["points_value"] = *input.PointsValue
	}
	if input.IsPermanent != nil {
		updates["is_permanent"] = *input.IsPermanent
	}
	if input.IsUnlimitedPoints != nil {
		updates["is_unlimited_points"] = *input.IsUnlimitedPoints
	}
	if input.CardUsageType != nil {
		updates["card_usage_type"] = *input.CardUsageType
	}
	if input.UnbindQuota != nil {
		updates["unbind_quota"] = *input.UnbindQuota
	}
	if input.Stock != nil {
		updates["stock"] = *input.Stock
	}
	if input.Status != nil {
		updates["status"] = *input.Status
	}
	if input.SortOrder != nil {
		updates["sort_order"] = *input.SortOrder
	}
	if input.MaxQuantityPerOrder != nil {
		updates["max_quantity_per_order"] = maxQuantityPerOrder(*input.MaxQuantityPerOrder)
	}
	return updates
}

func maxQuantityPerOrder(value int) int {
	if value < 1 {
		return 1
	}
	return value
}

// NormalizeProductEntitlements validates mutually exclusive product entitlements
// and keeps their zero-value representation explicit.
func NormalizeProductEntitlements(entitlementType string, isPermanent, isUnlimitedPoints bool, timeValue, pointsValue int) (int, int, error) {
	if isPermanent && isUnlimitedPoints {
		return 0, 0, ErrEntitlementKindsConflict
	}
	if isPermanent {
		if entitlementType != models.ProductTypeTime && entitlementType != models.ProductTypeCombo {
			return 0, 0, ErrPermanentEntitlementRequiresTimeProduct
		}
		timeValue = 0
	}
	if isUnlimitedPoints {
		if entitlementType != models.ProductTypePoints && entitlementType != models.ProductTypeCombo {
			return 0, 0, ErrUnlimitedPointsEntitlementRequiresPointsProduct
		}
		pointsValue = 0
	}
	return timeValue, pointsValue, nil
}

// PrepareProductCardContract applies the legacy zero-value normalization used by
// product forms and then validates the complete product-to-card contract.
func PrepareProductCardContract(contract ProductCardContract) (ProductCardContract, error) {
	if contract.CardUsageType == "" {
		contract.CardUsageType = models.CardUsageLogin
	}
	if contract.IsPermanent && contract.IsUnlimitedPoints {
		return ProductCardContract{}, ErrEntitlementKindsConflict
	}
	if contract.IsPermanent {
		if contract.ProductType != models.ProductTypeTime && contract.ProductType != models.ProductTypeCombo {
			return ProductCardContract{}, ErrPermanentEntitlementRequiresTimeProduct
		}
		contract.TimeValue = 0
	}
	if contract.IsUnlimitedPoints {
		if contract.ProductType != models.ProductTypePoints && contract.ProductType != models.ProductTypeCombo {
			return ProductCardContract{}, ErrUnlimitedPointsEntitlementRequiresPointsProduct
		}
		contract.PointsValue = 0
	}
	if err := ValidateProductCardContract(contract); err != nil {
		return ProductCardContract{}, err
	}
	return contract, nil
}

// ValidateProductCardContract rejects ambiguous product snapshots without
// changing the legacy Card.Type entitlement normalizer.
func ValidateProductCardContract(contract ProductCardContract) error {
	if contract.TimeValue < 0 || contract.PointsValue < 0 || contract.UnbindQuota < 0 {
		return fmt.Errorf("%w: 权益值不能为负数", ErrInvalidProductCardContract)
	}
	if contract.IsPermanent && contract.IsUnlimitedPoints {
		return ErrEntitlementKindsConflict
	}
	if contract.CardUsageType != models.CardUsageLogin && contract.CardUsageType != models.CardUsageRecharge && contract.CardUsageType != models.CardUsageUnbind {
		return fmt.Errorf("%w: 未知卡用途", ErrInvalidProductCardContract)
	}

	switch contract.ProductType {
	case models.ProductTypeTime:
		return validateTimeProductCardContract(contract)
	case models.ProductTypePoints:
		return validatePointsProductCardContract(contract)
	case models.ProductTypeCombo:
		return validateComboProductCardContract(contract)
	case models.ProductTypeUnbind:
		return validateUnbindProductCardContract(contract)
	default:
		return fmt.Errorf("%w: 未知商品类型", ErrInvalidProductCardContract)
	}
}

func validateTimeProductCardContract(contract ProductCardContract) error {
	if contract.CardUsageType == models.CardUsageUnbind || contract.UnbindQuota != 0 || contract.PointsValue != 0 || contract.IsUnlimitedPoints {
		return fmt.Errorf("%w: 时长商品契约不匹配", ErrInvalidProductCardContract)
	}
	if contract.IsPermanent {
		if contract.TimeValue != 0 {
			return fmt.Errorf("%w: 永久权益不能同时携带时长", ErrInvalidProductCardContract)
		}
		return nil
	}
	if contract.TimeValue <= 0 {
		return fmt.Errorf("%w: 时长商品需要正数时长", ErrInvalidProductCardContract)
	}
	return nil
}

func validatePointsProductCardContract(contract ProductCardContract) error {
	if contract.CardUsageType == models.CardUsageUnbind || contract.UnbindQuota != 0 || contract.TimeValue != 0 || contract.IsPermanent {
		return fmt.Errorf("%w: 点数商品契约不匹配", ErrInvalidProductCardContract)
	}
	if contract.IsUnlimitedPoints {
		if contract.PointsValue != 0 {
			return fmt.Errorf("%w: 无限点数不能同时携带有限点数", ErrInvalidProductCardContract)
		}
		return nil
	}
	if contract.PointsValue <= 0 {
		return fmt.Errorf("%w: 点数商品需要正数点数", ErrInvalidProductCardContract)
	}
	return nil
}

func validateComboProductCardContract(contract ProductCardContract) error {
	if contract.CardUsageType == models.CardUsageUnbind || contract.UnbindQuota != 0 {
		return fmt.Errorf("%w: 套餐商品不能作为换绑卡", ErrInvalidProductCardContract)
	}
	if contract.IsPermanent && contract.TimeValue != 0 {
		return fmt.Errorf("%w: 永久权益不能同时携带时长", ErrInvalidProductCardContract)
	}
	if contract.IsUnlimitedPoints && contract.PointsValue != 0 {
		return fmt.Errorf("%w: 无限点数不能同时携带有限点数", ErrInvalidProductCardContract)
	}
	if contract.TimeValue == 0 && contract.PointsValue == 0 && !contract.IsPermanent && !contract.IsUnlimitedPoints {
		return fmt.Errorf("%w: 套餐商品至少需要一种权益", ErrInvalidProductCardContract)
	}
	return nil
}

func validateUnbindProductCardContract(contract ProductCardContract) error {
	if contract.CardUsageType != models.CardUsageUnbind || contract.UnbindQuota <= 0 || contract.TimeValue != 0 || contract.PointsValue != 0 || contract.IsPermanent || contract.IsUnlimitedPoints {
		return fmt.Errorf("%w: 换绑商品只能携带正数换绑次数", ErrInvalidProductCardContract)
	}
	return nil
}
