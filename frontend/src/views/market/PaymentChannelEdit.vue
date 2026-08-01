<script setup lang="ts">
import { ref, computed, watch, onMounted, type Component } from 'vue';
import { useRouter, useRoute } from 'vue-router';
import api from '@/lib/axios';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Button, StableTooltipButton, TooltipButton } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Separator } from '@/components/ui/separator';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import HexLMBrandMark from '@/components/HexLMBrandMark.vue';
import {
    QrCode, Wallet, Landmark, Coins, CreditCard, UserCheck,
    ArrowLeft, Save, TestTube2, Lightbulb, Shield, Eye, EyeOff,
    Loader2, Copy, RefreshCw, ChevronLeft, ChevronRight, ShieldCheck, AlertTriangle, Trash2
} from 'lucide-vue-next';
import { cn } from '@/lib/utils';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import { useToast } from '@/composables/useToast';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { getErrorMessage } from '@/utils/errors';

const router = useRouter();
const route = useRoute();
const toast = useToast();
const paymentChannelEditScrollbarAlignment = useScrollbarContentAlignment();

type PaymentConfig = Record<string, unknown>;

function isPaymentConfig(value: unknown): value is PaymentConfig {
    return typeof value === 'object'
        && value !== null
        && !Array.isArray(value);
}

function parsePaymentConfig(value: unknown): PaymentConfig {
    if (typeof value === 'string') {
        try {
            const parsed = JSON.parse(value);
            return isPaymentConfig(parsed) ? parsed : {};
        } catch {
            return {};
        }
    }

    return isPaymentConfig(value) ? value : {};
}

// 渠道类型配置
const channelTypes: Record<string, { name: string; icon: Component; color: string; bg: string; description: string }> = {
    wechat: { name: '微信支付', icon: QrCode, color: 'text-green-500', bg: 'bg-green-500/10', description: '微信扫码、JSAPI、H5、小程序支付' },
    alipay: { name: '支付宝', icon: Wallet, color: 'text-blue-500', bg: 'bg-blue-500/10', description: '支付宝扫码、网页、APP支付' },
    unionpay: { name: '云闪付', icon: Landmark, color: 'text-red-500', bg: 'bg-red-500/10', description: '银联快捷支付，手续费低' },
    usdt: { name: 'USDT', icon: Coins, color: 'text-amber-500', bg: 'bg-amber-500/10', description: 'TRC20/ERC20加密货币' },
    card: { name: '卡密支付', icon: CreditCard, color: 'text-purple-500', bg: 'bg-purple-500/10', description: '预购卡密支付，无手续费' },
    manual: { name: '人工收款', icon: UserCheck, color: 'text-cyan-500', bg: 'bg-cyan-500/10', description: '客服确认后手动发货' }
};

const currentChannelId = ref('');
const loading = ref(false);
const saving = ref(false);
const testing = ref(false);
const deleting = ref(false);
const showSecrets = ref<Record<string, boolean>>({});
const deleteDialogOpen = ref(false);
const getSecretFieldAttrs = (key: string) => isSensitiveField(key)
    ? {
        type: showSecrets.value[key] ? 'text' : 'password',
        autocomplete: 'off',
        spellcheck: 'false',
        'data-lpignore': 'true',
        'data-1p-ignore': 'true'
    }
    : {
        type: 'text',
        autocomplete: 'off'
    };

// 平台证书状态
const certStatus = ref<{
    loading: boolean;
    certs: Array<{
        serial_no: string;
        effective_at: string;
        expire_at: string;
        is_expired: boolean;
        days_until_expiry: number;
        downloaded_at: string;
    }>;
    has_valid_cert: boolean;
}>({ loading: false, certs: [], has_valid_cert: true });

// 加载证书状态
const loadCertStatus = async () => {
    if (form.value.code !== 'wxpay' && form.value.code !== 'wechat') return;
    
    certStatus.value.loading = true;
    try {
        const res = await api.get(`/payment/channels/${currentChannelId.value}/certs`);
        certStatus.value = {
            loading: false,
            certs: res.data.certs || [],
            has_valid_cert: res.data.has_valid_cert ?? true
        };
    } catch (e) {
        certStatus.value.loading = false;
    }
};

