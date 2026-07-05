export const accountPasswordPolicyHint = '8-16 位，需包含大写字母、小写字母和数字'
export const accountPasswordPolicyMessage = '密码需为 8-16 位，且同时包含大写字母、小写字母和数字'
export const accountPasswordMaxLength = 16

export function validateAccountPassword(password: string): string {
  if (!/^.{8,16}$/.test(password)) {
    return accountPasswordPolicyMessage
  }
  if (!/[A-Z]/.test(password) || !/[a-z]/.test(password) || !/[0-9]/.test(password)) {
    return accountPasswordPolicyMessage
  }
  return ''
}
