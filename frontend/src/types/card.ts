/******************************************************************************
 *  File: frontend/src/types/card.ts
 *  Description: Frontend module for card, exporting CardStatus, CardUsageType, Card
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
 * 卡密相关类型定义
 */

// 卡密状态
export type CardStatus = 'unused' | 'bound' | 'recharged' | 'expired' | 'disabled';

export type CardUsageType = 'login' | 'recharge' | 'unbind';

// 卡密信息
export interface Card {
    id: string;  // UUID
    app_id: string;
    code: string;
    type: string;
    usage_type?: CardUsageType;
    status: CardStatus;
    time_value: number;
    points_value: number;
    is_permanent?: boolean;
    is_unlimited_points?: boolean;
    unbind_quota: number;
    used_by?: string;
    used_by_name?: string;
    used_at?: string;
    created_at: string;
    updated_at: string;
    expires_at?: string;
    batch_no?: string;
    source?: string;
    is_code_masked?: boolean;
    order_no?: string;
    delivered_at?: string;
    remark?: string;
    disabled_at?: string; // 禁用时间
    disabled_reason?: string; // 禁用原因
}

// 卡密类型配置
export interface CardType {
    value: string;
    label: string;
    time: number;
    points: number;
}

// 预设卡密类型
export const cardTypes: CardType[] = [
    { value: 'trial', label: '体验卡', time: 1440, points: 10 },
    { value: 'week', label: '周卡', time: 10080, points: 0 },
    { value: 'month', label: '月卡', time: 43200, points: 0 },
    { value: 'quarter', label: '季卡', time: 129600, points: 0 },
    { value: 'year', label: '年卡', time: 525600, points: 500 },
    { value: 'points_100', label: '100点数', time: 0, points: 100 },
    { value: 'points_500', label: '500点数', time: 0, points: 500 }
];

// 卡密状态配置
export const cardStatusConfig: Record<CardStatus, { label: string; color: string; bg: string }> = {
    unused: { label: '未使用', color: 'text-green-600', bg: 'bg-green-500/10' },
    bound: { label: '已绑定', color: 'text-blue-600', bg: 'bg-blue-500/10' },
    recharged: { label: '已充值', color: 'text-purple-600', bg: 'bg-purple-500/10' },
    expired: { label: '已过期', color: 'text-muted-foreground', bg: 'bg-muted' },
    disabled: { label: '已禁用', color: 'text-red-600', bg: 'bg-red-500/10' }
};
