package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/middleware"
	"hexlm/internal/services"
	"hexlm/payment"
	"hexlm/payment/alipay"
	"hexlm/payment/wxpay"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// ========== 公开 API（销售页面使用）==========

// ShopProductResponse 销售页面商品响应
type ShopProductResponse struct {
	ProductID         string  `json:"id"`
	Name              string  `json:"name"`
	Description       string  `json:"description"`
	Type              string  `json:"type"`
	Price             float64 `json:"price"`
	OriginalPrice     float64 `json:"original_price"`
	TimeValue         int     `json:"time_value"`
	PointsValue       int     `json:"points_value"`
	IsPermanent       bool    `json:"is_permanent"`
	IsUnlimitedPoints bool    `json:"is_unlimited_points"`
	CardUsageType     string  `json:"card_usage_type"`
	UnbindQuota       int     `json:"unbind_quota"`
	Stock             int     `json:"stock"`
	Sold              int     `json:"sold"`
	SortOrder         int     `json:"sort_order"`
	LimitPerUser      int     `json:"limit_per_user"`
	HasDiscount       bool    `json:"has_discount"`
	DiscountRate      float64 `json:"discount_rate"` // 折扣比例 (0-1)
}

// ShopChannelResponse 销售页面支付渠道响应
type ShopChannelResponse struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Code         string `json:"code"`
	Icon         string `json:"icon"`
	FeeRate      string `json:"fee_rate"`
	MinAmount    string `json:"min_amount"`
	MaxAmount    string `json:"max_amount"`
	DailyLimit   string `json:"daily_limit"`
	HealthStatus string `json:"health_status"`
	LatencyMs    int    `json:"latency_ms"`
}

// ShopPromotionResponse 销售页面优惠活动响应
type ShopPromotionResponse struct {
	ChannelID     string     `json:"id"`
	Name          string     `json:"name"`
	Description   string     `json:"description"`
	Banner        string     `json:"banner"`
	Type          string     `json:"type"`
	DiscountType  string     `json:"discount_type"`
	DiscountValue float64    `json:"discount_value"`
	MinPurchase   float64    `json:"min_purchase"`
	EndAt         *time.Time `json:"end_at"`
}

// CreateShopOrderRequest 创建销售订单请求
type CreateShopOrderRequest struct {
	AppID       string `json:"app_id"`
	ShopKey     string `json:"shop_key"`
	ProductID   string `json:"product_id" binding:"required"`
	PaymentCode string `json:"payment_code" binding:"required"`
	Username    string `json:"username"`     // 用户名（可选）
	PromotionID string `json:"promotion_id"` // 优惠活动ID（可选）
	ReturnURL   string `json:"return_url"`   // 支付完成后跳转URL
	ClientIP    string `json:"client_ip"`    // 客户端IP
}

// CreateShopOrderResponse 创建销售订单响应
type CreateShopOrderResponse struct {
	OrderNo           string `json:"order_no"`
	TotalAmount       string `json:"total_amount"`
	Currency          string `json:"currency"`
	AmountMinor       int64  `json:"amount_minor"`
	PaymentInitStatus string `json:"payment_init_status"`
	PayURL            string `json:"pay_url"`   // H5支付跳转URL
	QRCode            string `json:"qr_code"`   // Native支付二维码
	ExpireAt          string `json:"expire_at"` // 过期时间
}

// ShopPrecheckResponse 销售页面预检响应
type ShopPrecheckResponse struct {
	Exists        bool `json:"exists"`
	Active        bool `json:"active"`
	MarketEnabled bool `json:"market_enabled"`
}

