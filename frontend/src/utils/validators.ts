/******************************************************************************
 *  File: frontend/src/utils/validators.ts
 *  Description: Frontend module for validators, exporting validateEmail, validateUsername, validatePassword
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
 * 通用验证工具函数
 */

/**
 * 验证邮箱格式
 * @param email 邮箱地址
 * @returns 错误信息，验证通过返回 null
 */
export function validateEmail(email: string): string | null {
  if (!email) {
    return null; // 邮箱是可选的
  }

  // 邮箱长度验证
  if (email.length > 128) {
    return '邮箱长度不能超过128位';
  }

  if (!hasValidEmailShape(email)) {
    return '邮箱格式不正确';
  }

  // 检查邮箱是否包含连续的点
  if (email.includes('..')) {
    return '邮箱格式不正确';
  }

  // 检查邮箱是否以点开头或结尾
  if (email.startsWith('.') || email.endsWith('.')) {
    return '邮箱格式不正确';
  }

  return null;
}

function hasValidEmailShape(email: string): boolean {
  const atIndex = email.indexOf('@');
  if (atIndex <= 0 || atIndex !== email.lastIndexOf('@') || /\s/.test(email)) {
    return false;
  }

  const domain = email.slice(atIndex + 1);
  const domainDotIndex = domain.lastIndexOf('.');
  return domainDotIndex > 0 && domainDotIndex < domain.length - 1;
}

/**
 * 验证用户名格式
 * @param username 用户名
 * @param min 最小长度
 * @param max 最大长度
 * @returns 错误信息，验证通过返回 null
 */
export function validateUsername(username: string, min = 3, max = 20): string | null {
  if (!username || !username.trim()) {
    return '用户名不能为空';
  }

  const trimmed = username.trim();

  if (trimmed.length < min) {
    return `用户名长度不能少于${min}位`;
  }

  if (trimmed.length > max) {
    return `用户名长度不能超过${max}位`;
  }

  // 用户名只能包含字母、数字、下划线、中划线
  const regex = /^[a-zA-Z0-9_-]+$/;
  if (!regex.test(trimmed)) {
    return '用户名只能包含字母、数字、下划线和中划线';
  }

  return null;
}

/**
 * 验证密码强度
 * @param password 密码
 * @param min 最小长度
 * @returns 错误信息，验证通过返回 null
 */
export function validatePassword(password: string, min = 6): string | null {
  if (!password) {
    return '密码不能为空';
  }

  if (password.length < min) {
    return `密码长度不能少于${min}位`;
  }

  if (password.length > 128) {
    return '密码长度不能超过128位';
  }

  return null;
}

/**
 * 验证确认密码
 * @param password 原密码
 * @param confirmPassword 确认密码
 * @returns 错误信息，验证通过返回 null
 */
export function validateConfirmPassword(password: string, confirmPassword: string): string | null {
  if (!confirmPassword) {
    return '请确认密码';
  }

  if (password !== confirmPassword) {
    return '两次输入的密码不一致';
  }

  return null;
}

/**
 * 验证手机号格式
 * @param phone 手机号
 * @returns 错误信息，验证通过返回 null
 */
export function validatePhone(phone: string): string | null {
  if (!phone) {
    return null; // 手机号是可选的
  }

  // 中国大陆手机号验证
  const regex = /^1[3-9]\d{9}$/;
  if (!regex.test(phone)) {
    return '手机号格式不正确';
  }

  return null;
}

/**
 * 验证 URL 格式
 * @param url URL 地址
 * @returns 错误信息，验证通过返回 null
 */
export function validateUrl(url: string): string | null {
  if (!url) {
    return null; // URL 是可选的
  }

  try {
    new URL(url);
    return null;
  } catch {
    return 'URL 格式不正确';
  }
}

/**
 * 验证数字范围
 * @param value 数字值
 * @param min 最小值
 * @param max 最大值
 * @param fieldName 字段名称
 * @returns 错误信息，验证通过返回 null
 */
export function validateNumberRange(value: number, min: number, max: number, fieldName: string): string | null {
  if (Number.isNaN(value)) {
    return `${fieldName}必须是数字`;
  }

  if (value < min) {
    return `${fieldName}不能小于${min}`;
  }

  if (value > max) {
    return `${fieldName}不能大于${max}`;
  }

  return null;
}

/**
 * 验证字符串长度
 * @param value 字符串值
 * @param min 最小长度
 * @param max 最大长度
 * @param fieldName 字段名称
 * @returns 错误信息，验证通过返回 null
 */
export function validateStringLength(value: string, min: number, max: number, fieldName: string): string | null {
  if (!value) {
    return `${fieldName}不能为空`;
  }

  const length = value.trim().length;

  if (length < min) {
    return `${fieldName}长度不能少于${min}位`;
  }

  if (length > max) {
    return `${fieldName}长度不能超过${max}位`;
  }

  return null;
}
