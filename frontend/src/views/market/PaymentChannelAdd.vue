/******************************************************************************
 *  File: frontend/src/views/market/PaymentChannelAdd.vue
 *  Description: Vue component 微信支付 for 微信支付, with script setup and template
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

﻿<script setup lang="ts">
import { ref, computed } from 'vue';
import { useRouter } from 'vue-router';
import api from '@/lib/axios';
import { Card, CardContent } from '@/components/ui/card';
import { Button, TooltipButton } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Switch } from '@/components/ui/switch';
import { Separator } from '@/components/ui/separator';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import {
    QrCode, Wallet, Landmark, Coins, CreditCard, UserCheck,
    ArrowLeft, Save, TestTube2, Lightbulb, Shield, Eye, EyeOff,
    Loader2, Copy, RefreshCw, ChevronLeft, ChevronRight, ShieldCheck
} from 'lucide-vue-next';
import { cn } from '@/lib/utils';
import { dialogInputClass, dialogTextareaClass } from '@/lib/dialogFormStyles';
import SensitiveTextarea from '@/components/SensitiveTextarea.vue';
import { useToast } from '@/composables/useToast';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { getErrorMessage } from '@/utils/errors';

const router = useRouter();
const toast = useToast();
const paymentChannelAddScrollbarAlignment = useScrollbarContentAlignment();

type PaymentConfigValue = string | number | boolean;

// 渠道类型配置
const channelTypes = [
    { code: 'wechat', name: '微信支付', icon: QrCode, color: 'text-green-500', bg: 'bg-green-500/10', border: 'border-green-500', description: '微信扫码、JSAPI、H5、小程序支付' },
    { code: 'alipay', name: '支付宝', icon: Wallet, color: 'text-blue-500', bg: 'bg-blue-500/10', border: 'border-blue-500', description: '支付宝扫码、网页、APP支付' },
    { code: 'unionpay', name: '云闪付', icon: Landmark, color: 'text-red-500', bg: 'bg-red-500/10', border: 'border-red-500', description: '银联快捷支付，手续费低' },
    { code: 'usdt', name: 'USDT', icon: Coins, color: 'text-amber-500', bg: 'bg-amber-500/10', border: 'border-amber-500', description: 'TRC20/ERC20加密货币' },
    { code: 'card', name: '卡密支付', icon: CreditCard, color: 'text-purple-500', bg: 'bg-purple-500/10', border: 'border-purple-500', description: '预购卡密支付，无手续费' },
    { code: 'manual', name: '人工收款', icon: UserCheck, color: 'text-cyan-500', bg: 'bg-cyan-500/10', border: 'border-cyan-500', description: '客服确认后手动发货' }
];

// 表单数据
const form = ref({
    name: '', code: '', type: 'online', icon: '', status: 'testing', remark: '',
    fee_rate: 0, fixed_fee: 0, min_amount: 1, max_amount: 50000, sort_order: 0,
    daily_limit: 0,
    config: {
        wechat_app_id: '', wechat_mch_id: '', wechat_api_key: '', wechat_api_v3_key: '', wechat_cert_serial: '', wechat_private_key: '', wechat_notify_url: '',
        alipay_app_id: '', alipay_pid: '', alipay_public_key: '', alipay_private_key: '', alipay_notify_url: '', alipay_return_url: '',
        unionpay_mer_id: '', unionpay_term_id: '', unionpay_md5_key: '', unionpay_cert_path: '', unionpay_notify_url: '',
        usdt_wallet_address: '', usdt_network: 'TRC20', usdt_exchange_rate_api: '', usdt_auto_verify: false, usdt_confirm_blocks: 1,
        card_types: '', card_prefix: '',
        manual_contact_qq: '', manual_contact_wechat: '', manual_approval_timeout: 3600
    }
});

const selectedType = ref('');
const saving = ref(false);
const testing = ref(false);
const showSecrets = ref<Record<string, boolean>>({});
const secretFieldAttrs = {
    autocomplete: 'off',
    spellcheck: 'false',
    'data-lpignore': 'true',
    'data-1p-ignore': 'true'
} as const;

const selectChannelType = (code: string) => {
    selectedType.value = code;
    form.value.code = code;
    form.value.icon = code;
    const channel = channelTypes.find(c => c.code === code);
    if (channel) form.value.name = channel.name;
    const feeMap: Record<string, number> = { wechat: 0.6, alipay: 0.6, unionpay: 0.38, usdt: 0, card: 0, manual: 0 };
    const typeMap: Record<string, string> = { wechat: 'online', alipay: 'online', unionpay: 'online', usdt: 'online', card: 'card', manual: 'offline' };
    form.value.fee_rate = feeMap[code] || 0;
    form.value.type = typeMap[code] || 'online';
};

const toggleSecret = (key: string) => { showSecrets.value[key] = !showSecrets.value[key]; };
const copyText = (text: string) => { navigator.clipboard.writeText(text); toast.success('已复制'); };

const autoFillNotifyUrl = (type: string) => {
    const base = window.location.origin;
    if (type === 'wechat') form.value.config.wechat_notify_url = `${base}/payment/callback/wxpay`;
    if (type === 'alipay') { form.value.config.alipay_notify_url = `${base}/payment/callback/alipay`; form.value.config.alipay_return_url = `${base}/payment/result`; }
    if (type === 'unionpay') form.value.config.unionpay_notify_url = `${base}/payment/callback/unionpay`;
    toast.info('已自动填充回调地址');
};

// 验证配置完整性
const validateConfig = (): { valid: boolean; missing: string[] } => {
    const missing: string[] = [];
    const config = form.value.config;

    switch (selectedType.value) {
        case 'wechat':
            if (!config.wechat_app_id) missing.push('应用ID');
            if (!config.wechat_mch_id) missing.push('商户号');
            if (!config.wechat_api_key) missing.push('API密钥');
            break;
        case 'alipay':
            if (!config.alipay_app_id) missing.push('应用ID');
            if (!config.alipay_pid) missing.push('合作者ID');
            if (!config.alipay_private_key) missing.push('应用私钥');
            break;
        case 'unionpay':
            if (!config.unionpay_mer_id) missing.push('商户号');
            if (!config.unionpay_md5_key) missing.push('MD5密钥');
            break;
        case 'usdt':
            if (!config.usdt_wallet_address) missing.push('钱包地址');
            break;
        case 'card':
            if (!config.card_types) missing.push('卡密类型');
            break;
        case 'manual':
            if (!config.manual_contact_qq && !config.manual_contact_wechat) missing.push('至少一种联系方式');
            break;
    }

    return { valid: missing.length === 0, missing };
};

const testConnection = async () => {
    if (!selectedType.value) { toast.warning('请先选择收款渠道'); return; }
    if (!form.value.name.trim()) { toast.warning('请先输入渠道名称'); return; }

    testing.value = true;
    toast.processing(`正在验证 ${form.value.name} 配置...`);

    try {
        // 验证配置完整性
        const { valid, missing } = validateConfig();
        await new Promise(r => setTimeout(r, 500)); // 短暂延迟显示验证过程

        if (!valid) {
            toast.warning(`配置不完整，缺少: ${missing.join('、')}`);
            return;
        }

        // 配置验证通过
        toast.success('配置校验通过！保存后可在编辑页进行连接测试');
    } catch (e: unknown) {
        toast.error(`验证失败: ${getErrorMessage(e, '未知错误')}`);
    } finally {
        testing.value = false;
    }
};

const saveChannel = async () => {
    if (!selectedType.value) { toast.warning('请先选择收款渠道'); return; }
    if (!form.value.name.trim()) { toast.warning('请输入渠道名称'); return; }
    saving.value = true;
    try {
        const configData: Record<string, PaymentConfigValue> = {};
        Object.entries(form.value.config).forEach(([k, v]) => { if (k.startsWith(selectedType.value) || k.startsWith('unionpay')) configData[k] = v; });
        configData.channel_daily_limit = form.value.daily_limit;
        await api.post('payment/channels', {
            name: form.value.name, code: form.value.code, type: form.value.type, icon: form.value.icon,
            status: form.value.status, remark: form.value.remark, fee_rate: form.value.fee_rate, fixed_fee: form.value.fixed_fee,
            min_amount: form.value.min_amount, max_amount: form.value.max_amount, sort_order: form.value.sort_order,
            config: JSON.stringify(configData)
        });
        toast.success('创建成功');
        router.push('/market/payment');
    } catch (e: unknown) { toast.error(getErrorMessage(e, '创建失败')); }
    finally { saving.value = false; }
};

const tips: Record<string, string[]> = {
    wechat: ['需要企业资质，在微信商户平台申请', 'API密钥在商户平台-账户中心-API安全设置', 'V3密钥用于新版接口，建议配置', '回调地址需HTTPS且在白名单中'],
    alipay: ['需要企业开发者账号', '使用RSA2签名，密钥2048位', '公钥需上传到开放平台', '异步通知需公网可访问'],
    unionpay: ['需要银联商户认证', '测试/生产环境配置不同', '证书妥善保管勿泄露', '手续费约0.38%'],
    usdt: ['TRC20手续费低确认快', 'ERC20安全性高Gas费高', '建议配置汇率API', '地址核对仔细，转错无法找回'],
    card: ['无需对接第三方', '确保卡密库存充足', '可设置卡密类型前缀'],
    manual: ['适合大额或特殊订单', '设置合理审批超时', '留多种联系方式']
};
const currentTips = computed(() => tips[selectedType.value] || []);
const tipsDialog = ref({ open: false, index: 0 });
const showTips = () => { if (currentTips.value.length) { tipsDialog.value = { open: true, index: 0 }; } };
</script>

<template>
    <div class="flex flex-col h-full">
        <div :ref="paymentChannelAddScrollbarAlignment.setScrollContainer" data-testid="payment-channel-add-page" class="flex-1 overflow-y-auto p-3 md:p-4 animate-in fade-in duration-300">
            <div :ref="paymentChannelAddScrollbarAlignment.setContentContainer" data-testid="payment-channel-add-content" class="space-y-3 md:space-y-4">
        <!-- 步骤1: 选择渠道类型 -->
        <Card class="app-content-panel shadow-none border-muted">
            <CardContent class="p-4">
                <div class="flex items-center justify-between mb-4">
                    <div class="flex items-center space-x-2">
                        <div class="w-6 h-6 rounded-full bg-primary text-primary-foreground flex items-center justify-center text-xs font-bold">1</div>
                        <span class="font-bold">选择收款渠道类型</span>
                    </div>
                    <Lightbulb v-if="selectedType" @click="showTips" class="w-4 h-4 text-amber-400/60 hover:text-amber-400 cursor-pointer" />
                </div>
                <div class="grid grid-cols-3 md:grid-cols-6 gap-3">
                    <div v-for="ch in channelTypes" :key="ch.code"
                        @click="selectChannelType(ch.code)"
                        :class="cn(
                            'p-3 rounded-lg border-2 cursor-pointer transition-all text-center',
                            selectedType === ch.code ? `${ch.border} ${ch.bg}` : 'border-muted hover:border-primary/30'
                        )">
                        <div :class="cn('w-10 h-10 rounded-xl mx-auto mb-2 flex items-center justify-center', ch.bg)">
                            <component :is="ch.icon" :class="cn('w-5 h-5', ch.color)" />
                        </div>
                        <p class="text-sm font-medium">{{ ch.name }}</p>
                        <p class="text-[10px] text-muted-foreground mt-1 line-clamp-1">{{ ch.description }}</p>
                    </div>
                </div>
            </CardContent>
        </Card>

        <!-- 步骤2: 基本配置 -->
        <Card v-if="selectedType" class="app-content-panel shadow-none border-muted animate-in slide-in-from-bottom-2 duration-300">
            <CardContent class="p-4">
                <div class="flex items-center space-x-2 mb-4">
                    <div class="w-6 h-6 rounded-full bg-primary text-primary-foreground flex items-center justify-center text-xs font-bold">2</div>
                    <span class="font-bold">基本配置</span>
                </div>
                <div class="grid md:grid-cols-2 gap-4">
                    <div class="space-y-1.5">
                        <Label for="payment-channel-name" class="text-xs">渠道名称</Label>
                        <Input id="payment-channel-name" v-model="form.name" placeholder="如：微信支付-主账户" :class="['h-9', dialogInputClass]" />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="payment-channel-remark" class="text-xs">备注说明</Label>
                        <Input id="payment-channel-remark" v-model="form.remark" placeholder="用于区分同类渠道，如：公司A、测试号" :class="['h-9', dialogInputClass]" />
                    </div>
                    <fieldset data-testid="payment-channel-status-group" class="space-y-1.5">
                        <legend class="text-xs">运行状态</legend>
                        <div class="flex items-center space-x-4 h-9">
                            <label for="payment-channel-status-testing" class="flex items-center space-x-2 cursor-pointer">
                                <input id="payment-channel-status-testing" type="radio" v-model="form.status" value="testing" class="accent-amber-500" />
                                <span class="text-sm">测试模式</span>
                            </label>
                            <label for="payment-channel-status-active" class="flex items-center space-x-2 cursor-pointer">
                                <input id="payment-channel-status-active" type="radio" v-model="form.status" value="active" class="accent-green-500" />
                                <span class="text-sm">正式启用</span>
                            </label>
                        </div>
                    </fieldset>
                    <div class="space-y-1.5">
                        <Label for="payment-channel-fee-rate" class="text-xs">手续费率 (%)</Label>
                        <Input id="payment-channel-fee-rate" type="number" v-model.number="form.fee_rate" step="0.01" :class="['h-9', dialogInputClass]" />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="payment-channel-fixed-fee" class="text-xs">固定手续费 (¥)</Label>
                        <Input id="payment-channel-fixed-fee" type="number" v-model.number="form.fixed_fee" step="0.1" :class="['h-9', dialogInputClass]" />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="payment-channel-min-amount" class="text-xs">最小金额 (¥)</Label>
                        <Input id="payment-channel-min-amount" type="number" v-model.number="form.min_amount" :class="['h-9', dialogInputClass]" />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="payment-channel-max-amount" class="text-xs">最大金额 (¥)</Label>
                        <Input id="payment-channel-max-amount" type="number" v-model.number="form.max_amount" :class="['h-9', dialogInputClass]" />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="payment-channel-daily-limit" class="text-xs">每日限额 (¥)</Label>
                        <Input id="payment-channel-daily-limit" type="number" v-model.number="form.daily_limit" min="0" :class="['h-9', dialogInputClass]" />
                        <p class="text-[11px] text-muted-foreground">0 表示使用全局默认限额</p>
                    </div>
                </div>
            </CardContent>
        </Card>

        <!-- 步骤3: 渠道配置 -->
        <Card v-if="selectedType" class="app-content-panel shadow-none border-muted animate-in slide-in-from-bottom-2 duration-300">
            <CardContent class="p-4">
                <div class="flex items-center justify-between mb-4">
                    <div class="flex items-center space-x-2">
                        <div class="w-6 h-6 rounded-full bg-primary text-primary-foreground flex items-center justify-center text-xs font-bold">3</div>
                        <span class="font-bold">渠道密钥配置</span>
                    </div>
                    <Button v-if="['wechat','alipay','unionpay'].includes(selectedType)" variant="ghost" size="sm" class="h-7 text-xs" @click="autoFillNotifyUrl(selectedType)">
                        <RefreshCw class="w-3 h-3 mr-1" /> 自动填充回调
                    </Button>
                </div>

                <!-- 微信支付配置 -->
                <div v-if="selectedType === 'wechat'" class="space-y-3">
                    <div class="grid md:grid-cols-2 gap-3">
                        <div class="space-y-1.5">
                            <Label for="payment-channel-wechat-app-id" class="text-xs">应用ID (AppID)</Label>
                            <Input id="payment-channel-wechat-app-id" v-model="form.config.wechat_app_id" placeholder="wx1234567890" :class="['h-9 font-mono text-xs', dialogInputClass]" />
                        </div>
                        <div class="space-y-1.5">
                            <Label for="payment-channel-wechat-mch-id" class="text-xs">商户号 (MchID)</Label>
                            <Input id="payment-channel-wechat-mch-id" v-model="form.config.wechat_mch_id" placeholder="1234567890" :class="['h-9 font-mono text-xs', dialogInputClass]" />
                        </div>
                    </div>
                    <div class="space-y-1.5">
                        <div class="flex items-center justify-between">
                            <Label for="payment-channel-wechat-api-key" class="text-xs">API密钥 (APIKey)</Label>
                            <TooltipButton variant="ghost" size="icon" :label="showSecrets.wechat_api_key ? '隐藏 API 密钥' : '显示 API 密钥'" class="h-5 w-5" @click="toggleSecret('wechat_api_key')">
                                <component :is="showSecrets.wechat_api_key ? Eye : EyeOff" class="w-3 h-3" />
                            </TooltipButton>
                        </div>
                        <Input id="payment-channel-wechat-api-key" v-model="form.config.wechat_api_key" v-bind="secretFieldAttrs" :type="showSecrets.wechat_api_key ? 'text' : 'password'" placeholder="32位API密钥" :class="cn('h-9 font-mono text-xs', dialogInputClass)" />
                    </div>
                    <div class="space-y-1.5">
                        <div class="flex items-center justify-between">
                            <Label for="payment-channel-wechat-api-v3-key" class="text-xs">APIv3密钥</Label>
                            <TooltipButton variant="ghost" size="icon" :label="showSecrets.wechat_api_v3_key ? '隐藏 APIv3 密钥' : '显示 APIv3 密钥'" class="h-5 w-5" @click="toggleSecret('wechat_api_v3_key')">
                                <component :is="showSecrets.wechat_api_v3_key ? Eye : EyeOff" class="w-3 h-3" />
                            </TooltipButton>
                        </div>
                        <Input id="payment-channel-wechat-api-v3-key" v-model="form.config.wechat_api_v3_key" v-bind="secretFieldAttrs" :type="showSecrets.wechat_api_v3_key ? 'text' : 'password'" placeholder="32位APIv3密钥" :class="cn('h-9 font-mono text-xs', dialogInputClass)" />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="payment-channel-wechat-cert-serial" class="text-xs">证书序列号</Label>
                        <Input id="payment-channel-wechat-cert-serial" v-model="form.config.wechat_cert_serial" placeholder="证书序列号" :class="['h-9 font-mono text-xs', dialogInputClass]" />
                    </div>
                    <div class="space-y-1.5">
                        <div class="flex items-center justify-between">
                            <Label for="payment-channel-wechat-private-key" class="text-xs">商户私钥</Label>
                            <TooltipButton variant="ghost" size="icon" :label="showSecrets.wechat_private_key ? '隐藏商户私钥' : '显示商户私钥'" class="h-5 w-5" @click="toggleSecret('wechat_private_key')">
                                <component :is="showSecrets.wechat_private_key ? Eye : EyeOff" class="w-3 h-3" />
                            </TooltipButton>
                        </div>
                        <SensitiveTextarea id="payment-channel-wechat-private-key" v-model="form.config.wechat_private_key" :visible="Boolean(showSecrets.wechat_private_key)" autocomplete="off" spellcheck="false" data-lpignore="true" data-1p-ignore="true" :class="cn('w-full h-20 resize-none font-mono text-xs', dialogTextareaClass)" placeholder="-----BEGIN PRIVATE KEY-----&#10;...&#10;-----END PRIVATE KEY-----" />
                    </div>
                    <div class="space-y-1.5">
                        <div class="flex items-center justify-between">
                            <Label for="payment-channel-wechat-notify-url" class="text-xs">支付回调地址</Label>
                            <TooltipButton variant="ghost" size="icon" label="复制回调地址" class="h-5 w-5" @click="copyText(form.config.wechat_notify_url)">
                                <Copy class="w-3 h-3" />
                            </TooltipButton>
                        </div>
                        <Input id="payment-channel-wechat-notify-url" v-model="form.config.wechat_notify_url" placeholder="https://yourdomain.com/payment/callback/wxpay" :class="['h-9 font-mono text-xs', dialogInputClass]" />
                    </div>
                </div>

                <!-- 支付宝配置 -->
                <div v-if="selectedType === 'alipay'" class="space-y-3">
                    <div class="grid md:grid-cols-2 gap-3">
                        <div class="space-y-1.5">
                            <Label for="payment-channel-alipay-app-id" class="text-xs">应用ID (AppID)</Label>
                            <Input id="payment-channel-alipay-app-id" v-model="form.config.alipay_app_id" placeholder="2021001234567890" :class="['h-9 font-mono text-xs', dialogInputClass]" />
                        </div>
                        <div class="space-y-1.5">
                            <Label for="payment-channel-alipay-pid" class="text-xs">合作者ID (PID)</Label>
                            <Input id="payment-channel-alipay-pid" v-model="form.config.alipay_pid" placeholder="2088123456789012" :class="['h-9 font-mono text-xs', dialogInputClass]" />
                        </div>
                    </div>
                    <div class="space-y-1.5">
                        <div class="flex items-center justify-between">
                            <Label for="payment-channel-alipay-public-key" class="text-xs">支付宝公钥</Label>
                            <TooltipButton variant="ghost" size="icon" :label="showSecrets.alipay_public_key ? '隐藏支付宝公钥' : '显示支付宝公钥'" class="h-5 w-5" @click="toggleSecret('alipay_public_key')">
                                <component :is="showSecrets.alipay_public_key ? Eye : EyeOff" class="w-3 h-3" />
                            </TooltipButton>
                        </div>
                        <SensitiveTextarea id="payment-channel-alipay-public-key" v-model="form.config.alipay_public_key" :visible="Boolean(showSecrets.alipay_public_key)" autocomplete="off" spellcheck="false" data-lpignore="true" data-1p-ignore="true" :class="cn('w-full h-20 resize-none font-mono text-xs', dialogTextareaClass)" placeholder="MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8A..." />
                    </div>
                    <div class="space-y-1.5">
                        <div class="flex items-center justify-between">
                            <Label for="payment-channel-alipay-private-key" class="text-xs">应用私钥</Label>
                            <TooltipButton variant="ghost" size="icon" :label="showSecrets.alipay_private_key ? '隐藏应用私钥' : '显示应用私钥'" class="h-5 w-5" @click="toggleSecret('alipay_private_key')">
                                <component :is="showSecrets.alipay_private_key ? Eye : EyeOff" class="w-3 h-3" />
                            </TooltipButton>
                        </div>
                        <SensitiveTextarea id="payment-channel-alipay-private-key" v-model="form.config.alipay_private_key" :visible="Boolean(showSecrets.alipay_private_key)" autocomplete="off" spellcheck="false" data-lpignore="true" data-1p-ignore="true" :class="cn('w-full h-20 resize-none font-mono text-xs', dialogTextareaClass)" placeholder="MIIEvgIBADANBgkqhkiG9w0BAQEFAASC..." />
                    </div>
                    <div class="grid md:grid-cols-2 gap-3">
                        <div class="space-y-1.5">
                            <Label for="payment-channel-alipay-notify-url" class="text-xs">异步通知地址</Label>
                            <Input id="payment-channel-alipay-notify-url" v-model="form.config.alipay_notify_url" placeholder="https://yourdomain.com/payment/callback/alipay" :class="['h-9 font-mono text-xs', dialogInputClass]" />
                        </div>
                        <div class="space-y-1.5">
                            <Label for="payment-channel-alipay-return-url" class="text-xs">同步跳转地址</Label>
                            <Input id="payment-channel-alipay-return-url" v-model="form.config.alipay_return_url" placeholder="https://yourdomain.com/payment/result" :class="['h-9 font-mono text-xs', dialogInputClass]" />
                        </div>
                    </div>
                </div>

                <!-- 云闪付配置 -->
                <div v-if="selectedType === 'unionpay'" class="space-y-3">
                    <div class="grid md:grid-cols-2 gap-3">
                        <div class="space-y-1.5">
                            <Label for="payment-channel-unionpay-mer-id" class="text-xs">商户号 (MerID)</Label>
                            <Input id="payment-channel-unionpay-mer-id" v-model="form.config.unionpay_mer_id" placeholder="商户号" :class="['h-9 font-mono text-xs', dialogInputClass]" />
                        </div>
                        <div class="space-y-1.5">
                            <Label for="payment-channel-unionpay-term-id" class="text-xs">终端号 (TermID)</Label>
                            <Input id="payment-channel-unionpay-term-id" v-model="form.config.unionpay_term_id" placeholder="终端号" :class="['h-9 font-mono text-xs', dialogInputClass]" />
                        </div>
                    </div>
                    <div class="space-y-1.5">
                        <div class="flex items-center justify-between">
                            <Label for="payment-channel-unionpay-md5-key" class="text-xs">MD5密钥</Label>
                            <TooltipButton variant="ghost" size="icon" :label="showSecrets.unionpay_md5_key ? '隐藏 MD5 密钥' : '显示 MD5 密钥'" class="h-5 w-5" @click="toggleSecret('unionpay_md5_key')">
                                <component :is="showSecrets.unionpay_md5_key ? Eye : EyeOff" class="w-3 h-3" />
                            </TooltipButton>
                        </div>
                        <Input id="payment-channel-unionpay-md5-key" v-model="form.config.unionpay_md5_key" v-bind="secretFieldAttrs" :type="showSecrets.unionpay_md5_key ? 'text' : 'password'" placeholder="MD5签名密钥" :class="cn('h-9 font-mono text-xs', dialogInputClass)" />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="payment-channel-unionpay-cert-path" class="text-xs">证书路径</Label>
                        <Input id="payment-channel-unionpay-cert-path" v-model="form.config.unionpay_cert_path" placeholder="/path/to/cert.pfx" :class="['h-9 font-mono text-xs', dialogInputClass]" />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="payment-channel-unionpay-notify-url" class="text-xs">回调地址</Label>
                        <Input id="payment-channel-unionpay-notify-url" v-model="form.config.unionpay_notify_url" placeholder="https://yourdomain.com/payment/callback/unionpay" :class="['h-9 font-mono text-xs', dialogInputClass]" />
                    </div>
                </div>

                <!-- USDT配置 -->
                <div v-if="selectedType === 'usdt'" class="space-y-3">
                    <div class="space-y-1.5">
                        <Label for="payment-channel-usdt-wallet-address" class="text-xs">收款钱包地址</Label>
                        <Input id="payment-channel-usdt-wallet-address" v-model="form.config.usdt_wallet_address" placeholder="T... 或 0x..." :class="['h-9 font-mono text-xs', dialogInputClass]" />
                    </div>
                    <fieldset data-testid="payment-channel-usdt-network-group" class="space-y-1.5">
                        <legend class="text-xs">网络类型</legend>
                        <div class="flex items-center space-x-4">
                            <label for="payment-channel-usdt-network-trc20" class="flex items-center space-x-2 cursor-pointer">
                                <input id="payment-channel-usdt-network-trc20" type="radio" v-model="form.config.usdt_network" value="TRC20" class="accent-amber-500" />
                                <span class="text-sm">TRC20 (推荐)</span>
                            </label>
                            <label for="payment-channel-usdt-network-erc20" class="flex items-center space-x-2 cursor-pointer">
                                <input id="payment-channel-usdt-network-erc20" type="radio" v-model="form.config.usdt_network" value="ERC20" class="accent-blue-500" />
                                <span class="text-sm">ERC20</span>
                            </label>
                        </div>
                    </fieldset>
                    <div class="space-y-1.5">
                        <Label for="payment-channel-usdt-exchange-rate-api" class="text-xs">汇率API地址 (可选)</Label>
                        <Input id="payment-channel-usdt-exchange-rate-api" v-model="form.config.usdt_exchange_rate_api" placeholder="https://api.example.com/rate" :class="['h-9 font-mono text-xs', dialogInputClass]" />
                    </div>
                    <div class="flex items-center justify-between rounded-lg border border-border/50 bg-background/70 p-3">
                        <div>
                            <p class="text-sm font-medium">自动验证到账</p>
                            <p class="text-xs text-muted-foreground">通过区块链API自动确认转账</p>
                        </div>
                        <Switch v-model="form.config.usdt_auto_verify" />
                    </div>
                    <div v-if="form.config.usdt_auto_verify" class="space-y-1.5">
                        <Label for="payment-channel-usdt-confirm-blocks" class="text-xs">确认区块数</Label>
                        <Input id="payment-channel-usdt-confirm-blocks" type="number" v-model.number="form.config.usdt_confirm_blocks" min="1" max="12" :class="['h-9', dialogInputClass]" />
                    </div>
                </div>

                <!-- 卡密配置 -->
                <div v-if="selectedType === 'card'" class="space-y-3">
                    <div class="space-y-1.5">
                        <Label for="payment-channel-card-types" class="text-xs">支持的卡密类型</Label>
                        <Input id="payment-channel-card-types" v-model="form.config.card_types" placeholder="day,week,month (逗号分隔)" :class="['h-9', dialogInputClass]" />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="payment-channel-card-prefix" class="text-xs">卡密前缀 (可选)</Label>
                        <Input id="payment-channel-card-prefix" v-model="form.config.card_prefix" placeholder="如：HEX-" :class="['h-9', dialogInputClass]" />
                    </div>
                </div>

                <!-- 人工收款配置 -->
                <div v-if="selectedType === 'manual'" class="space-y-3">
                    <div class="grid md:grid-cols-2 gap-3">
                        <div class="space-y-1.5">
                            <Label for="payment-channel-manual-contact-qq" class="text-xs">联系QQ</Label>
                            <Input id="payment-channel-manual-contact-qq" v-model="form.config.manual_contact_qq" placeholder="123456789" :class="['h-9', dialogInputClass]" />
                        </div>
                        <div class="space-y-1.5">
                            <Label for="payment-channel-manual-contact-wechat" class="text-xs">联系微信</Label>
                            <Input id="payment-channel-manual-contact-wechat" v-model="form.config.manual_contact_wechat" placeholder="wechat_id" :class="['h-9', dialogInputClass]" />
                        </div>
                    </div>
                    <div class="space-y-1.5">
                        <Label for="payment-channel-manual-approval-timeout" class="text-xs">审批超时时间 (秒)</Label>
                        <Input id="payment-channel-manual-approval-timeout" type="number" v-model.number="form.config.manual_approval_timeout" :class="['h-9', dialogInputClass]" />
                    </div>
                </div>
            </CardContent>
        </Card>

        <!-- 安全提示 -->
        <Card v-if="selectedType" class="shadow-none border-amber-500/30 bg-amber-500/5">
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
        <div class="h-14 border-t bg-background/95 backdrop-blur flex items-center justify-between px-6 shadow-[0_-4px_12px_rgba(0,0,0,0.03)] flex-shrink-0 relative">
            <Button variant="ghost" size="sm" @click="router.push('/market/payment')" class="h-9 text-xs font-bold text-muted-foreground hover:text-primary hover:bg-primary/5 px-3 transition-colors">
                <ArrowLeft class="w-3.5 h-3.5 mr-1.5" />返回列表
            </Button>
            <div class="absolute left-1/2 -translate-x-1/2 flex items-center text-[10px] text-muted-foreground uppercase tracking-widest font-black">
                <ShieldCheck class="w-4 h-4 mr-2 text-green-600 animate-pulse" /> Security Sync Active
            </div>
            <div class="flex items-center space-x-2">
                <Button variant="ghost" size="sm" @click="testConnection" :disabled="testing || !selectedType" class="h-9 text-xs px-4 hover:text-primary hover:bg-primary/5 transition-colors">
                    <Loader2 v-if="testing" class="w-3.5 h-3.5 mr-1.5 animate-spin" />
                    <TestTube2 v-else class="w-3.5 h-3.5 mr-1.5" />
                    测试连接
                </Button>
                <Separator orientation="vertical" class="h-4" />
                <Button @click="saveChannel" :disabled="saving || !selectedType" size="sm"
                    class="h-9 text-xs px-6 font-bold shadow-md bg-primary hover:bg-primary/90 hover:shadow-lg hover:shadow-primary/20 text-primary-foreground transition-all duration-200">
                    <Loader2 v-if="saving" class="w-3.5 h-3.5 mr-1.5 animate-spin" />
                    <Save v-else class="w-3.5 h-3.5 mr-1.5" />
                    保存渠道
                </Button>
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
                    <span class="ml-2 text-xs text-muted-foreground font-normal">({{ tipsDialog.index + 1 }}/{{ currentTips.length }})</span>
                </DialogTitle>
            </DialogHeader>
            <div class="space-y-4 text-sm text-muted-foreground">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6">
                    <p class="min-h-[60px] leading-relaxed">{{ currentTips[tipsDialog.index] }}</p>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-amber-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-amber-600 dark:text-amber-400">
                        配置提示
                    </span>
                </div>
            </div>
            <div class="flex items-center justify-between border-t pt-4">
                <Button v-if="tipsDialog.index > 0" variant="ghost" size="sm" @click="tipsDialog.index--">
                    <ChevronLeft class="w-4 h-4 mr-1" /> 上一条
                </Button>
                <div v-else></div>
                <Button v-if="tipsDialog.index < currentTips.length - 1" variant="ghost" size="sm" @click="tipsDialog.index++">
                    下一条 <ChevronRight class="w-4 h-4 ml-1" />
                </Button>
            </div>
        </DialogContent>
    </Dialog>
</template>