func getShopAccessibleAppByRef(shopKey, appID string) (*models.App, int, gin.H) {
	if shopKey == "" && appID == "" {
		return nil, http.StatusBadRequest, gin.H{"error": "缺少商城参数"}
	}

	shopService := serviceProvider().Shop()
	var app *models.App
	var err error
	if shopKey != "" {
		app, err = shopService.GetAppByShopKey(shopKey)
	} else {
		app, err = shopService.GetApp(appID)
	}
	if err != nil {
		return nil, http.StatusNotFound, gin.H{"error": "页面不存在"}
	}

	if app.Status != "active" {
		return nil, http.StatusNotFound, gin.H{"error": "页面不存在"}
	}

	if !app.MarketEnabled {
		return nil, http.StatusNotFound, gin.H{"error": "页面不存在"}
	}

	return app, 0, nil
}

func GetShopPrecheck(c *gin.Context) {
	app, status, errBody := getShopAccessibleAppByRef(c.Query("shop_key"), c.Query("app_id"))
	if errBody != nil {
		c.JSON(status, errBody)
		return
	}

	c.JSON(http.StatusOK, ShopPrecheckResponse{
		Exists:        true,
		Active:        app.Status == "active",
		MarketEnabled: app.MarketEnabled,
	})
}

// GetShopProducts 获取销售页面商品列表
func GetShopProducts(c *gin.Context) {
	app, status, errBody := getShopAccessibleAppByRef(c.Query("shop_key"), c.Query("app_id"))
	if errBody != nil {
		c.JSON(status, errBody)
		return
	}

	// 获取商品列表（只返回上架商品）
	shopService := serviceProvider().Shop()
	products, err := shopService.ListActiveProducts(app.AppID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取商品失败"})
		return
	}

	// 获取优惠活动
	now := time.Now()
	promotions, _ := shopService.ListActivePromotions(app.AppID, now)
	promotionMap := buildShopPromotionMap(products, promotions)
	var response []ShopProductResponse
	for _, p := range products {
		promo, hasPromo := promotionMap[p.ProductID]
		response = append(response, buildShopProductResponse(p, promo, hasPromo))
	}

	c.JSON(http.StatusOK, gin.H{
		"products": response,
		"app_name": app.Name,
		"app_icon": app.Icon,
		"total":    len(response),
	})
}

func buildShopPromotionMap(products []models.Product, promotions []models.Promotion) map[string]models.Promotion {
	promotionMap := make(map[string]models.Promotion)
	for _, promotion := range promotions {
		if promotion.ApplyToProducts == "" || promotion.ApplyToProducts == "all" {
			for _, product := range products {
				promotionMap[product.ProductID] = promotion
			}
			continue
		}

		var productIDs []string
		if err := json.Unmarshal([]byte(promotion.ApplyToProducts), &productIDs); err != nil {
			kit.Logger.Warn("跳过格式错误的促销商品范围",
				zap.String("promotion_id", promotion.ChannelID),
				zap.Error(err),
			)
			continue
		}
		for _, productID := range productIDs {
			promotionMap[productID] = promotion
		}
	}
	return promotionMap
}

func buildShopProductResponse(product models.Product, promotion models.Promotion, hasPromotion bool) ShopProductResponse {
	item := ShopProductResponse{
		ProductID:         product.ProductID,
		Name:              product.Name,
		Description:       product.Description,
		Type:              product.Type,
		Price:             product.Price,
		OriginalPrice:     product.OriginalPrice,
		TimeValue:         product.TimeValue,
		PointsValue:       product.PointsValue,
		IsPermanent:       product.IsPermanent,
		IsUnlimitedPoints: product.IsUnlimitedPoints,
		CardUsageType:     product.CardUsageType,
		UnbindQuota:       product.UnbindQuota,
		Stock:             product.Stock,
		Sold:              product.Sold,
		SortOrder:         product.SortOrder,
		LimitPerUser:      product.LimitPerUser,
	}
	if !hasPromotion {
		return item
	}

	discountAmount := promotionDiscountAmount(product.Price, promotion)
	if discountAmount <= 0 {
		return item
	}
	item.HasDiscount = true
	item.Price = product.Price - discountAmount
	if product.Price > 0 {
		item.DiscountRate = discountAmount / product.Price
	}
	return item
}

