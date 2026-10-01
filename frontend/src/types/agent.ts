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
    commission_rate: number;
    authorized_apps: string[];  // 存储 app_id (UUID 字符串)
    granted_cfg?: AgentGrant[];  // 委托权限，空数组表示都没开
    last_active_at?: string;
    username?: string;
    remark?: string;
    created_at: string;
    updated_at: string;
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
