import type { Component } from 'vue';
import { MessageCircle, Wallet } from 'lucide-vue-next';
import { formatFen } from '@/types/pricing';
import {
    PAY_WALLETS,
    PAY_WALLET_LABELS,
    type MerchantConfigUpdateBody,
    type MerchantConfigView,
    type PayWallet,
} from '@/types/merchantConfig';
import { formatDateTime } from '@/utils/formatters';

// Wallet icons are plain glyphs in the theme color; brand colors would not follow the twenty themes.
export const PAY_WALLET_ICONS: Record<PayWallet, Component> = {
    WeChat: MessageCircle,
    Alipay: Wallet,
};

export interface MerchantWalletGroup {
    wallet: PayWallet;
    label: string;
    items: MerchantConfigView[];
}

const isDirect = (config: MerchantConfigView) => config.pay_channel !== 'Aggregator';

// Inside a wallet, direct configs come before the aggregator, then by name.
export function compareMerchantConfigs(a: MerchantConfigView, b: MerchantConfigView): number {
    if (isDirect(a) !== isDirect(b)) return isDirect(a) ? -1 : 1;
    return a.name.localeCompare(b.name, 'zh-Hans-CN');
}

// Both wallets always get a group, so a wallet nobody set up still says so in the list.
export function groupMerchantConfigs(items: MerchantConfigView[]): MerchantWalletGroup[] {
    return PAY_WALLETS.map(wallet => ({
        wallet,
        label: PAY_WALLET_LABELS[wallet],
        items: items.filter(item => item.wallet === wallet).sort(compareMerchantConfigs),
    }));
}

export function merchantDailyCapText(minor: number | null): string {
    return minor === null ? '不限' : `每天 ${formatFen(minor)}`;
}

// Configs that took money or that a line picks stay for the records; they can only be disabled.
export const MERCHANT_DELETE_BLOCKED = '收过款或被线挑着，只能停用';

export function merchantDeletable(config: MerchantConfigView): boolean {
    return !config.used && config.picked_by.length === 0;
}

export const MERCHANT_DEFAULT_BLOCKED = '停用的不能设为默认';

export type MerchantTestTone = 'success' | 'destructive' | 'muted';

export interface MerchantTestResult {
    label: string;
    tone: MerchantTestTone;
    // Hover text: when the test ran and, for a failure, why; empty for a config never tested.
    detail: string;
}

export function merchantTestResult(config: MerchantConfigView): MerchantTestResult {
    const at = config.tested_at ? `测于 ${formatDateTime(config.tested_at)}` : '';
    if (config.test_status === 'pass') return { label: '通过', tone: 'success', detail: at };
    if (config.test_status === 'fail') {
        const reason = config.test_message.trim();
        return { label: '失败', tone: 'destructive', detail: [at, reason].filter(Boolean).join('：') };
    }
    return { label: '未测', tone: 'muted', detail: '' };
}

// What "按默认" falls to for a wallet: the enabled direct default, else the enabled aggregator default.
export function merchantDefaultFor(configs: MerchantConfigView[], wallet: PayWallet): MerchantConfigView | null {
    const defaults = configs.filter(config => config.wallet === wallet && config.is_default && config.status === 'Enabled');
    return defaults.find(isDirect) ?? defaults.find(config => !isDirect(config)) ?? null;
}

// The edit body that keeps a config as it is apart from the patched fields. Empty secrets keep the
// stored ones and unchanged keys skip the server's retest.
export function merchantUpdateBody(config: MerchantConfigView, patch: Partial<MerchantConfigUpdateBody> = {}): MerchantConfigUpdateBody {
    return {
        name: config.name,
        merchant_key: '',
        merchant_key_serial: config.merchant_key_serial,
        api_v3_key: '',
        verify_mode: config.verify_mode,
        channel_key_id: config.channel_key_id,
        channel_key: config.channel_key,
        daily_cap_minor: config.daily_cap_minor,
        is_default: config.is_default,
        enabled: config.status === 'Enabled',
        ...patch,
    };
}

// Enabled configs a line can pick for a wallet, in list order.
export function merchantPickable(configs: MerchantConfigView[], wallet: PayWallet): MerchantConfigView[] {
    return configs.filter(config => config.wallet === wallet && config.status === 'Enabled').sort(compareMerchantConfigs);
}