// 刷新证书
const refreshingCerts = ref(false);
const refreshCerts = async () => {
    refreshingCerts.value = true;
    toast.processing('正在刷新证书...');
    try {
        await api.post(`/payment/channels/${currentChannelId.value}/certs/refresh`);
        toast.success('证书刷新已提交，请稍后查看状态');
        // 3秒后重新加载状态
        setTimeout(loadCertStatus, 3000);
    } catch (e: unknown) {
        toast.error(getErrorMessage(e, '刷新失败'));
    } finally {
        refreshingCerts.value = false;
    }
};

// 表单数据
const form = ref({
    name: '', code: '', type: 'online', icon: '', status: 'active', remark: '',
    fee_rate: 0, fixed_fee: 0, min_amount: 1, max_amount: 50000,
    daily_limit: 0,
    config: {} as PaymentConfig
});

// 加载当前渠道详情
const loadChannel = async (id: string) => {
    loading.value = true;
    try {
        const res = await api.get(`/payment/channels/${id}`);
        const channel = res.data;
        form.value = {
            name: channel.name || '',
            code: channel.code || '',
            type: channel.type || 'online',
            icon: channel.icon || '',
            status: channel.status || 'active',
            remark: channel.remark || '',
            fee_rate: channel.fee_rate || 0,
            fixed_fee: channel.fixed_fee || 0,
            min_amount: channel.min_amount || 1,
            max_amount: channel.max_amount || 50000,
            daily_limit: Number(parsePaymentConfig(channel.config).channel_daily_limit || channel.daily_limit || 0),
            config: parsePaymentConfig(channel.config)
        };
        currentChannelId.value = id;
        // 加载证书状态（仅微信支付）
        loadCertStatus();
    } catch (e: unknown) {
        toast.error(getErrorMessage(e, '加载渠道详情失败'));
    } finally {
        loading.value = false;
    }
};

const toggleSecret = (key: string) => { showSecrets.value[key] = !showSecrets.value[key]; };
const copyText = (text: string) => { navigator.clipboard.writeText(text); toast.success('已复制'); };

const getConfigInputValue = (key: string): string | number => {
    const value = form.value.config[key];
    if (typeof value === 'boolean') return String(value);
    return typeof value === 'string' || typeof value === 'number' ? value : '';
};

const paymentChannelConfigInputId = (key: string) =>
    `payment-channel-config-${key.replace(/[^a-zA-Z0-9]+/g, '-')}`;

const setConfigInputValue = (key: string, value: string | number) => {
    const current = form.value.config[key];
    form.value.config[key] = typeof current === 'boolean' ? value === 'true' : value;
};

const isEditableConfigValue = (value: unknown): value is string | number | boolean => {
    return ['string', 'number', 'boolean'].includes(typeof value);
};

const editableConfigEntries = computed(() => Object.entries(form.value.config)
    .filter(([, value]) => isEditableConfigValue(value))
    .map(([key, value]) => ({ key, value })));

const structuredConfigEntries = computed(() => Object.entries(form.value.config)
    .filter(([, value]) => !isEditableConfigValue(value))
    .map(([key, value]) => ({ key, value })));

const structuredConfigValue = (value: unknown) => JSON.stringify(value, null, 2);

const autoFillNotifyUrl = () => {
    const base = window.location.origin;
    const code = form.value.code;
    if (code === 'wechat') form.value.config.wechat_notify_url = `${base}/payment/callback/wxpay`;
    if (code === 'alipay') { form.value.config.alipay_notify_url = `${base}/payment/callback/alipay`; form.value.config.alipay_return_url = `${base}/payment/result`; }
    if (code === 'unionpay') form.value.config.unionpay_notify_url = `${base}/payment/callback/unionpay`;
    toast.info('已自动填充回调地址');
};

const testConnection = async () => {
    testing.value = true;
    toast.processing(`正在测试 ${form.value.name}...`);
    try {
        const res = await api.post(`/payment/channels/${currentChannelId.value}/test`);
        if (res.data?.success === false) {
            toast.error(res.data.message || '测试失败');
            return;
        }
        toast.success('连接测试成功');
    } catch (e: unknown) { toast.error(getErrorMessage(e, '测试失败')); }
    finally { testing.value = false; }
};