// GetShopChannels 获取销售页面支付渠道
func GetShopChannels(c *gin.Context) {
	app, status, errBody := getShopAccessibleAppByRef(c.Query("shop_key"), c.Query("app_id"))
	if errBody != nil {
		c.JSON(status, errBody)
		return
	}

	// 获取应用所属管理员的可用支付渠道
	shopService := serviceProvider().Shop()
	channels, err := shopService.ListActivePaymentChannels(app.UserID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取支付渠道失败"})
		return
	}

	// 过滤健康的渠道
	var response []ShopChannelResponse
	for _, ch := range channels {
		// 只返回健康的渠道
		if ch.HealthStatus != "healthy" && ch.HealthStatus != "" {
			continue
		}

		response = append(response, ShopChannelResponse{
			ID:           ch.ID,
			Name:         ch.Name,
			Code:         ch.Code,
			Icon:         ch.Icon,
			FeeRate:      fmt.Sprintf("%.2f%%", ch.FeeRate),
			MinAmount:    formatAmount(ch.MinAmount),
			MaxAmount:    formatAmount(ch.MaxAmount),
			DailyLimit:   formatAmount(paymentChannelDailyLimit(ch.Config)),
			HealthStatus: ch.HealthStatus,
			LatencyMs:    ch.LatencyMs,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"channels": response,
		"total":    len(response),
	})
}

// GetShopPromotions 获取销售页面优惠活动
func GetShopPromotions(c *gin.Context) {
	app, status, errBody := getShopAccessibleAppByRef(c.Query("shop_key"), c.Query("app_id"))
	if errBody != nil {
		c.JSON(status, errBody)
		return
	}

	now := time.Now()
	shopService := serviceProvider().Shop()
	promotions, err := shopService.ListActivePromotions(app.AppID, now)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取优惠活动失败"})
		return
	}

	var response []ShopPromotionResponse
	for _, p := range promotions {
		response = append(response, ShopPromotionResponse{
			ChannelID:     p.ChannelID,
			Name:          p.Name,
			Description:   p.Description,
			Banner:        p.Banner,
			Type:          p.Type,
			DiscountType:  p.DiscountType,
			DiscountValue: p.DiscountValue,
			MinPurchase:   p.MinPurchase,
			EndAt:         p.EndAt,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"promotions": response,
		"total":      len(response),
	})
}

// CreateShopOrder 创建销售订单
func CreateShopOrder(c *gin.Context) {
	var req CreateShopOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	app, status, errBody := getShopAccessibleAppByRef(req.ShopKey, req.AppID)
	if errBody != nil {
		c.JSON(status, errBody)
		return
	}

	// 验证商品
	shopService := serviceProvider().Shop()
	product, err := shopService.GetActiveProduct(req.ProductID, app.AppID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "商品不存在或已下架"})
		return
	}
	if err := services.ValidateProductCardContract(services.ProductCardContractFromProduct(product)); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "商品的制卡配置无效"})
		return
	}

	// 检查库存
	if product.Stock > 0 && product.Sold >= product.Stock {
		c.JSON(http.StatusBadRequest, gin.H{"error": "商品已售罄"})
		return
	}

	finalAmount := product.Price
	if req.PromotionID != "" {
		finalAmount, err = shopService.QuotePromotionCheckout(&models.Order{
			AppID:     app.AppID,
			ProductID: req.ProductID,
			Username:  req.Username,
		}, req.PromotionID, time.Now())
		if err != nil {
			if isProductCardContractError(err) {
				c.JSON(http.StatusBadRequest, gin.H{"error": "商品或优惠活动的制卡配置无效"})
				return
			}
			if writeShopPromotionCheckoutError(c, err) {
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": "校验优惠活动失败"})
			return
		}
	}

	// 获取支付渠道
	channel, err := shopService.GetActivePaymentChannel(req.PaymentCode, app.UserID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "支付渠道不可用"})
		return
	}

	notifyURLBase, err := shopPaymentNotifyURLBase(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "支付回调地址未配置"})
		return
	}

	// 创建订单
	channelID := channel.ID
	order := models.Order{
		AppID:             app.AppID,
		UserID:            "",
		Username:          req.Username,
		ProductID:         product.ProductID,
		ProductName:       product.Name,
		ProductType:       product.Type,
		TimeValue:         product.TimeValue,
		PointsValue:       product.PointsValue,
		IsPermanent:       product.IsPermanent,
		IsUnlimitedPoints: product.IsUnlimitedPoints,
		CardUsageType:     product.CardUsageType,
		UnbindQuota:       product.UnbindQuota,
		Quantity:          1,
		UnitPrice:         product.Price,
		TotalAmount:       finalAmount,
		PaymentMethod:     channel.Code,
		PaymentChannelID:  &channelID,
		Status:            models.OrderStatusPending,
		Source:            "shop",
		IP:                c.ClientIP(),
	}
	if err := services.PrepareShopPaymentOrder(&order, channel, time.Now().UTC()); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建订单失败"})
		return
	}

	if req.PromotionID != "" {
		err = shopService.CreateOrderAndReserveProductWithPromotion(&order, req.PromotionID, time.Now(), channel)
	} else {
		err = shopService.CreateOrderAndReserveProduct(&order, product, channel)
	}
	if err != nil {
		if errors.Is(err, services.ErrShopProductSoldOut) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "商品已售罄"})
			return
		}
		if errors.Is(err, services.ErrShopProductBuyerRequired) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "限购商品需要提供用户名"})
			return
		}
		if errors.Is(err, services.ErrShopProductPurchaseLimit) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "已达到商品限购数量"})
			return
		}
		if isProductCardContractError(err) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "商品或优惠活动的制卡配置无效"})
			return
		}
		if writeShopPromotionCheckoutError(c, err) {
			return
		}
		if writeShopPaymentLimitError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建订单失败"})
		return
	}
	finalAmount = order.TotalAmount

	// 发起支付
	paymentResponse, err := initiatePayment(&order, channel, notifyURLBase, req.ReturnURL)
	if err != nil {
		fields := append(kit.LogRequestFields(c, order.OrderNo),
			zap.String(kit.LogFieldAppID, app.AppID),
			zap.String(kit.LogFieldProductID, product.ProductID),
			zap.String(kit.LogFieldOrderNo, order.OrderNo),
			zap.String(kit.LogFieldPaymentChannelID, channel.ID),
			kit.LogErrorCode(kit.CodePaymentFailed),
			zap.Error(err),
		)
		if kit.Logger != nil {
			kit.Logger.Error("shop order payment initiation failed", fields...)
		}
		if isDefinitiveShopPaymentInitError(err) {
			_ = services.MarkShopPaymentInitializationFailed(serviceProvider().DB(), order.OrderID, err, time.Now().UTC())
			if releaseErr := shopService.CancelPendingOrderAndReleaseReservations(&order); releaseErr != nil && kit.Logger != nil {
				kit.Logger.Warn("shop order reservation release failed", zap.String(kit.LogFieldAppID, app.AppID), zap.String(kit.LogFieldProductID, product.ProductID), zap.String(kit.LogFieldOrderNo, order.OrderNo), zap.Error(releaseErr))
			}
		} else {
			if stateErr := services.MarkShopPaymentInitializationUnknown(serviceProvider().DB(), order.OrderID, err, time.Now().UTC()); stateErr != nil && kit.Logger != nil {
				kit.Logger.Warn("shop payment unknown state persistence failed", zap.String(kit.LogFieldOrderNo, order.OrderNo), zap.Error(stateErr))
			}
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "发起支付失败"})
		return
	}
	if err := services.MarkShopPaymentInitialized(serviceProvider().DB(), order.OrderID, paymentResponse, time.Now().UTC()); err != nil {
		if kit.Logger != nil {
			kit.Logger.Error("shop payment initialization persistence failed", zap.String(kit.LogFieldOrderNo, order.OrderNo), zap.Error(err))
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "支付初始化状态保存失败"})
		return
	}
	order.PaymentInitStatus = "ready"
	if paymentResponse.ExpireAt != nil {
		order.ExpiresAt = paymentResponse.ExpireAt
	}

	// ExpiresAt was fixed before insertion and is not client-controlled.
	expireText := ""
	if order.ExpiresAt != nil {
		expireText = order.ExpiresAt.Format("2006-01-02 15:04:05")
	}

	c.JSON(http.StatusOK, CreateShopOrderResponse{
		OrderNo: order.OrderNo, TotalAmount: fmt.Sprintf("%.2f", finalAmount), Currency: order.Currency,
		AmountMinor: order.TotalAmountMinor, PaymentInitStatus: order.PaymentInitStatus,
		PayURL: paymentResponse.PayURL, QRCode: paymentResponse.QRCode, ExpireAt: expireText,
	})
}

