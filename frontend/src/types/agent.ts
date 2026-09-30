/******************************************************************************
 *  File: frontend/src/types/agent.ts
 *  Description: Frontend module for agent, exporting AgentLevel, AgentStatus, Agent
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
 * 代理商相关类型定义
 */

import type { ProductType } from './product';
import type { CardBatchCounts } from './cardBatch';

// 代理等级
export type AgentLevel = 'gold' | 'silver' | 'bronze';

// 代理状态
export type AgentStatus = 'active' | 'inactive' | 'pending';

// 委托权限：会长放给游商代做的操作（能力格名称）
export type AgentGrant = 'UserPwdReset' | 'DogSwap' | 'OAuthUnbind';

// 委托权限开关，按"编辑代理商"弹窗里的顺序
export const AGENT_GRANT_OPTIONS: ReadonlyArray<{ value: AgentGrant; label: string }> = [
    { value: 'UserPwdReset', label: '重置口令' },
    { value: 'DogSwap', label: '挂失补发' },
    { value: 'OAuthUnbind', label: '解绑第三方' },
];

// 代理商信息
export interface Agent {
    id: string;  // UUID
    user_id: string;  // UUID
    name: string;
    contact: string;
    phone: string;
    email: string;
    level: AgentLevel;
    status: AgentStatus;
    discount_rate: number;
    balance: number;
    total_sales: number;
    total_orders: number;
    commission_rate: number;
    authorized_apps: string[];  // 存储 app_id (UUID 字符串)
    granted_cfg?: AgentGrant[];  // 委托权限，空数组表示都没开
    last_active_at?: string;
    username?: string;
    remark?: string;
    created_at: string;
    updated_at: string;
}

// 供货订单状态
export type SupplyOrderStatus = 'pending' | 'processing' | 'completed' | 'failed';
export type SupplyOrderSnapshotStatus = 'ready' | 'manual_review';
export type SupplyOrderSnapshotSource = 'self' | 'legacy_product_backfill' | 'admin_product';

// 供货订单
export interface SupplyOrder {
    id: string | number;
    order_no: string;
    app_id: string;  // UUID
    agent_id: string;  // UUID
    agent_name: string;
    product_id?: string;
    product_name: string;
    product_type: ProductType;
    time_value?: number;
    points_value?: number;
    is_permanent?: boolean;
    card_usage_type?: 'login' | 'recharge' | 'unbind';
    unbind_quota?: number;
    snapshot_status?: SupplyOrderSnapshotStatus;
    snapshot_source?: SupplyOrderSnapshotSource;
    quantity: number;
    unit_price: number;
    total_price: number;
    status: SupplyOrderStatus;
    // 铸卡所在的批次与各状态张数；还没处理的供货单为 null。卡号不在供货单里，游商按单取卡号
    batch_id: string | null;
    counts: CardBatchCounts | null;
    remark?: string;
    admin_remark?: string;
    created_at: string;
    completed_at: string | null;
}

// 提卡审计：游商在供货订单里取一次卡号记一行，只记张数，不记卡号
export interface CardFetchRecord {
    id: string;
    created_at: string;
    app_id: string;
    agent_id: string;
    agent_name: string;
    supply_order_no: string;
    batch_id: string;
    product_name: string;
    count: number;
}

// 代理等级配置
export const agentLevelConfig: Record<AgentLevel, { label: string; color: string; bg: string }> = {
    gold: { label: '金牌', color: 'text-amber-500', bg: 'bg-amber-500/10' },
    silver: { label: '银牌', color: 'text-slate-400', bg: 'bg-slate-400/10' },
    bronze: { label: '铜牌', color: 'text-orange-600', bg: 'bg-orange-500/10' }
};

// 代理状态配置
export const agentStatusConfig: Record<AgentStatus, { label: string; color: string; bg: string }> = {
    active: { label: '正常', color: 'text-green-500', bg: 'bg-green-500/10' },
    inactive: { label: '停用', color: 'text-muted-foreground', bg: 'bg-muted' },
    pending: { label: '待审核', color: 'text-amber-500', bg: 'bg-amber-500/10' }
};

// 供货订单状态配置
export const supplyOrderStatusConfig: Record<SupplyOrderStatus, { label: string; color: string; bg: string }> = {
    pending: { label: '待处理', color: 'text-amber-500', bg: 'bg-amber-500/10' },
    processing: { label: '处理中', color: 'text-blue-500', bg: 'bg-blue-500/10' },
    completed: { label: '已完成', color: 'text-green-500', bg: 'bg-green-500/10' },
    failed: { label: '失败', color: 'text-red-500', bg: 'bg-red-500/10' }
};