const deleteChannel = async () => {
    if (!currentChannelId.value || deleting.value) return;

    deleting.value = true;
    try {
        await api.delete(`/payment/channels/${currentChannelId.value}`);
        toast.deleted(`${form.value.name}已删除`);
        deleteDialogOpen.value = false;
        router.push('/market/payment');
    } catch (e: unknown) {
        toast.error(getErrorMessage(e, '删除失败'));
    } finally {
        deleting.value = false;
    }
};

const saveChannel = async () => {
    if (!form.value.name.trim()) { toast.warning('请输入渠道名称'); return; }
    saving.value = true;
    try {
        form.value.config.channel_daily_limit = form.value.daily_limit;
        await api.put(`/payment/channels/${currentChannelId.value}`, {
            name: form.value.name,
            remark: form.value.remark,
            status: form.value.status,
            fee_rate: form.value.fee_rate,
            fixed_fee: form.value.fixed_fee,
            min_amount: form.value.min_amount,
            max_amount: form.value.max_amount,
            config: JSON.stringify(form.value.config)
        });
        toast.success('保存成功');
    } catch (e: unknown) { toast.error(getErrorMessage(e, '保存失败')); }
    finally { saving.value = false; }
};

// 配置项标签映射
const configLabels: Record<string, string> = {
    wechat_app_id: '应用ID', wechat_mch_id: '商户号', wechat_api_key: 'API密钥', wechat_api_v3_key: 'APIv3密钥',
    wechat_cert_serial: '证书序列号', wechat_private_key: '商户私钥', wechat_notify_url: '支付回调地址',
    alipay_app_id: '应用ID', alipay_pid: '合作者ID', alipay_public_key: '支付宝公钥', alipay_private_key: '应用私钥',
    alipay_notify_url: '异步通知地址', alipay_return_url: '同步跳转地址',
    unionpay_mer_id: '商户号', unionpay_term_id: '终端号', unionpay_md5_key: 'MD5密钥',
    unionpay_cert_path: '证书路径', unionpay_notify_url: '回调地址',
    usdt_wallet_address: '收款钱包地址', usdt_network: '网络类型', usdt_exchange_rate_api: '汇率API地址',
    usdt_auto_verify: '自动验证到账', usdt_confirm_blocks: '确认区块数',
    card_types: '支持的卡密类型', card_prefix: '卡密前缀',
    manual_contact_qq: '联系QQ', manual_contact_wechat: '联系微信', manual_approval_timeout: '审批超时时间'
};

// 判断是否为敏感字段
const isSensitiveField = (key: string) => {
    const normalized = key.toLowerCase();
    return normalized.includes('key') ||
        normalized.includes('private') ||
        normalized.includes('secret') ||
        normalized.includes('token') ||
        normalized.includes('password');
};

// 当前渠道类型配置
const currentChannelType = computed(() => channelTypes[form.value.code] || null);

// 提示信息
const tips: Record<string, string[]> = {
    wechat: ['需要企业资质，在微信商户平台申请', 'API密钥在商户平台-账户中心-API安全设置', 'V3密钥用于新版接口，建议配置', '回调地址需HTTPS且在白名单中'],
    alipay: ['需要企业开发者账号', '使用RSA2签名，密钥2048位', '公钥需上传到开放平台', '异步通知需公网可访问'],
    unionpay: ['需要银联商户认证', '测试/生产环境配置不同', '证书妥善保管勿泄露', '手续费约0.38%'],
    usdt: ['TRC20手续费低确认快', 'ERC20安全性高Gas费高', '建议配置汇率API', '地址核对仔细，转错无法找回'],
    card: ['无需对接第三方', '确保卡密库存充足', '可设置卡密类型前缀'],
    manual: ['适合大额或特殊订单', '设置合理审批超时', '留多种联系方式']
};
const currentTips = computed(() => tips[form.value.code] || []);
const tipsDialog = ref({ open: false, index: 0 });
const showTips = () => { if (currentTips.value.length) { tipsDialog.value = { open: true, index: 0 }; } };