func isDefinitiveShopPaymentInitError(err error) bool {
	code := payment.GetErrorCode(err)
	return code == payment.ErrCodeConfigInvalid || code == payment.ErrCodeChannelNotSupport
}

var errShopNotifyURLUntrustedHost = errors.New("untrusted shop payment notify host")

func shopPaymentNotifyURLBase(c *gin.Context) (string, error) {
	if publicBaseURL := config.GetAppPublicBaseURL(); publicBaseURL != "" {
		parsed, err := url.Parse(publicBaseURL)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return "", errShopNotifyURLUntrustedHost
		}
		return strings.TrimRight(publicBaseURL, "/") + "/payment/callback", nil
	}

	host := c.Request.Host
	if !isTrustedFallbackNotifyHost(host) {
		return "", errShopNotifyURLUntrustedHost
	}

	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s/payment/callback", scheme, host), nil
}

func isTrustedFallbackNotifyHost(host string) bool {
	if host == "" {
		return false
	}
	hostname := host
	if parsedHost, _, err := net.SplitHostPort(host); err == nil {
		hostname = parsedHost
	} else if strings.Count(host, ":") == 1 {
		parsedHost, _, _ := strings.Cut(host, ":")
		hostname = parsedHost
	}
	hostname = strings.Trim(hostname, "[]")
	return hostname == "localhost" || hostname == "127.0.0.1" || hostname == "::1"
}

