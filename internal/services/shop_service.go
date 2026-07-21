package services

import (
	"errors"
	"math"
	"strings"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
)

const createOrderMaxAttempts = 5

var generateOrderNo = models.GenerateOrderNo

var (
	ErrShopProductSoldOut       = errors.New("shop product sold out")
	ErrShopProductPurchaseLimit = errors.New("shop product purchase limit reached")
	ErrShopProductBuyerRequired = errors.New("shop product buyer identity required")
)

// ShopService 管理公开商城 DB 访问。
type ShopService struct {
	db *gorm.DB
}

// NewShopService 创建公开商城服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewShopService(db ...*gorm.DB) *ShopService {
	selectedDB := selectServiceDB(db...)
	return &ShopService{db: selectedDB}
}

// GetApp 获取应用基础信息。
func (s *ShopService) GetApp(appID string) (*models.App, error) {
	var app models.App
	if err := s.db.Where("app_id = ?", appID).First(&app).Error; err != nil {
		return nil, err
	}
	return &app, nil
}

// GetAppByShopKey 获取公开商城入口对应的应用。
func (s *ShopService) GetAppByShopKey(shopKey string) (*models.App, error) {
	if shopKey == "" {
		return nil, gorm.ErrRecordNotFound
	}
	app, _, err := NewShopLinkService(s.db).Resolve(shopKey)
	if err == nil {
		return app, nil
	}
	if err != nil && err != gorm.ErrRecordNotFound {
		return nil, err
	}

	var legacyApp models.App
	if err := s.db.Where("shop_key = ? OR legacy_shop_key = ?", shopKey, shopKey).First(&legacyApp).Error; err != nil {
		return nil, err
	}
	return &legacyApp, nil
}

// ListActiveProducts 获取上架商品列表。
func (s *ShopService) ListActiveProducts(appID string) ([]models.Product, error) {
	var products []models.Product
	if err := s.db.Where("app_id = ? AND status = ?", appID, models.ProductStatusActive).
		Order("sort_order ASC, created_at DESC").
		Find(&products).Error; err != nil {
		return nil, err
	}
	return products, nil
}

// ListActivePromotions 获取当前有效优惠活动。
func (s *ShopService) ListActivePromotions(appID string, now time.Time) ([]models.Promotion, error) {
	var promotions []models.Promotion
	if err := s.db.Where("app_id = ? AND status = ? AND start_at <= ? AND end_at >= ?",
		appID, models.PromotionStatusActive, now, now).
		Order("created_at DESC").
		Find(&promotions).Error; err != nil {
		return nil, err
	}
	return promotions, nil
}

// ListActivePaymentChannels 获取管理员可用支付渠道。
func (s *ShopService) ListActivePaymentChannels(userID string) ([]models.PaymentChannel, error) {
	var channels []models.PaymentChannel
	if err := s.db.Where("user_id = ? AND status = ?", userID, models.PaymentChannelStatusActive).
		Order("sort_order ASC").
		Find(&channels).Error; err != nil {
		return nil, err
	}
	return channels, nil
}

// GetActiveProduct 获取上架商品。
func (s *ShopService) GetActiveProduct(productID, appID string) (*models.Product, error) {
	var product models.Product
	if err := s.db.Where("product_id = ? AND app_id = ? AND status = ?",
		productID, appID, models.ProductStatusActive).First(&product).Error; err != nil {
		return nil, err
	}
	return &product, nil
}

// GetActivePromotion 获取可用优惠活动。
func (s *ShopService) GetActivePromotion(channelID, appID string) (*models.Promotion, error) {
	var promotion models.Promotion
	if err := s.db.Where("channel_id = ? AND app_id = ? AND status = ?",
		channelID, appID, models.PromotionStatusActive).First(&promotion).Error; err != nil {
		return nil, err
	}
	return &promotion, nil
}

// GetActivePaymentChannel 获取可用支付渠道。
func (s *ShopService) GetActivePaymentChannel(channelID, userID string) (*models.PaymentChannel, error) {
	var channel models.PaymentChannel
	if err := s.db.Where("id = ? AND user_id = ? AND status = ?",
		channelID, userID, models.PaymentChannelStatusActive).First(&channel).Error; err != nil {
		return nil, err
	}
	return &channel, nil
}

// CreateOrder 创建商城订单。
func (s *ShopService) CreateOrder(order *models.Order) error {
	if err := createOrderWithRetry(s.db, order); err != nil {
		return err
	}
	NewOrderService(s.db).ClearOrderStatsCache(order.AppID)
	return nil
}