onMounted(async () => {
    const id = route.params.id as string;
    if (id) {
        await loadChannel(id);
    }
});

// 监听路由变化
watch(() => route.params.id, (newId) => {
    if (newId) {
        loadChannel(newId as string);
    }
});
</script>

<template>
    <div class="flex flex-col h-full">
        <div :ref="paymentChannelEditScrollbarAlignment.setScrollContainer" data-testid="payment-channel-edit-page" class="flex-1 overflow-y-auto p-3 md:p-4 animate-in fade-in duration-300">
            <div :ref="paymentChannelEditScrollbarAlignment.setContentContainer" data-testid="payment-channel-edit-content" class="space-y-3 md:space-y-4">
            <!-- 渠道类型显示 -->
            <Card class="app-content-panel shadow-none border-muted">
                <CardContent class="p-4">
                    <div class="flex items-center justify-between">
                        <div class="flex items-center space-x-3">
                            <div v-if="currentChannelType" :class="cn('p-2.5 rounded-xl', currentChannelType.bg)">
                                <component :is="currentChannelType.icon" :class="cn('w-5 h-5', currentChannelType.color)" />
                            </div>
                            <div>
                                <h3 class="font-bold">{{ currentChannelType?.name || '加载中...' }}</h3>
                                <p class="text-xs text-muted-foreground">{{ currentChannelType?.description }}</p>
                            </div>
                        </div>
                        <div class="flex items-center gap-2">
                            <Button
                                variant="outline"
                                size="sm"
                                class="h-8 text-xs text-destructive border-destructive/30 hover:bg-destructive/5 hover:text-destructive"
                                @click="deleteDialogOpen = true"
                            >
                                <Trash2 class="w-3.5 h-3.5 mr-1.5" />
                                删除渠道
                            </Button>
                            <Lightbulb v-if="currentTips.length" @click="showTips" class="w-4 h-4 text-amber-400/60 hover:text-amber-400 cursor-pointer" />
                        </div>
                    </div>
                </CardContent>
            </Card>

            <!-- 基本配置 -->
            <Card class="app-content-panel shadow-none border-muted">
                <CardContent class="p-4">
                    <div class="flex items-center space-x-2 mb-4">
                        <div class="w-6 h-6 rounded-full bg-primary text-primary-foreground flex items-center justify-center text-xs font-bold">1</div>
                        <span class="font-bold">基本配置</span>
                    </div>
                    <div class="space-y-3">
                        <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6">
                            <div class="grid gap-3 md:grid-cols-2">
                                <div class="space-y-1.5">
                                    <Label for="payment-channel-name" class="text-xs font-bold opacity-70 uppercase">渠道名称</Label>
                                    <Input id="payment-channel-name" v-model="form.name" placeholder="如：微信支付-主账户" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                                </div>
                                <div class="space-y-1.5">
                                    <Label for="payment-channel-remark" class="text-xs font-bold opacity-70 uppercase">备注说明</Label>
                                    <Input id="payment-channel-remark" v-model="form.remark" placeholder="用于区分同类渠道" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                                </div>
                                <fieldset data-testid="payment-channel-status-group" class="space-y-1.5 md:col-span-2">
                                    <legend class="text-xs font-bold opacity-70 uppercase">运行状态</legend>
                                    <div class="flex flex-wrap gap-2">
                                        <label for="payment-channel-status-testing"
                                            :class="cn(
                                                'flex cursor-pointer items-center gap-2 rounded-md border px-3 py-2 text-sm transition-colors',
                                                form.status === 'testing'
                                                    ? 'border-amber-500/40 bg-amber-500/10 text-amber-600 dark:text-amber-400'
                                                    : 'border-border/60 bg-background/70 hover:border-primary/30'
                                            )"
                                        >
                                            <input id="payment-channel-status-testing" type="radio" v-model="form.status" value="testing" class="accent-amber-500" />
                                            <span>测试模式</span>
                                        </label>
                                        <label for="payment-channel-status-active"
                                            :class="cn(
                                                'flex cursor-pointer items-center gap-2 rounded-md border px-3 py-2 text-sm transition-colors',
                                                form.status === 'active'
                                                    ? 'border-green-500/40 bg-green-500/10 text-green-600 dark:text-green-400'
                                                    : 'border-border/60 bg-background/70 hover:border-primary/30'
                                            )"
                                        >
                                            <input id="payment-channel-status-active" type="radio" v-model="form.status" value="active" class="accent-green-500" />
                                            <span>正式启用</span>
                                        </label>
                                        <label for="payment-channel-status-inactive"
                                            :class="cn(
                                                'flex cursor-pointer items-center gap-2 rounded-md border px-3 py-2 text-sm transition-colors',
                                                form.status === 'inactive'
                                                    ? 'border-red-500/40 bg-red-500/10 text-red-600 dark:text-red-400'
                                                    : 'border-border/60 bg-background/70 hover:border-primary/30'
                                            )"
                                        >
                                            <input id="payment-channel-status-inactive" type="radio" v-model="form.status" value="inactive" class="accent-red-500" />
                                            <span>已禁用</span>
                                        </label>
                                    </div>
                                </fieldset>
                            </div>
                            <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
                                渠道信息
                            </span>
                        </div>

                        <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6">
                            <div class="grid gap-3 md:grid-cols-2">
                                <div class="space-y-1.5">
                                    <Label for="payment-channel-fee-rate" class="text-xs font-bold opacity-70 uppercase">手续费率 (%)</Label>
                                    <Input id="payment-channel-fee-rate" type="number" v-model.number="form.fee_rate" step="0.01" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                                </div>
                                <div class="space-y-1.5">
                                    <Label for="payment-channel-fixed-fee" class="text-xs font-bold opacity-70 uppercase">固定手续费 (¥)</Label>
                                    <Input id="payment-channel-fixed-fee" type="number" v-model.number="form.fixed_fee" step="0.1" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                                </div>
                                <div class="space-y-1.5">
                                    <Label for="payment-channel-min-amount" class="text-xs font-bold opacity-70 uppercase">最小金额 (¥)</Label>
                                    <Input id="payment-channel-min-amount" type="number" v-model.number="form.min_amount" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                                </div>
                                <div class="space-y-1.5">
                                    <Label for="payment-channel-max-amount" class="text-xs font-bold opacity-70 uppercase">最大金额 (¥)</Label>
                                    <Input id="payment-channel-max-amount" type="number" v-model.number="form.max_amount" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                                </div>
                                <div class="space-y-1.5">
                                    <Label for="payment-channel-daily-limit" class="text-xs font-bold opacity-70 uppercase">每日限额 (¥)</Label>
                                    <Input id="payment-channel-daily-limit" type="number" v-model.number="form.daily_limit" min="0" :class="['h-9 w-full min-w-0 rounded-md', dialogInputClass]" />
                                    <p class="text-[11px] text-muted-foreground">0 表示使用全局默认限额</p>
                                </div>
                            </div>
                            <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-cyan-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-cyan-600 dark:text-cyan-400">
                                交易限制
                            </span>
                        </div>
                    </div>
                </CardContent>
            </Card>

            <!-- 渠道密钥配置 -->
            <Card class="app-content-panel shadow-none border-muted">
                <CardContent class="p-4">
                    <div class="flex items-center justify-between mb-4">
                        <div class="flex items-center space-x-2">
                            <div class="w-6 h-6 rounded-full bg-primary text-primary-foreground flex items-center justify-center text-xs font-bold">2</div>
                            <span class="font-bold">渠道密钥配置</span>
                        </div>
                        <Button v-if="['wechat','alipay','unionpay'].includes(form.code)" variant="ghost" size="sm" class="h-7 text-xs" @click="autoFillNotifyUrl">
                            <RefreshCw class="w-3 h-3 mr-1" /> 自动填充回调
                        </Button>
                    </div>
                    <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6">
                        <div class="space-y-3">
                            <div v-for="entry in editableConfigEntries" :key="entry.key" class="rounded-md border border-border/50 bg-background/70 p-3 space-y-2">
                                <div class="flex items-center justify-between gap-2">
                                    <Label :for="paymentChannelConfigInputId(entry.key)" class="truncate text-xs font-bold opacity-70 uppercase">{{ configLabels[entry.key] || entry.key }}</Label>
                                    <StableTooltipButton label="复制配置值" variant="ghost" size="icon" class="h-5 w-5 shrink-0" @click="copyText(String(entry.value))">
                                        <Copy class="w-3 h-3" />
                                    </StableTooltipButton>
                                </div>
                                <div class="flex items-center gap-2">
                                    <Input
                                        :id="paymentChannelConfigInputId(entry.key)"
                                        :model-value="getConfigInputValue(entry.key)"
                                        @update:model-value="value => setConfigInputValue(entry.key, value)"
                                        v-bind="getSecretFieldAttrs(entry.key)"
                                        :class="cn('h-9 w-full min-w-0 rounded-md font-mono text-xs', dialogInputClass)"
                                    />
                                    <StableTooltipButton v-if="isSensitiveField(entry.key)" :label="showSecrets[entry.key] ? '隐藏密钥' : '显示密钥'" variant="ghost" size="icon" class="h-9 w-9 shrink-0" @click="toggleSecret(entry.key)">
                                        <component :is="showSecrets[entry.key] ? Eye : EyeOff" class="w-4 h-4" />
                                    </StableTooltipButton>
                                </div>
                            </div>
                            <div v-for="entry in structuredConfigEntries" :key="entry.key" class="rounded-md border border-border/50 bg-background/70 p-3 space-y-2">
                                <div class="text-xs font-bold opacity-70 uppercase flex items-center justify-between gap-2">
                                    <span class="truncate">{{ configLabels[entry.key] || entry.key }}</span>
                                    <StableTooltipButton label="复制配置值" variant="ghost" size="icon" class="h-5 w-5 shrink-0" @click="copyText(structuredConfigValue(entry.value))">
                                        <Copy class="w-3 h-3" />
                                    </StableTooltipButton>
                                </div>
                                <pre class="max-h-40 overflow-auto rounded-md bg-muted/50 p-2 font-mono text-xs whitespace-pre-wrap break-words">{{ structuredConfigValue(entry.value) }}</pre>
                            </div>
                            <div v-if="Object.keys(form.config).length === 0" class="text-center py-8 text-muted-foreground text-sm">
                                暂无配置项
                            </div>
                        </div>
                    </div>
                </CardContent>
            </Card>

            <!-- 平台证书状态（仅微信支付） -->
            <Card v-if="form.code === 'wxpay' || form.code === 'wechat'" class="app-content-panel shadow-none border-muted">
                <CardContent class="p-4">
                    <div class="flex items-center justify-between mb-4">
                        <div class="flex items-center space-x-2">
                            <div class="w-6 h-6 rounded-full bg-primary text-primary-foreground flex items-center justify-center text-xs font-bold">3</div>
                            <span class="font-bold">平台证书状态</span>
                        </div>
                        <Button variant="ghost" size="sm" class="h-7 text-xs" @click="refreshCerts" :disabled="refreshingCerts">
                            <Loader2 v-if="refreshingCerts" class="w-3 h-3 mr-1 animate-spin" />
                            <RefreshCw v-else class="w-3 h-3 mr-1" />
                            刷新证书
                        </Button>
                    </div>
                    
                    <div v-if="certStatus.loading" class="flex items-center justify-center py-8">
                        <Loader2 class="w-6 h-6 animate-spin text-muted-foreground" />
                    </div>
                    
                    <div v-else-if="certStatus.certs.length === 0" class="text-center py-8 text-muted-foreground text-sm">
                        <Shield class="w-8 h-8 mx-auto mb-2 opacity-50" />
                        <p>暂无平台证书</p>
                        <p class="text-xs mt-1">点击"刷新证书"自动下载</p>
                    </div>
                    
                    <div v-else class="space-y-3">
                        <div v-for="cert in certStatus.certs" :key="cert.serial_no"
                            :class="cn(
                                'p-3 rounded-lg border',
                                cert.is_expired ? 'border-red-500/30 bg-red-500/5' : 'border-green-500/30 bg-green-500/5'
                            )">
                            <div class="flex items-center justify-between mb-2">
                                <span class="text-xs font-mono">{{ cert.serial_no }}</span>
                                <Badge :class="cn('text-[10px] h-5', cert.is_expired ? 'bg-red-500/10 text-red-500' : 'bg-green-500/10 text-green-500')">
                                    {{ cert.is_expired ? '已过期' : '有效' }}
                                </Badge>
                            </div>
                            <div class="grid grid-cols-2 gap-2 text-xs text-muted-foreground">
                                <div>
                                    <span class="opacity-60">生效时间：</span>
                                    <span>{{ cert.effective_at || '-' }}</span>
                                </div>
                                <div>
                                    <span class="opacity-60">过期时间：</span>
                                    <span>{{ cert.expire_at || '-' }}</span>
                                </div>
                                <div>
                                    <span class="opacity-60">剩余天数：</span>
                                    <span :class="cert.days_until_expiry <= 30 && !cert.is_expired ? 'text-amber-500 font-bold' : ''">
                                        {{ cert.days_until_expiry }} 天
                                    </span>
                                </div>
                                <div>
                                    <span class="opacity-60">下载时间：</span>
                                    <span>{{ cert.downloaded_at || '-' }}</span>
                                </div>
                            </div>
                        </div>
                        <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-amber-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-amber-600 dark:text-amber-400">
                            密钥配置
                        </span>
                    </div>
                    
                    <div v-if="!certStatus.has_valid_cert && certStatus.certs.length > 0" 
                        class="mt-4 p-3 rounded-lg border border-amber-500/30 bg-amber-500/5">
                        <div class="flex items-center space-x-2 text-amber-600 text-xs">
                            <AlertTriangle class="w-4 h-4" />
                            <span>警告：所有证书已过期，请立即刷新</span>
                        </div>
                    </div>
                </CardContent>
            </Card>

            <!-- 安全提示 -->
            <Card class="shadow-none border-amber-500/30 bg-amber-500/5">
                <CardContent class="p-4">
                    <div class="flex items-start space-x-3">
                        <Shield class="w-5 h-5 text-amber-500 mt-0.5 shrink-0" />
                        <div>
                            <h4 class="font-bold text-sm mb-1">安全提示</h4>
                            <ul class="text-xs text-muted-foreground space-y-1">
                                <li>• 密钥信息将加密存储，请勿泄露给他人</li>
                                <li>• 建议先使用测试模式验证配置正确性</li>
                                <li>• 回调地址需使用HTTPS协议</li>
                            </ul>
                        </div>
                    </div>
                </CardContent>
            </Card>
            </div>
        </div>

        <!-- 底栏 -->
        <div data-testid="payment-channel-edit-footer" class="relative flex h-14 shrink-0 items-center justify-start border-t bg-background/95 px-3 shadow-[0_-4px_12px_rgba(0,0,0,0.03)] backdrop-blur sm:justify-between sm:px-6">
            <Button variant="ghost" size="sm" @click="router.push('/market/payment')" class="h-9 text-xs font-bold text-muted-foreground hover:text-primary hover:bg-primary/5 px-3 transition-colors">
                <ArrowLeft class="w-3.5 h-3.5 mr-1.5" />返回列表
            </Button>
            <div data-testid="payment-channel-edit-security-status" class="absolute left-1/2 hidden -translate-x-1/2 items-center text-[10px] font-black uppercase tracking-widest text-muted-foreground sm:flex">
                <ShieldCheck class="w-4 h-4 mr-2 text-green-600 animate-pulse" /> Security Sync Active
            </div>
            <div data-testid="payment-channel-edit-mobile-footer-brand" class="pointer-events-none absolute left-1/2 flex -translate-x-1/2 items-center gap-2 text-muted-foreground sm:hidden">
                <HexLMBrandMark class="w-7 h-7 animate-heartbeat" />
                <span class="text-base font-black tracking-tight">HEX<span class="text-emerald-500 dark:text-emerald-400">LM</span></span>
            </div>
            <div data-testid="payment-channel-edit-actions" class="ml-auto flex items-center space-x-2 sm:ml-0">
                <TooltipButton data-testid="payment-channel-edit-test-button" label="测试连接" variant="ghost" size="sm" @click="testConnection" :disabled="testing" class="h-9 w-9 px-0 text-xs transition-colors hover:bg-primary/5 hover:text-primary sm:w-auto sm:px-4">
                    <Loader2 v-if="testing" class="mr-0 h-3.5 w-3.5 animate-spin sm:mr-1.5" />
                    <TestTube2 v-else class="mr-0 h-3.5 w-3.5 sm:mr-1.5" />
                    <span class="hidden sm:inline">测试连接</span>
                </TooltipButton>
                <Separator orientation="vertical" class="hidden h-4 sm:block" />
                <TooltipButton data-testid="payment-channel-edit-save-button" label="保存配置" @click="saveChannel" :disabled="saving" size="sm"
                    class="h-9 w-9 px-0 text-xs font-bold shadow-md transition-all duration-200 bg-primary text-primary-foreground hover:bg-primary/90 hover:shadow-lg hover:shadow-primary/20 sm:w-auto sm:px-6">
                    <Loader2 v-if="saving" class="mr-0 h-3.5 w-3.5 animate-spin sm:mr-1.5" />
                    <Save v-else class="mr-0 h-3.5 w-3.5 sm:mr-1.5" />
                    <span class="hidden sm:inline">保存配置</span>
                </TooltipButton>
            </div>
        </div>
    </div>

    <!-- 提示弹窗 -->
    <Dialog :open="tipsDialog.open" @update:open="v => tipsDialog.open = v">
        <DialogContent class="max-w-[620px]">
            <DialogHeader>
                <DialogTitle class="flex items-center">
                    <Lightbulb class="w-5 h-5 mr-2 text-amber-500" />
                    配置提示
                    <span class="ml-2 text-xs text-muted-foreground font-normal">
                        ({{ tipsDialog.index + 1 }}/{{ currentTips.length }})
                    </span>
                </DialogTitle>
            </DialogHeader>
            <div class="space-y-4 text-sm text-muted-foreground">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6">
                    <p class="min-h-[60px] leading-relaxed">{{ currentTips[tipsDialog.index] }}</p>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-amber-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-amber-600 dark:text-amber-400">
                        配置提示
                    </span>
                </div>
                <div v-if="currentTips.length > 1" class="flex items-center justify-between border-t pt-4">
                    <Button v-if="tipsDialog.index > 0" variant="ghost" size="sm" @click="tipsDialog.index--" class="h-8 text-xs">
                        <ChevronLeft class="w-4 h-4 mr-1" /> 上一条
                    </Button>
                    <div v-else></div>
                    <Button v-if="tipsDialog.index < currentTips.length - 1" variant="ghost" size="sm" @click="tipsDialog.index++" class="h-8 text-xs">
                        下一条 <ChevronRight class="w-4 h-4 ml-1" />
                    </Button>
                </div>
            </div>
        </DialogContent>
    </Dialog>

    <Dialog :open="deleteDialogOpen" @update:open="v => deleteDialogOpen = v">
        <DialogContent class="max-w-[460px]">
            <DialogHeader>
                <DialogTitle class="flex items-center text-destructive">
                    <Trash2 class="w-5 h-5 mr-2" />
                    确认删除
                </DialogTitle>
            </DialogHeader>
            <div class="space-y-4 text-sm text-muted-foreground">
                <div class="relative rounded-lg border border-destructive/30 bg-destructive/5 px-3 pb-3 pt-6">
                    <p>删除后将移除当前支付渠道配置，</p>
                    <p>相关密钥信息也会一并失效。</p>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-destructive/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-destructive">
                        删除提示
                    </span>
                </div>
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6">
                    <p>
                        确定要删除支付渠道
                        <span class="font-bold text-foreground">{{ form.name }}</span>
                        吗？
                    </p>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
                        删除对象
                    </span>
                </div>
            </div>
            <div class="flex flex-row-reverse justify-start gap-2 sm:flex-row sm:justify-end">
                <Button variant="outline" class="h-9" :disabled="deleting" @click="deleteDialogOpen = false">取消</Button>
                <Button variant="destructive" class="h-9" :disabled="deleting" @click="deleteChannel">
                    <Loader2 v-if="deleting" class="w-4 h-4 mr-2 animate-spin" />
                    确认删除
                </Button>
            </div>
        </DialogContent>
    </Dialog>
</template>
