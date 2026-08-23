/******************************************************************************
 *  File: frontend/src/types/product.ts
 *  Description: Frontend module for product, exporting ProductType, ProductCardUsageType, ProductStatus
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

/**
 * 商品相关类型定义
 */

// 商品类型
export type ProductType = "time" | "points" | "combo" | "unbind";

// 商品生成卡密的用途
export type ProductCardUsageType = "login" | "recharge" | "unbind";

// 商品状态
export type ProductStatus = "active" | "inactive" | "soldout";

// 商品信息
export interface Product {
	id: string; // UUID
	app_id: string;
	name: string;
	type: ProductType;
	price: number;
	original_price: number;
	time_value: number;
	points_value: number;
	is_permanent?: boolean;
	is_unlimited_points?: boolean;
	card_usage_type?: ProductCardUsageType;
	unbind_quota?: number;
	stock: number;
	sold: number;
	status: ProductStatus;
	sort_order: number;
	max_quantity_per_order: number;
	created_at: string;
	updated_at: string;
	description: string;
}

// 商品类型配置
export const productTypeConfig: Record<
	ProductType,
	{ label: string; color: string; bg: string; border: string }
> = {
	time: {
		label: "时长卡",
		color: "text-blue-600",
		bg: "bg-blue-500/10",
		border: "border-blue-500",
	},
	points: {
		label: "点数卡",
		color: "text-green-600",
		bg: "bg-green-500/10",
		border: "border-green-500",
	},
	combo: {
		label: "套餐卡",
		color: "text-purple-600",
		bg: "bg-purple-500/10",
		border: "border-purple-500",
	},
	unbind: {
		label: "换绑卡",
		color: "text-amber-600",
		bg: "bg-amber-500/10",
		border: "border-amber-500",
	},
};

// 商品状态配置
export const productStatusConfig: Record<
	ProductStatus,
	{ label: string; color: string; bg: string }
> = {
	active: { label: "在售", color: "text-green-600", bg: "bg-green-500/10" },
	inactive: { label: "下架", color: "text-muted-foreground", bg: "bg-muted" },
	soldout: { label: "售罄", color: "text-red-600", bg: "bg-red-500/10" },
};