// GetShopOrderStatus 查询订单状态
func GetShopOrderStatus(c *gin.Context) {
	orderNo := c.Param("order_no")
	if orderNo == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "缺少订单号"})
		return
	}

	shopService := serviceProvider().Shop()
	order, err := shopService.GetOrderByNo(orderNo)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "订单不存在"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"order_no":            order.OrderNo,
		"status":              order.Status,
		"total_amount":        order.TotalAmount,
		"currency":            order.Currency,
		"amount_minor":        order.TotalAmountMinor,
		"payment_init_status": order.PaymentInitStatus,
		"payment_method":      order.PaymentMethod,
		"product_name":        order.ProductName,
		"created_at":          order.CreatedAt.Format("2006-01-02 15:04:05"),
		"paid_at":             formatTime(order.PaidAt),
	})
}

// initiatePayment 发起支付
func initiatePayment(order *models.Order, channel *models.PaymentChannel, notifyURLBase, returnURL string) (*payment.CreatePaymentResponse, error) {
	switch channel.Code {
	case "alipay":
		alipayConfig := &payment.AlipayConfig{}
		if channel.Config != "" {
			if err := json.Unmarshal([]byte(channel.Config), alipayConfig); err != nil {
				return nil, fmt.Errorf("parse alipay config: %w", err)
			}
		}
		alipayConfig.NotifyURL = notifyURLBase + "/alipay/" + channel.ID
		if returnURL != "" {
			alipayConfig.ReturnURL = returnURL
		}

		req := &payment.CreatePaymentRequest{
			OrderNo:     order.OrderNo,
			Amount:      order.TotalAmount,
			Currency:    order.Currency,
			AmountMinor: order.TotalAmountMinor,
			Subject:     order.ProductName,
			Description: fmt.Sprintf("购买: %s", order.ProductName),
			PaymentType: payment.PaymentTypeNative,
			NotifyURL:   alipayConfig.NotifyURL,
			ReturnURL:   returnURL,
			ClientIP:    order.IP,
		}

		provider, err := alipay.New(alipayConfig)
		if err != nil {
			return nil, fmt.Errorf("create provider: %w", err)
		}

		resp, err := provider.CreatePayment(req)
		if err != nil {
			return nil, fmt.Errorf("create payment: %w", err)
		}

		return resp, nil

	case "wxpay", "wechat":
		wxpayConfig := &payment.WxpayConfig{}
		if channel.Config != "" {
			if err := json.Unmarshal([]byte(channel.Config), wxpayConfig); err != nil {
				return nil, fmt.Errorf("parse wxpay config: %w", err)
			}
		}
		wxpayConfig.NotifyURL = notifyURLBase + "/wxpay/" + channel.ID

		req := &payment.CreatePaymentRequest{
			OrderNo:     order.OrderNo,
			Amount:      order.TotalAmount,
			Currency:    order.Currency,
			AmountMinor: order.TotalAmountMinor,
			Subject:     order.ProductName,
			Description: fmt.Sprintf("购买: %s", order.ProductName),
			PaymentType: payment.PaymentTypeNative,
			NotifyURL:   wxpayConfig.NotifyURL,
			ReturnURL:   returnURL,
			ClientIP:    order.IP,
		}

		provider, err := wxpay.New(wxpayConfig)
		if err != nil {
			return nil, fmt.Errorf("create provider: %w", err)
		}

		resp, err := provider.CreatePayment(req)
		if err != nil {
			return nil, fmt.Errorf("create payment: %w", err)
		}

		return resp, nil

	default:
		return nil, fmt.Errorf("unsupported payment channel: %s", channel.Code)
	}
}