// CreateOrderAndReserveProduct 在同一事务内预占商品库存并创建商城订单。
func (s *ShopService) CreateOrderAndReserveProduct(order *models.Order, product *models.Product) error {
	if product == nil {
		return gorm.ErrRecordNotFound
	}
	quantity := normalizeOrderQuantity(order.Quantity)
	if product.LimitPerUser > 0 {
		order.Username = strings.TrimSpace(order.Username)
		if order.Username == "" {
			return ErrShopProductBuyerRequired
		}
	}
	reservedProduct := *product

	err := s.db.Transaction(func(tx *gorm.DB) error {
		// The conditional stock update serializes checkout attempts for this product
		// before the buyer-specific count and order creation are evaluated.
		if err := reserveProductStock(tx, &reservedProduct, quantity); err != nil {
			return err
		}
		if err := checkProductPurchaseLimit(tx, order, product); err != nil {
			return err
		}
		if err := createOrderWithRetry(tx, order); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	product.Sold = reservedProduct.Sold
	NewOrderService(s.db).ClearOrderStatsCache(order.AppID)
	invalidateScopedProductListCache()
	return nil
}

func checkProductPurchaseLimit(tx *gorm.DB, order *models.Order, product *models.Product) error {
	if product.LimitPerUser <= 0 {
		return nil
	}

	var orderCount int64
	err := tx.Model(&models.Order{}).
		Where("app_id = ? AND product_id = ? AND source = ? AND username = ? AND status IN ?",
			order.AppID, product.ProductID, "shop", order.Username,
			[]string{
				models.OrderStatusPending,
				models.OrderStatusPaid,
				models.OrderStatusRecharging,
				models.OrderStatusDelivered,
				models.OrderStatusCompleted,
				models.OrderStatusRefunding,
			}).
		Count(&orderCount).Error
	if err != nil {
		return err
	}
	if orderCount >= int64(product.LimitPerUser) {
		return ErrShopProductPurchaseLimit
	}
	return nil
}

// IncrementProductSold 递增商品销量。
func (s *ShopService) IncrementProductSold(product *models.Product) error {
	if err := reserveProductStock(s.db, product, 1); err != nil {
		return err
	}
	invalidateScopedProductListCache()
	return nil
}

// ReleaseReservedProductStock 释放已预占但未完成支付的商品库存。
func (s *ShopService) ReleaseReservedProductStock(product *models.Product, quantity int) error {
	if err := releaseReservedProductStock(s.db, product, quantity); err != nil {
		return err
	}
	invalidateScopedProductListCache()
	return nil
}

func reserveProductStock(db *gorm.DB, product *models.Product, quantity int) error {
	if product == nil {
		return gorm.ErrRecordNotFound
	}
	if quantity <= 0 {
		quantity = 1
	}
	result := db.Model(&models.Product{}).
		Where("product_id = ? AND app_id = ? AND status = ? AND (stock <= 0 OR sold + ? <= stock)",
			product.ProductID, product.AppID, models.ProductStatusActive, quantity).
		UpdateColumn("sold", gorm.Expr("sold + ?", quantity))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrShopProductSoldOut
	}
	product.Sold += quantity
	return nil
}

func releaseReservedProductStock(db *gorm.DB, product *models.Product, quantity int) error {
	if product == nil {
		return gorm.ErrRecordNotFound
	}
	if quantity <= 0 {
		quantity = 1
	}
	result := db.Model(&models.Product{}).
		Where("product_id = ? AND app_id = ? AND sold >= ?", product.ProductID, product.AppID, quantity).
		UpdateColumn("sold", gorm.Expr("sold - ?", quantity))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrShopProductSoldOut
	}
	product.Sold -= quantity
	return nil
}

func normalizeOrderQuantity(quantity float64) int {
	if quantity <= 0 {
		return 1
	}
	return int(math.Ceil(quantity))
}

// GetOrderByNo 按订单号读取订单。
func (s *ShopService) GetOrderByNo(orderNo string) (*models.Order, error) {
	var order models.Order
	if err := s.db.Where("order_no = ?", orderNo).First(&order).Error; err != nil {
		return nil, err
	}
	return &order, nil
}

func createOrderWithRetry(db *gorm.DB, order *models.Order) error {
	for attempt := 0; attempt < createOrderMaxAttempts; attempt++ {
		if order.OrderNo == "" {
			order.OrderNo = generateOrderNo()
		}
		err := db.Create(order).Error
		if err == nil {
			return nil
		}
		if !isDuplicateOrderNoError(err) {
			return err
		}
		order.OrderID = ""
		order.OrderNo = ""
	}
	return gorm.ErrDuplicatedKey
}

func isDuplicateOrderNoError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	errText := strings.ToLower(err.Error())
	return strings.Contains(errText, "orders.order_no") ||
		strings.Contains(errText, "idx_orders_order_no") ||
		strings.Contains(errText, "unique constraint failed") ||
		strings.Contains(errText, "duplicate") ||
		strings.Contains(errText, "duplicated")
}
