/******************************************************************************
 *  File: frontend/src/types/user.ts
 *  Description: Frontend module for user, exporting UserStatus, User, LicenseUser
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
 * 用户相关类型定义
 */

// 用户状态
export type UserStatus = 'active' | 'expired' | 'banned' | 'frozen' | 'hidden' | 'locked';

// 用户信息
export interface User {
    id: string;  // UUID
    username: string;
    email: string;
    password_hash?: string;
    role: string;
    last_login_at?: string;
    created_at: string;
    updated_at: string;
}

// 授权用户信息
export interface LicenseUser {
    id: string;  // UUID
    app_id: string;
    agent_id?: string;
    username: string;
    password_hash?: string;
    email?: string;
    phone?: string;
    status: UserStatus;
    vip_level: number;
    balance_time: number; // 剩余时间(分钟)
    balance_points: number;
    is_permanent?: boolean;
    is_unlimited_points?: boolean;
    device_id?: string;
    unbind_quota: number;
    unbind_count_today: number;
    admin_unbind_count?: number;
    last_unbind_at?: string;
    login_count: number;
    login_fail_count: number;
    locked_until?: string;
    last_login_at?: string;
    last_login_ip?: string;
    last_login_location?: string;
    last_login_carrier?: string;
    current_session_ip?: string;
    current_session_location?: string;
    current_session_carrier?: string;
    trial_used: boolean;
    created_at: string;
    updated_at: string;
    frozen_at?: string; // 冻结时间
    frozen_reason?: string; // 冻结原因
}

// 用户会话
export interface Session {
    session_id: string;  // UUID
    app_id: string;
    user_id: string;
    session_token: string;
    device_id?: string;
    device_info?: string;
    ip?: string;
    user_agent?: string;
    last_heartbeat_at: string;
    status: 'online' | 'idle' | 'offline';
    created_at: string;
    updated_at: string;
    device_name?: string;
    location?: string;
    login_time?: string;
    last_active?: string;
    client_version?: string;
}

// 用户密保问题
export interface UserSecurityQuestion {
    id: string;  // UUID
    user_id: string;
    app_id: string;
    question_id: number;
    question: string;
    answer_hash?: string;
    salt?: string;
    created_at: string;
    updated_at: string;
}

// 密保问题日志
export interface SecurityQuestionLog {
    log_id: string;  // UUID
    user_id: string;
    app_id: string;
    action: 'set' | 'verify' | 'reset';
    question_id?: number;
    success: boolean;
    ip?: string;
    user_agent?: string;
    created_at: string;
}

// 密保问题请求
export interface SecurityQuestionRequest {
    question_id: number;
    answer: string;
}

// 设置密保问题请求
export interface SetSecurityQuestionsRequest {
    questions: SecurityQuestionRequest[];
}

// 验证密保问题请求
export interface VerifySecurityQuestionsRequest {
    answers: SecurityQuestionRequest[];
}

// 用户状态配置
export const userStatusConfig: Record<UserStatus, { label: string; color: string; bg: string; border?: string }> = {
    active: { label: '正常', color: 'text-green-600', bg: 'bg-green-500/10', border: 'border-green-500/30' },
    expired: { label: '过期', color: 'text-amber-600', bg: 'bg-amber-500/10', border: 'border-amber-500/30' },
    banned: { label: '封禁', color: 'text-red-600', bg: 'bg-red-500/10', border: 'border-red-500/30' },
    frozen: { label: '冻结', color: 'text-blue-600', bg: 'bg-blue-500/10', border: 'border-blue-500/30' },
    hidden: { label: '已隐藏', color: 'text-zinc-500', bg: 'bg-zinc-500/10', border: 'border-zinc-500/30' },
    locked: { label: '锁定', color: 'text-sky-600', bg: 'bg-sky-500/10', border: 'border-sky-500/30' }
};

// VIP等级标签
export const vipLabels = ['普通用户', '基础会员', '高级会员', 'VIP会员'];