func promotionDiscountAmount(totalAmount float64, promotion models.Promotion) float64 {
	var discountAmount float64
	switch promotion.DiscountType {
	case "percent":
		discountAmount = totalAmount * promotion.DiscountValue / 100
	case "fixed":
		discountAmount = promotion.DiscountValue
	}
	if discountAmount < 0 {
		return 0
	}
	if discountAmount > totalAmount {
		return totalAmount
	}
	return discountAmount
}

func writeShopPromotionCheckoutError(c *gin.Context, err error) bool {
	switch {
	case errors.Is(err, services.ErrShopPromotionUnavailable):
		c.JSON(http.StatusBadRequest, gin.H{"error": "优惠活动不存在或当前不可用"})
	case errors.Is(err, services.ErrShopPromotionInvalidProductScope):
		c.JSON(http.StatusBadRequest, gin.H{"error": "优惠活动商品范围配置无效"})
	case errors.Is(err, services.ErrShopPromotionProductNotEligible):
		c.JSON(http.StatusBadRequest, gin.H{"error": "优惠活动不适用于当前商品"})
	case errors.Is(err, services.ErrShopPromotionBuyerRequired):
		c.JSON(http.StatusBadRequest, gin.H{"error": "该优惠活动需要提供用户名"})
	case errors.Is(err, services.ErrShopPromotionUserNotEligible):
		c.JSON(http.StatusBadRequest, gin.H{"error": "当前用户不满足优惠活动条件"})
	case errors.Is(err, services.ErrShopPromotionInvalidUserScope):
		c.JSON(http.StatusBadRequest, gin.H{"error": "优惠活动用户范围配置无效"})
	case errors.Is(err, services.ErrShopPromotionUsageLimit):
		c.JSON(http.StatusBadRequest, gin.H{"error": "优惠活动已达到使用上限或当前不可用"})
	default:
		return false
	}
	return true
}

