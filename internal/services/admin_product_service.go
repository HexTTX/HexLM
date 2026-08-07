package services

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"sort"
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
)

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
	AppID             string
	Name              string
	Description       string
	Type              string
	Price             float64
	OriginalPrice     float64
	TimeValue         int
	PointsValue       int
	IsPermanent       bool
	IsUnlimitedPoints bool
	Stock             int
	Status            string
	SortOrder         int
	LimitPerUser      int
}

// AdminProductUpdateInput 管理后台更新商品参数。
type AdminProductUpdateInput struct {
	Name              *string
	Description       *string
	Type              *string
	Price             *float64
	OriginalPrice     *float64
	TimeValue         *int
	PointsValue       *int
	IsPermanent       *bool
	IsUnlimitedPoints *bool
	Stock             *int
	Status            *string
	SortOrder         *int
	LimitPerUser      *int
}

// AdminProductService 管理后台商品查询 / 写入服务。
type AdminProductService struct {
	db *gorm.DB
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

	var cachedResponse AdminProductListResult
	if err := core.CacheGet(cacheKey, &cachedResponse); err == nil {
		if cachedResponse.Items == nil {
			cachedResponse.Items = []models.Product{}
		}
		return &cachedResponse, nil
	}

	result, err := s.listProductsByAppIDs(appIDs, filters, page, pageSize)
	if err != nil {
		return nil, err
	}

	_ = core.CacheSet(cacheKey, result, 3*time.Minute)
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
	if err := s.db.Where("product_id = ?", productID).First(&product).Error; err != nil {
		return nil, err
	}
	return &product, nil
}

// CreateProduct 创建商品。
func (s *AdminProductService) CreateProduct(input AdminProductCreateInput) (*models.Product, error) {
	timeValue, pointsValue, err := NormalizeProductEntitlements(input.Type, input.IsPermanent, input.IsUnlimitedPoints, input.TimeValue, input.PointsValue)
	if err != nil {
		return nil, err
	}

	status := input.Status
	if status == "" {
		status = models.ProductStatusActive
	}
	stock := input.Stock
	if stock == 0 {
		stock = -1
	}

	product := &models.Product{
		AppID:             input.AppID,
		Name:              input.Name,
		Description:       input.Description,
		Type:              input.Type,
		Price:             input.Price,
		OriginalPrice:     input.OriginalPrice,
		TimeValue:         timeValue,
		PointsValue:       pointsValue,
		IsPermanent:       input.IsPermanent,
		IsUnlimitedPoints: input.IsUnlimitedPoints,
		Stock:             stock,
		Status:            status,
		SortOrder:         input.SortOrder,
		LimitPerUser:      input.LimitPerUser,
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
	productType := product.Type
	if input.Type != nil {
		productType = *input.Type
	}
	isPermanent := product.IsPermanent
	if input.IsPermanent != nil {
		isPermanent = *input.IsPermanent
	}
	isUnlimitedPoints := product.IsUnlimitedPoints
	if input.IsUnlimitedPoints != nil {
		isUnlimitedPoints = *input.IsUnlimitedPoints
	}
	requestedTimeValue := product.TimeValue
	if input.TimeValue != nil {
		requestedTimeValue = *input.TimeValue
	}
	requestedPointsValue := product.PointsValue
	if input.PointsValue != nil {
		requestedPointsValue = *input.PointsValue
	}
	timeValue, pointsValue, err := NormalizeProductEntitlements(productType, isPermanent, isUnlimitedPoints, requestedTimeValue, requestedPointsValue)
	if err != nil {
		return nil, err
	}
	if isPermanent {
		input.TimeValue = &timeValue
	}
	if isUnlimitedPoints {
		input.PointsValue = &pointsValue
	}

	updates := buildAdminProductUpdates(input)
	changed := false
	if len(updates) > 0 {
		result := s.db.Model(product).Updates(updates)
		if result.Error != nil {
			return nil, result.Error
		}
		changed = result.RowsAffected > 0
	}
	if changed {
		s.ClearProductListCache(product.AppID)
	}
	if err := s.db.Where("product_id = ?", product.ProductID).First(product).Error; err != nil {
		return nil, err
	}
	return product, nil
}

// DeleteProduct 删除商品。
func (s *AdminProductService) DeleteProduct(product *models.Product) error {
	result := s.db.Delete(product)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected > 0 {
		s.ClearProductListCache(product.AppID)
	}
	return nil
}

// UpdateProductStatus 更新商品状态。
func (s *AdminProductService) UpdateProductStatus(product *models.Product, status string) error {
	result := s.db.Model(product).Update("status", status)
	if result.Error != nil {
		return result.Error
	}
	product.Status = status
	if result.RowsAffected > 0 {
		s.ClearProductListCache(product.AppID)
	}
	return nil
}

// ClearProductListCache 清除指定应用商品列表缓存。
func (s *AdminProductService) ClearProductListCache(appID string) {
	_ = core.CacheDeleteByPattern(fmt.Sprintf("products:%s:*", appID))
	invalidateScopedProductListCache()
}

func invalidateScopedProductListCache() {
	_ = core.CacheDeleteByPattern("products:scope:*")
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
	if input.Stock != nil {
		updates["stock"] = *input.Stock
	}
	if input.Status != nil {
		updates["status"] = *input.Status
	}
	if input.SortOrder != nil {
		updates["sort_order"] = *input.SortOrder
	}
	if input.LimitPerUser != nil {
		updates["limit_per_user"] = *input.LimitPerUser
	}
	return updates
}

// NormalizePermanentTimeEntitlement validates permanent time entitlement input
// and makes its minute value explicit rather than encoding it as a duration.
func NormalizePermanentTimeEntitlement(entitlementType string, isPermanent bool, timeValue int) (int, error) {
	normalizedTime, _, err := NormalizeProductEntitlements(entitlementType, isPermanent, false, timeValue, 0)
	return normalizedTime, err
}

// NormalizeProductEntitlements validates mutually exclusive product entitlements
// and keeps their zero-value representation explicit.
func NormalizeProductEntitlements(entitlementType string, isPermanent, isUnlimitedPoints bool, timeValue, pointsValue int) (int, int, error) {
	if isPermanent && isUnlimitedPoints {
		return 0, 0, ErrEntitlementKindsConflict
	}
	if isPermanent {
		if entitlementType != models.ProductTypeTime {
			return 0, 0, ErrPermanentEntitlementRequiresTimeProduct
		}
		timeValue = 0
	}
	if isUnlimitedPoints {
		if entitlementType != models.ProductTypePoints {
			return 0, 0, ErrUnlimitedPointsEntitlementRequiresPointsProduct
		}
		pointsValue = 0
	}
	return timeValue, pointsValue, nil
}
