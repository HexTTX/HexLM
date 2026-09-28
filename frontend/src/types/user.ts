/******************************************************************************
 *  File: frontend/src/types/user.ts
 *  Description: Frontend module for user, exporting User, Session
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