// formatAmount 格式化金额显示
func formatAmount(amount float64) string {
	if amount == 0 {
		return "不限"
	}
	return fmt.Sprintf("%.2f", amount)
}

func paymentChannelDailyLimit(config string) float64 {
	if config == "" {
		return services.DefaultPaymentLimitConfig.ChannelDailyLimit
	}
	var data map[string]interface{}
	if err := json.Unmarshal([]byte(config), &data); err != nil {
		return services.DefaultPaymentLimitConfig.ChannelDailyLimit
	}
	raw, ok := data["channel_daily_limit"]
	if !ok || raw == nil {
		return services.DefaultPaymentLimitConfig.ChannelDailyLimit
	}
	switch value := raw.(type) {
	case float64:
		if value > 0 {
			return value
		}
	case string:
		if parsed, err := strconv.ParseFloat(value, 64); err == nil && parsed > 0 {
			return parsed
		}
	}
	return services.DefaultPaymentLimitConfig.ChannelDailyLimit
}

func paymentLimitErrorMessage(err error) string {
	switch {
	case errors.Is(err, services.ErrAmountTooSmall):
		return "支付金额低于渠道最小限额"
	case errors.Is(err, services.ErrAmountTooLarge):
		return "支付金额超过渠道单笔限额"
	case errors.Is(err, services.ErrDailyLimitExceeded):
		return "已超过用户每日支付限额"
	case errors.Is(err, services.ErrChannelLimitExceeded):
		return "支付渠道已达每日限额"
	case errors.Is(err, services.ErrPlatformLimitExceeded):
		return "平台已达每日限额"
	case errors.Is(err, services.ErrPaymentChannelMissing):
		return "支付渠道不可用"
	case errors.Is(err, services.ErrPaymentChannelReconciliationPending):
		return "支付渠道历史归属待对账"
	case errors.Is(err, services.ErrPaymentChannelInvalid):
		return "支付渠道限额配置无效"
	default:
		return "支付限额校验失败"
	}
}

func writeShopPaymentLimitError(c *gin.Context, err error) bool {
	switch {
	case errors.Is(err, services.ErrAmountTooSmall),
		errors.Is(err, services.ErrAmountTooLarge),
		errors.Is(err, services.ErrDailyLimitExceeded),
		errors.Is(err, services.ErrChannelLimitExceeded),
		errors.Is(err, services.ErrPlatformLimitExceeded),
		errors.Is(err, services.ErrPaymentChannelMissing),
		errors.Is(err, services.ErrPaymentChannelReconciliationPending),
		errors.Is(err, services.ErrPaymentChannelInvalid),
		errors.Is(err, services.ErrPaymentAmountInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": paymentLimitErrorMessage(err)})
		return true
	default:
		return false
	}
}

// formatTime 格式化时间
func formatTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format("2006-01-02 15:04:05")
}

// RegisterShopRoutes 注册销售页面路由（公开访问）
func RegisterShopRoutes(r *gin.Engine) {
	shop := r.Group("/api/shop")
	{
		shop.GET("/precheck", middleware.GlobalRateLimitMiddleware(100*time.Millisecond, 30), GetShopPrecheck)
		shop.GET("/products", middleware.GlobalRateLimitMiddleware(100*time.Millisecond, 30), GetShopProducts)
		shop.GET("/channels", middleware.GlobalRateLimitMiddleware(100*time.Millisecond, 30), GetShopChannels)
		shop.GET("/promotions", middleware.GlobalRateLimitMiddleware(100*time.Millisecond, 30), GetShopPromotions)
		shop.POST("/orders", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), CreateShopOrder)
		shop.GET("/orders/:order_no", middleware.GlobalRateLimitMiddleware(200*time.Millisecond, 20), GetShopOrderStatus)
	}
}
