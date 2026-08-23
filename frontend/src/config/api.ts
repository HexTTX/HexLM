/******************************************************************************
 *  File: frontend/src/config/api.ts
 *  Description: Frontend module for API, exporting API_VERSION, API_BASE_URL, getApiBaseUrl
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
 * API 配置
 * 用于管理API版本和基础URL
 */

// API版本配置
export const API_VERSION = 'v1' as const;

// API基础URL配置
export const API_BASE_URL = {
  // 开发环境 - 使用空字符串，通过Vite代理
  development: '',
  // 生产环境
  production: '',
} as const;

// 获取当前环境的API基础URL
export const getApiBaseUrl = (): string => {
  return API_BASE_URL.development;
};

// 获取完整的API基础URL（包含版本号）
export const getApiBaseUrlWithVersion = (): string => {
  return `${getApiBaseUrl()}/api/${API_VERSION}`;
};

// API路径配置（用于特殊路径，如auth、docs等）
export const API_PATHS = {
  // 认证相关（不需要版本号）
  auth: '/auth',
  // 文档相关（不需要版本号）
  docs: '/api/docs',
  // 客户端API（不需要版本号）
  client: '/client',
} as const;