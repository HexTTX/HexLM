import type { MerchantConfigView, PayRefItem, PayRefWallet } from '@/types/merchantConfig'

// Fixtures for the 收款配置 tab tests: one WeChat direct config and a line that follows the defaults.
export function merchantFixture(patch: Partial<MerchantConfigView> = {}): MerchantConfigView {
  return {
    merchant_config_id: 'mc-1',
    name: '公司 A 微信',
    pay_channel: 'WeChat',
    wallet: 'WeChat',
    merchant_id: '1900000001',
    app_id: 'wx1234567890abcdef',
    verify_mode: 'PubKey',
    merchant_key_serial: '3775B6A45ACD5888',
    channel_key_id: 'PUB_KEY_ID_0114232134912410000000000000',
    channel_key: '-----BEGIN PUBLIC KEY-----\nMIIB\n-----END PUBLIC KEY-----',
    merchant_key_set: true,
    api_v3_key_set: true,
    platform_certs: [],
    is_default: false,
    status: 'Enabled',
    daily_cap_minor: null,
    test_status: 'untested',
    test_message: '',
    tested_at: null,
    used: false,
    picked_by: [],
    updated_at: '2026-10-02T12:00:00+08:00',
    ...patch,
  }
}

export function payRefWalletFixture(patch: Partial<PayRefWallet> = {}): PayRefWallet {
  return {
    picked_id: '',
    picked_name: '',
    picked_disabled: false,
    effective_id: '',
    effective_name: '',
    fallback: false,
    ...patch,
  }
}

export function payRefFixture(patch: Partial<PayRefItem> = {}): PayRefItem {
  return {
    app_id: 'Hex-5c25-e685',
    name: '绘图工坊',
    wallets: { WeChat: payRefWalletFixture(), Alipay: payRefWalletFixture() },
    ...patch,
  }
}
