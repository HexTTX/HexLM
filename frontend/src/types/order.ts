/******************************************************************************
 *  File: frontend/src/types/order.ts
 *  Description: Frontend module for order, exporting PaymentMethod, OrderStatus, OrderFulfillment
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
 * 订单相关类型定义
 */

import type { ProductType } from './product';

// 支付方式
export type PaymentMethod = 'alipay' | 'wechat' | 'balance' | 'card';

// 订单状态
export type OrderStatus = 'pending' | 'paid' | 'recharging' | 'delivered' | 'completed' | 'refunding' | 'refunded' | 'refund_failed' | 'cancelled';

export interface OrderFulfillment {
    status: string;
    review_reason?: string;
    card_id?: string;
    card_state?: 'unused' | 'redeemed' | 'expired' | 'revoked';
    delivered_at?: string;
}

export interface OrderReceipt {
    status: string;
}

// 订单信息
export interface Order {
    id: string;  // UUID
    order_no: string;
    app_id: string;
    user_id: string;
    username: string;
    product_id: string;
    product_name: string;
    product_type: ProductType;
    time_value: number;
    points_value: number;
    is_permanent?: boolean;
    is_unlimited_points?: boolean;
    quantity: number;
    unit_price: number;
    total_amount: number;
    currency?: string;
    total_amount_minor?: number;
    discount_amount: number;
    amount?: number;
    discount?: number;
    payment_method: PaymentMethod;
    payment_no?: string;
    status: OrderStatus;
    source: string;
    ip?: string;
    remark: string;
    admin_remark?: string;
    agent_id?: string;
    created_at: string;
    updated_at: string;
    paid_at: string | null;
    delivered_at: string | null;
    completed_at: string | null;
    refunded_at: string | null;
    cancelled_at: string | null;
    is_shop_order?: boolean;
    fulfillment?: OrderFulfillment;
    receipt?: OrderReceipt;
    notifications?: Record<string, string>;
}

// 订单状态配置
export const orderStatusConfig: Record<OrderStatus, { label: string; color: string; bg: string }> = {
    pending: { label: '待支付', color: 'text-amber-600', bg: 'bg-amber-500/10' },
    paid: { label: '已支付', color: 'text-blue-600', bg: 'bg-blue-500/10' },
    recharging: { label: '处理中', color: 'text-blue-600', bg: 'bg-blue-500/10' },
    delivered: { label: '已发货', color: 'text-cyan-600', bg: 'bg-cyan-500/10' },
    completed: { label: '已完成', color: 'text-green-600', bg: 'bg-green-500/10' },
    refunding: { label: '退款中', color: 'text-orange-600', bg: 'bg-orange-500/10' },
    refunded: { label: '已退款', color: 'text-muted-foreground', bg: 'bg-muted' },
    refund_failed: { label: '退款异常', color: 'text-red-600', bg: 'bg-red-500/10' },
    cancelled: { label: '已取消', color: 'text-muted-foreground', bg: 'bg-muted' }
};

// 支付方式配置
export const paymentMethodConfig: Record<PaymentMethod, { label: string; color: string }> = {
    alipay: { label: '支付宝', color: 'text-blue-500' },
    wechat: { label: '微信', color: 'text-green-500' },
    balance: { label: '余额', color: 'text-amber-500' },
    card: { label: '卡密', color: 'text-purple-500' }
};
