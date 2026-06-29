package services

import (
	"errors"
	"strings"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
)

const createOrderMaxAttempts = 5

var generateOrderNo = models.GenerateOrderNo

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
	return createOrderWithRetry(s.db, order)
}

// IncrementProductSold 递增商品销量。
func (s *ShopService) IncrementProductSold(product *models.Product) error {
	return s.db.Model(product).Update("sold", product.Sold+1).Error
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
