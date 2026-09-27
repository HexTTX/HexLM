/******************************************************************************
 *  File: frontend/src/utils/passwordPolicy.ts
 *  Description: Frontend module for passwordPolicy, exporting accountPasswordPolicyHint, accountPasswordPolicyMessage, accountPasswordMaxLength
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-06
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

export const accountPasswordPolicyHint = '8-16 位，需包含 ASCII 大写字母、ASCII 小写字母和 ASCII 数字'
// The same rule worded to fit one line on a phone, next to its field label.
export const accountPasswordPolicyHintShort = '8-16 位，含大小写字母和数字'
export const accountPasswordPolicyMessage = '密码需为 8-16 位，且同时包含 ASCII 大写字母、ASCII 小写字母和 ASCII 数字'
export const accountPasswordMaxLength = 16
const accountPasswordMinLength = 8
const upperChars = 'ABCDEFGHJKLMNPQRSTUVWXYZ'
const lowerChars = 'abcdefghjkmnpqrstuvwxyz'
const digitChars = '23456789'
const allPasswordChars = upperChars + lowerChars + digitChars

const hasRequiredPasswordCharacters = (password: string) =>
  /[A-Z]/.test(password) && /[a-z]/.test(password) && /\d/.test(password)

export function validateAccountPassword(password: string): string {
  if (!/^.{8,16}$/.test(password)) {
    return accountPasswordPolicyMessage
  }
  if (!hasRequiredPasswordCharacters(password)) {
    return accountPasswordPolicyMessage
  }
  return ''
}

function randomIndex(length: number): number {
  const crypto = globalThis.crypto
  if (!crypto?.getRandomValues) {
    throw new Error('安全随机源不可用')
  }

  const limit = Math.floor(256 / length) * length
  const bytes = new Uint8Array(1)

  do {
    crypto.getRandomValues(bytes)
  } while (bytes[0]! >= limit)

  return bytes[0]! % length
}

function createRequiredPasswordCharacters(): string[] {
  return [
    pickRandomChar(upperChars),
    pickRandomChar(lowerChars),
    pickRandomChar(digitChars),
  ]
}

function pickRandomChar(chars: string): string {
  return chars.charAt(randomIndex(chars.length))
}

export function generateAccountPassword(length = 12): string {
  const safeLength = Math.min(Math.max(length, accountPasswordMinLength), accountPasswordMaxLength)
  const chars = createRequiredPasswordCharacters()

  while (chars.length < safeLength) {
    chars.push(pickRandomChar(allPasswordChars))
  }

  for (let i = chars.length - 1; i > 0; i -= 1) {
    const j = randomIndex(i + 1)
    const current = chars[i]!
    chars[i] = chars[j]!
    chars[j] = current
  }

  return chars.join('')
}
