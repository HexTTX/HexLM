/** Channels a merchant config talks to: two direct channels and the YunGouOS aggregator. */
export type PayChannel = 'WeChat' | 'Alipay' | 'Aggregator';

/** Wallets a buyer pays with. A direct channel's wallet is the channel itself. */
export type PayWallet = 'WeChat' | 'Alipay';

/** How WeChat Pay replies are verified; empty for the other channels. */
export type WeChatVerifyMode = 'PubKey' | 'PlatformCert';

export type MerchantStatus = 'Enabled' | 'Disabled';

export type MerchantTestStatus = 'untested' | 'pass' | 'fail';

export const PAY_CHANNELS: readonly PayChannel[] = ['WeChat', 'Alipay', 'Aggregator'];

export const PAY_WALLETS: readonly PayWallet[] = ['WeChat', 'Alipay'];

export const PAY_CHANNEL_LABELS: Record<PayChannel, string> = {
    WeChat: '微信直连',
    Alipay: '支付宝直连',
    Aggregator: '云购聚合',
};

export const PAY_WALLET_LABELS: Record<PayWallet, string> = {
    WeChat: '微信',
    Alipay: '支付宝',
};

export const WECHAT_VERIFY_MODE_LABELS: Record<WeChatVerifyMode, string> = {
    PubKey: '微信支付公钥',
    PlatformCert: '平台证书',
};

// Names are counted in characters, not bytes, like the server does.
export const MERCHANT_NAME_MAX_CHARS = 30;

export const WECHAT_API_V3_KEY_LENGTH = 32;

export const WECHAT_PUB_KEY_ID_PREFIX = 'PUB_KEY_ID_';

export interface MerchantPlatformCert {
    serial_no: string;
    expire_at: string;
}

export interface MerchantLineRef {
    app_id: string;
    name: string;
}

/** One merchant config as `GET /system/merchant-configs` returns it; secrets are never sent back. */
export interface MerchantConfigView {
    merchant_config_id: string;
    name: string;
    pay_channel: PayChannel;
    wallet: PayWallet;
    merchant_id: string;
    app_id: string;  // Empty for the aggregator
    verify_mode: WeChatVerifyMode | '';
    merchant_key_serial: string;
    channel_key_id: string;
    // Only public keys come back: the WeChat Pay public key and the Alipay public key
    channel_key: string;
    merchant_key_set: boolean;
    api_v3_key_set: boolean;
    platform_certs: MerchantPlatformCert[];
    is_default: boolean;
    status: MerchantStatus;
    daily_cap_minor: number | null;  // Unit: fen; null means no cap
    test_status: MerchantTestStatus;
    test_message: string;
    tested_at: string | null;
    // The config has taken money; with picked_by it decides whether the config can be deleted
    used: boolean;
    picked_by: MerchantLineRef[];
    updated_at: string;
}

export interface MerchantConfigListResponse {
    items: MerchantConfigView[];
    max_name_chars: number;
}

/** Fields both creating and editing send; empty secrets keep the stored ones on edit. */
export interface MerchantConfigUpdateBody {
    name: string;
    merchant_key: string;
    merchant_key_serial: string;
    api_v3_key: string;
    verify_mode: WeChatVerifyMode | '';
    channel_key_id: string;
    channel_key: string;
    daily_cap_minor: number | null;  // Unit: fen
    is_default: boolean;
    enabled: boolean;
}

/** Creating also fixes the channel, the wallet and the merchant's own IDs, which never change later. */
export interface MerchantConfigCreateBody extends MerchantConfigUpdateBody {
    pay_channel: PayChannel;
    wallet: PayWallet;
    merchant_id: string;
    app_id: string;
}

/** What one wallet of a line picks and what an order would use right now. */
export interface PayRefWallet {
    picked_id: string;  // Empty means the line follows the default
    picked_name: string;
    picked_disabled: boolean;
    effective_id: string;  // Empty means this wallet cannot be collected
    effective_name: string;
    fallback: boolean;
}

export interface PayRefItem {
    app_id: string;
    name: string;
    wallets: Record<PayWallet, PayRefWallet>;
}

export interface PayRefListResponse {
    items: PayRefItem[];
}
