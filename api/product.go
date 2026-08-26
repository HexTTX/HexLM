/******************************************************************************
 *  File: api/product.go
 *  Description: HTTP API handlers for product, providing ProductListResponse and related types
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

package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"hexlm/database/models"
	"hexlm/internal/services"

	"gorm.io/gorm"
)

// ProductListResponse 商品列表响应
type ProductListResponse struct {
	Total int64            `json:"total"`
	Items []models.Product `json:"items"`
}

const productMutationConflictMessage = "商品已被其他操作修改，请刷新后重试"

// GetProducts 获取商品列表
func GetProducts(c *gin.Context) {
	appID := c.Query("app_id")
	status := c.Query("status")
	productType := c.Query("type")
	keyword := c.Query("keyword")
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil || page < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "page 必须是正整数"})
		return
	}
	pageSize, err := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if err != nil || pageSize < 1 || pageSize > 100 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "page_size 必须在 1 到 100 之间"})
		return
	}

	// 验证应用归属
	if appID != "" && !verifyAppOwnership(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权访问此应用"})
		return
	}

	userID, _ := getUserID(c)
	productService := serviceProvider().AdminProduct()
	result, err := productService.ListProductsWithCache(userID, services.AdminProductFilters{
		AppID:   appID,
		Status:  status,
		Type:    productType,
		Keyword: keyword,
	}, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取商品列表失败"})
		return
	}

	c.JSON(http.StatusOK, ProductListResponse{Total: result.Total, Items: result.Items})
}

// GetProductStats 获取商品统计
func GetProductStats(c *gin.Context) {
	appID := c.Query("app_id")

	userID, _ := getUserID(c)
	if appID != "" {
		if !verifyAppOwnership(c, appID) {
			c.JSON(http.StatusForbidden, gin.H{"error": "无权访问此应用"})
			return
		}
	}

	productService := serviceProvider().AdminProduct()
	stats, err := productService.GetProductStats(userID, appID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取商品统计失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total":    stats.Total,
		"active":   stats.Active,
		"inactive": stats.Inactive,
		"soldout":  stats.Soldout,
	})
}

// GetProduct 获取单个商品
func GetProduct(c *gin.Context) {
	id := c.Param("id")

	productService := serviceProvider().AdminProduct()
	product, err := productService.GetProductByID(id)
	if err != nil {
		respondProductLookupError(c, err)
		return
	}

	if !verifyAppOwnershipByAppID(c, product.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权访问"})
		return
	}

	c.JSON(http.StatusOK, product)
}

// CreateProductRequest 创建商品请求
type CreateProductRequest struct {
	AppID               string  `json:"app_id" binding:"required"`
	Name                string  `json:"name" binding:"required"`
	Description         string  `json:"description"`
	Type                string  `json:"type" binding:"required"`
	Price               float64 `json:"price" binding:"gte=0"`
	OriginalPrice       float64 `json:"original_price"`
	TimeValue           int     `json:"time_value"`
	PointsValue         int     `json:"points_value"`
	IsPermanent         bool    `json:"is_permanent"`
	IsUnlimitedPoints   bool    `json:"is_unlimited_points"`
	CardUsageType       string  `json:"card_usage_type"`
	UnbindQuota         int     `json:"unbind_quota"`
	Stock               int     `json:"stock"`
	Status              string  `json:"status"`
	SortOrder           int     `json:"sort_order"`
	MaxQuantityPerOrder int     `json:"max_quantity_per_order"`
}

// CreateProduct 创建商品
func CreateProduct(c *gin.Context) {
	var req CreateProductRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误: " + err.Error()})
		return
	}

	// 验证应用归属
	if !verifyAppOwnershipByAppID(c, req.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作此应用"})
		return
	}

	contract, err := services.PrepareProductCardContract(services.ProductCardContract{
		ProductType:       req.Type,
		CardUsageType:     req.CardUsageType,
		TimeValue:         req.TimeValue,
		PointsValue:       req.PointsValue,
		IsPermanent:       req.IsPermanent,
		IsUnlimitedPoints: req.IsUnlimitedPoints,
		UnbindQuota:       req.UnbindQuota,
	})
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	productService := serviceProvider().AdminProduct()
	product, err := productService.CreateProduct(services.AdminProductCreateInput{
		AppID:               req.AppID,
		Name:                req.Name,
		Description:         req.Description,
		Type:                req.Type,
		Price:               req.Price,
		OriginalPrice:       req.OriginalPrice,
		TimeValue:           contract.TimeValue,
		PointsValue:         contract.PointsValue,
		IsPermanent:         contract.IsPermanent,
		IsUnlimitedPoints:   contract.IsUnlimitedPoints,
		CardUsageType:       contract.CardUsageType,
		UnbindQuota:         contract.UnbindQuota,
		Stock:               req.Stock,
		Status:              req.Status,
		SortOrder:           req.SortOrder,
		MaxQuantityPerOrder: req.MaxQuantityPerOrder,
	})
	if err != nil {
		if isProductValidationError(err) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建失败"})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    product.AppID,
		Module:   "product",
		Action:   "create",
		TargetID: product.ProductID,
		Detail:   "创建商品: " + product.Name,
	})

	c.JSON(http.StatusOK, product)
}

// UpdateProductRequest 更新商品请求
type UpdateProductRequest struct {
	Name                *string  `json:"name"`
	Description         *string  `json:"description"`
	Type                *string  `json:"type"`
	Price               *float64 `json:"price"`
	OriginalPrice       *float64 `json:"original_price"`
	TimeValue           *int     `json:"time_value"`
	PointsValue         *int     `json:"points_value"`
	IsPermanent         *bool    `json:"is_permanent"`
	IsUnlimitedPoints   *bool    `json:"is_unlimited_points"`
	CardUsageType       *string  `json:"card_usage_type"`
	UnbindQuota         *int     `json:"unbind_quota"`
	Stock               *int     `json:"stock"`
	Status              *string  `json:"status"`
	SortOrder           *int     `json:"sort_order"`
	MaxQuantityPerOrder *int     `json:"max_quantity_per_order"`
}

// UpdateProduct 更新商品
func UpdateProduct(c *gin.Context) {
	id := c.Param("id")

	productService := serviceProvider().AdminProduct()
	product, err := productService.GetProductByID(id)
	if err != nil {
		respondProductLookupError(c, err)
		return
	}

	if !verifyAppOwnershipByAppID(c, product.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作"})
		return
	}

	var req UpdateProductRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	contract, err := prepareProductUpdateContract(product, req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	req.TimeValue = &contract.TimeValue
	req.PointsValue = &contract.PointsValue
	req.IsPermanent = &contract.IsPermanent
	req.IsUnlimitedPoints = &contract.IsUnlimitedPoints
	req.CardUsageType = &contract.CardUsageType
	req.UnbindQuota = &contract.UnbindQuota

	updatedProduct, err := productService.UpdateProduct(product, services.AdminProductUpdateInput{
		Name:                req.Name,
		Description:         req.Description,
		Type:                req.Type,
		Price:               req.Price,
		OriginalPrice:       req.OriginalPrice,
		TimeValue:           req.TimeValue,
		PointsValue:         req.PointsValue,
		IsPermanent:         req.IsPermanent,
		IsUnlimitedPoints:   req.IsUnlimitedPoints,
		CardUsageType:       req.CardUsageType,
		UnbindQuota:         req.UnbindQuota,
		Stock:               req.Stock,
		Status:              req.Status,
		SortOrder:           req.SortOrder,
		MaxQuantityPerOrder: req.MaxQuantityPerOrder,
	})
	if err != nil {
		if isProductValidationError(err) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, services.ErrProductMutationNotApplied) {
			c.JSON(http.StatusConflict, gin.H{"error": productMutationConflictMessage})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新失败"})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    updatedProduct.AppID,
		Module:   "product",
		Action:   "update",
		TargetID: updatedProduct.ProductID,
		Detail:   "更新商品: " + updatedProduct.Name,
	})

	c.JSON(http.StatusOK, updatedProduct)
}

func prepareProductUpdateContract(product *models.Product, req UpdateProductRequest) (services.ProductCardContract, error) {
	contract := services.ProductCardContract{
		ProductType:       product.Type,
		CardUsageType:     product.CardUsageType,
		TimeValue:         product.TimeValue,
		PointsValue:       product.PointsValue,
		IsPermanent:       product.IsPermanent,
		IsUnlimitedPoints: product.IsUnlimitedPoints,
		UnbindQuota:       product.UnbindQuota,
	}
	if req.Type != nil {
		contract.ProductType = *req.Type
	}
	if req.CardUsageType != nil {
		contract.CardUsageType = *req.CardUsageType
	}
	if req.TimeValue != nil {
		contract.TimeValue = *req.TimeValue
	}
	if req.PointsValue != nil {
		contract.PointsValue = *req.PointsValue
	}
	if req.IsPermanent != nil {
		contract.IsPermanent = *req.IsPermanent
	}
	if req.IsUnlimitedPoints != nil {
		contract.IsUnlimitedPoints = *req.IsUnlimitedPoints
	}
	if req.UnbindQuota != nil {
		contract.UnbindQuota = *req.UnbindQuota
	}
	return services.PrepareProductCardContract(contract)
}

func isProductCardContractError(err error) bool {
	return errors.Is(err, services.ErrPermanentEntitlementRequiresTimeProduct) ||
		errors.Is(err, services.ErrUnlimitedPointsEntitlementRequiresPointsProduct) ||
		errors.Is(err, services.ErrEntitlementKindsConflict) ||
		errors.Is(err, services.ErrInvalidProductCardContract)
}

func isProductValidationError(err error) bool {
	return isProductCardContractError(err) || errors.Is(err, services.ErrInvalidProductStatus)
}

func respondProductLookupError(c *gin.Context, err error) {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "商品不存在"})
		return
	}
	c.JSON(http.StatusInternalServerError, gin.H{"error": "读取商品失败"})
}

// DeleteProduct 删除商品
func DeleteProduct(c *gin.Context) {
	id := c.Param("id")

	productService := serviceProvider().AdminProduct()
	product, err := productService.GetProductByID(id)
	if err != nil {
		respondProductLookupError(c, err)
		return
	}

	if !verifyAppOwnershipByAppID(c, product.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作"})
		return
	}

	if err := productService.DeleteProduct(product); err != nil {
		if errors.Is(err, services.ErrProductMutationNotApplied) {
			c.JSON(http.StatusConflict, gin.H{"error": productMutationConflictMessage})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除失败"})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    product.AppID,
		Module:   "product",
		Action:   "delete",
		TargetID: product.ProductID,
		Detail:   "删除商品: " + product.Name,
	})

	c.JSON(http.StatusOK, gin.H{"message": "删除成功"})
}

// UpdateProductStatus 更新商品状态
func UpdateProductStatus(c *gin.Context) {
	id := c.Param("id")

	productService := serviceProvider().AdminProduct()
	product, err := productService.GetProductByID(id)
	if err != nil {
		respondProductLookupError(c, err)
		return
	}

	if !verifyAppOwnershipByAppID(c, product.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作"})
		return
	}

	var req struct {
		Status string `json:"status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请指定状态"})
		return
	}

	// 验证状态值
	validStatuses := map[string]bool{
		models.ProductStatusActive:   true,
		models.ProductStatusInactive: true,
		models.ProductStatusSoldout:  true,
	}
	if !validStatuses[req.Status] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的状态值"})
		return
	}

	if err := productService.UpdateProductStatus(product, req.Status); err != nil {
		if errors.Is(err, services.ErrProductMutationNotApplied) {
			c.JSON(http.StatusConflict, gin.H{"error": productMutationConflictMessage})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "状态更新失败"})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    product.AppID,
		Module:   "product",
		Action:   "status_change",
		TargetID: product.ProductID,
		Detail:   "更新商品状态: " + product.Name,
	})
	c.JSON(http.StatusOK, gin.H{"message": "状态更新成功"})
}
