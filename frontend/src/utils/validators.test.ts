/******************************************************************************
 *  File: frontend/src/utils/validators.test.ts
 *  Description: Frontend module for validators test, with helpers and types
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

import { describe, expect, it } from 'vitest'
import {
  validateConfirmPassword,
  validateEmail,
  validateNumberRange,
  validatePassword,
  validatePhone,
  validateStringLength,
  validateUrl,
  validateUsername
} from './validators'

describe('validateEmail', () => {
  it('allows empty optional email and valid addresses', () => {
    expect(validateEmail('')).toBeNull()
    expect(validateEmail('user@example.com')).toBeNull()
  })

  it('rejects malformed email addresses', () => {
    expect(validateEmail('invalid')).toBe('邮箱格式不正确')
    expect(validateEmail('user..name@example.com')).toBe('邮箱格式不正确')
    expect(validateEmail('.user@example.com')).toBe('邮箱格式不正确')
    expect(validateEmail('user@example.com.')).toBe('邮箱格式不正确')
  })

  it('rejects emails longer than 128 characters', () => {
    const email = `${'a'.repeat(120)}@example.com`
    expect(validateEmail(email)).toBe('邮箱长度不能超过128位')
  })

  it('rejects overly long malformed emails before structural validation', () => {
    const email = `user@${'domain.'.repeat(20)}@`

    expect(email.length).toBeGreaterThan(128)
    expect(validateEmail(email)).toBe('邮箱长度不能超过128位')
  })
})

describe('validateUsername', () => {
  it('accepts trimmed usernames with allowed characters', () => {
    expect(validateUsername(' user_01-qa ')).toBeNull()
  })

  it('rejects empty, short, long and invalid usernames', () => {
    expect(validateUsername('')).toBe('用户名不能为空')
    expect(validateUsername('ab')).toBe('用户名长度不能少于3位')
    expect(validateUsername('a'.repeat(21))).toBe('用户名长度不能超过20位')
    expect(validateUsername('用户名')).toBe('用户名只能包含字母、数字、下划线和中划线')
  })

  it('uses custom min and max boundaries', () => {
    expect(validateUsername('abc', 4, 8)).toBe('用户名长度不能少于4位')
    expect(validateUsername('abcdefghi', 4, 8)).toBe('用户名长度不能超过8位')
  })
})

describe('validatePassword', () => {
  it('accepts valid passwords', () => {
    expect(validatePassword('Secret123')).toBeNull()
  })

  it('rejects empty, short and overly long passwords', () => {
    expect(validatePassword('')).toBe('密码不能为空')
    expect(validatePassword('12345')).toBe('密码长度不能少于6位')
    expect(validatePassword('12345', 8)).toBe('密码长度不能少于8位')
    expect(validatePassword('a'.repeat(129))).toBe('密码长度不能超过128位')
  })
})

describe('validateConfirmPassword', () => {
  it('validates confirmation password', () => {
    expect(validateConfirmPassword('Secret123', '')).toBe('请确认密码')
    expect(validateConfirmPassword('Secret123', 'Other123')).toBe('两次输入的密码不一致')
    expect(validateConfirmPassword('Secret123', 'Secret123')).toBeNull()
  })
})

describe('validatePhone', () => {
  it('allows empty optional phone and valid mainland phone numbers', () => {
    expect(validatePhone('')).toBeNull()
    expect(validatePhone('13800000000')).toBeNull()
  })

  it('rejects invalid phone numbers', () => {
    expect(validatePhone('12800000000')).toBe('手机号格式不正确')
    expect(validatePhone('1380000000')).toBe('手机号格式不正确')
  })
})

describe('validateUrl', () => {
  it('allows empty optional URL and valid URLs', () => {
    expect(validateUrl('')).toBeNull()
    expect(validateUrl('https://HEXLM.example.com/path')).toBeNull()
  })

  it('rejects invalid URLs', () => {
    expect(validateUrl('not-a-url')).toBe('URL 格式不正确')
  })
})

describe('validateNumberRange', () => {
  it('validates numeric range boundaries', () => {
    expect(validateNumberRange(Number.NaN, 1, 10, '数量')).toBe('数量必须是数字')
    expect(validateNumberRange(0, 1, 10, '数量')).toBe('数量不能小于1')
    expect(validateNumberRange(11, 1, 10, '数量')).toBe('数量不能大于10')
    expect(validateNumberRange(10, 1, 10, '数量')).toBeNull()
  })
})

describe('validateStringLength', () => {
  it('validates trimmed string length boundaries', () => {
    expect(validateStringLength('', 2, 5, '备注')).toBe('备注不能为空')
    expect(validateStringLength(' a ', 2, 5, '备注')).toBe('备注长度不能少于2位')
    expect(validateStringLength('abcdef', 2, 5, '备注')).toBe('备注长度不能超过5位')
    expect(validateStringLength(' abc ', 2, 5, '备注')).toBeNull()
  })
})
