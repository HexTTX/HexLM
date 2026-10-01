<script setup lang="ts">
// SystemMerchantConfigForm: adds or edits one merchant config inside the 收款配置 tab, like the
// 登录应用 and 发信通道 forms. The channel, wallet and the merchant's own IDs are fixed once saved;
// the keys that sign requests are write-only. Saving tests the config, and the list shows the result.
import { computed, onMounted, reactive, ref } from 'vue';
import { useRouter } from 'vue-router';
import { ArrowLeft, CreditCard, Info, KeyRound, Loader2, SlidersHorizontal } from 'lucide-vue-next';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import SegmentedSlider, { type SegmentedSliderOption } from '@/components/SegmentedSlider.vue';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Switch } from '@/components/ui/switch';
import { Textarea } from '@/components/ui/textarea';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { dialogInputClass, dialogTextareaClass } from '@/lib/dialogFormStyles';
import {
    MERCHANT_NAME_MAX_CHARS,
    PAY_CHANNELS,
    PAY_CHANNEL_LABELS,
    PAY_WALLETS,
    PAY_WALLET_LABELS,
    WECHAT_API_V3_KEY_LENGTH,
    WECHAT_PUB_KEY_ID_PREFIX,
    WECHAT_VERIFY_MODE_LABELS,
    type MerchantConfigCreateBody,
    type MerchantConfigListResponse,
    type MerchantConfigUpdateBody,
    type MerchantConfigView,
    type PayChannel,
    type PayWallet,
    type WeChatVerifyMode,
} from '@/types/merchantConfig';
import { fenToYuanText, parseYuanToFen } from '@/types/pricing';
import { getErrorMessage } from '@/utils/errors';
import MerchantSecretField from './MerchantSecretField.vue';
import { PAYMENTS_TAB_PATH } from './settingsPaths';

const props = defineProps<{ configId?: string }>();

interface Draft {
    name: string;
    pay_channel: PayChannel;
    wallet: PayWallet;
    merchant_id: string;
    app_id: string;
    merchant_key: string;
    merchant_key_serial: string;
    api_v3_key: string;
    verify_mode: WeChatVerifyMode;
    channel_key_id: string;
    channel_key: string;
    daily_cap: string;  // Yuan as typed; empty means no cap
    is_default: boolean;
    enabled: boolean;
}

const MERCHANT_ID_PLACEHOLDERS: Record<PayChannel, string> = {
    WeChat: '微信支付商户号，如 1900000001',
    Alipay: '2088 开头的 PID',
    Aggregator: '云购的商户号',
};

const channelOptions: SegmentedSliderOption<PayChannel>[] = PAY_CHANNELS.map(channel => ({ value: channel, label: PAY_CHANNEL_LABELS[channel] }));
const walletOptions: SegmentedSliderOption<PayWallet>[] = PAY_WALLETS.map(wallet => ({ value: wallet, label: PAY_WALLET_LABELS[wallet] }));
const verifyOptions: SegmentedSliderOption<WeChatVerifyMode>[] = (['PubKey', 'PlatformCert'] as const).map(mode => ({ value: mode, label: WECHAT_VERIFY_MODE_LABELS[mode] }));

const inputClass = ['h-9 w-full min-w-0', dialogInputClass];
// Fixed fields of a saved config, the same height as the inputs beside them.
const readonlyClass = 'flex h-9 min-w-0 items-center gap-2 rounded-md border border-dashed border-border/60 bg-background/40 px-3 text-sm text-muted-foreground';
const switchBoxClass = 'flex h-9 min-w-0 items-center gap-3 rounded-md border border-muted/60 bg-muted/30 px-3 dark:bg-muted/20';

const router = useRouter();
const toast = useToast();
const scrollbarAlignment = useScrollbarContentAlignment();

const isEdit = computed(() => props.configId !== undefined);
const current = ref<MerchantConfigView | null>(null);
const loading = ref(false);
const loadError = ref('');
const saving = ref(false);
const draft = reactive<Draft>({
    name: '', pay_channel: 'WeChat', wallet: 'WeChat', merchant_id: '', app_id: '', merchant_key: '', merchant_key_serial: '',
    api_v3_key: '', verify_mode: 'PubKey', channel_key_id: '', channel_key: '', daily_cap: '', is_default: false, enabled: true,
});
const replacing = reactive({ merchant_key: false, api_v3_key: false });

const isWeChat = computed(() => draft.pay_channel === 'WeChat');
const isAlipay = computed(() => draft.pay_channel === 'Alipay');
const isAggregator = computed(() => draft.pay_channel === 'Aggregator');
const usesPubKey = computed(() => isWeChat.value && draft.verify_mode === 'PubKey');
const nameChars = computed(() => [...draft.name.trim()].length);

// A write-only key is held by the server once the config is saved; an empty input then keeps it.
const keyStored = computed(() => ({
    merchant_key: Boolean(isEdit.value && current.value?.merchant_key_set),
    api_v3_key: Boolean(isEdit.value && current.value?.api_v3_key_set),
}));
const keyOpen = (key: 'merchant_key' | 'api_v3_key') => !keyStored.value[key] || replacing[key];

const merchantKeyField = computed(() => {
    if (isAlipay.value) return { label: '应用私钥', placeholder: '支付宝开放平台里生成的应用私钥' };
    if (isAggregator.value) return { label: '支付密钥', placeholder: '云购后台的支付密钥' };
    return { label: '商户私钥', placeholder: '-----BEGIN PRIVATE KEY-----\n...\n-----END PRIVATE KEY-----' };
});

const pickChannel = (channel: PayChannel) => {
    draft.pay_channel = channel;
    // A direct channel collects in its own wallet; the aggregator keeps the wallet picked for it.
    if (channel !== 'Aggregator') draft.wallet = channel;
};

// A disabled config cannot be the default.
const setEnabled = (value: boolean) => {
    draft.enabled = value;
    if (!value) draft.is_default = false;
};

// Hints for values typed but not valid; empty required fields are caught on saving.
const invalid = computed(() => {
    const apiV3 = draft.api_v3_key.trim();
    const keyId = draft.channel_key_id.trim();
    const cap = draft.daily_cap.trim();
    const capFen = cap ? parseYuanToFen(cap) : null;
    return {
        name: nameChars.value > MERCHANT_NAME_MAX_CHARS ? `最多 ${MERCHANT_NAME_MAX_CHARS} 个字` : '',
        api_v3_key: isWeChat.value && apiV3 && apiV3.length !== WECHAT_API_V3_KEY_LENGTH ? `APIv3 密钥是 ${WECHAT_API_V3_KEY_LENGTH} 位` : '',
        channel_key_id: usesPubKey.value && keyId && !keyId.startsWith(WECHAT_PUB_KEY_ID_PREFIX) ? `以 ${WECHAT_PUB_KEY_ID_PREFIX} 开头` : '',
        daily_cap: cap && (capFen === null || capFen < 1) ? '以元填，最多两位小数' : '',
    };
});

const missing = computed(() => {
    const fields: Array<[string, string, boolean]> = [
        ['名称', draft.name, true],
        ['商户号', draft.merchant_id, !isEdit.value],
        ['AppID', draft.app_id, !isEdit.value && !isAggregator.value],
        ['商户证书序列号', draft.merchant_key_serial, isWeChat.value],
        [merchantKeyField.value.label, draft.merchant_key, !keyStored.value.merchant_key],
        ['APIv3 密钥', draft.api_v3_key, isWeChat.value && !keyStored.value.api_v3_key],
        ['公钥 ID', draft.channel_key_id, usesPubKey.value],
        ['微信支付公钥', draft.channel_key, usesPubKey.value],
        ['支付宝公钥', draft.channel_key, isAlipay.value],
    ];
    return fields.filter(([, value, required]) => required && !value.trim()).map(([label]) => label);
});

const applyView = (view: MerchantConfigView) => {
    current.value = view;
    Object.assign(draft, {
        name: view.name,
        pay_channel: view.pay_channel,
        wallet: view.wallet,
        merchant_id: view.merchant_id,
        app_id: view.app_id,
        merchant_key: '',
        merchant_key_serial: view.merchant_key_serial,
        api_v3_key: '',
        verify_mode: view.verify_mode || 'PubKey',
        channel_key_id: view.channel_key_id,
        channel_key: view.channel_key,
        daily_cap: view.daily_cap_minor === null ? '' : fenToYuanText(view.daily_cap_minor),
        is_default: view.is_default,
        enabled: view.status === 'Enabled',
    });
};

// There is no single-config read: the edit form finds its config in the owner's list.
const load = async () => {
    if (!isEdit.value) return;
    loading.value = true;
    loadError.value = '';
    try {
        const res = await api.get<MerchantConfigListResponse>('system/merchant-configs');
        const view = (res.data?.items ?? []).find(item => item.merchant_config_id === props.configId);
        if (!view) {
            toast.warning('这套收款配置不存在或已被删除');
            router.replace(PAYMENTS_TAB_PATH);
            return;
        }
        applyView(view);
    } catch (error: unknown) {
        loadError.value = getErrorMessage(error, '读取收款配置失败');
    } finally {
        loading.value = false;
    }
};

onMounted(load);

const buildBody = (): MerchantConfigUpdateBody => {
    const cap = draft.daily_cap.trim();
    return {
        name: draft.name.trim(),
        merchant_key: keyOpen('merchant_key') ? draft.merchant_key.trim() : '',
        merchant_key_serial: isWeChat.value ? draft.merchant_key_serial.trim() : '',
        api_v3_key: isWeChat.value && keyOpen('api_v3_key') ? draft.api_v3_key.trim() : '',
        verify_mode: isWeChat.value ? draft.verify_mode : '',
        channel_key_id: usesPubKey.value ? draft.channel_key_id.trim() : '',
        channel_key: usesPubKey.value || isAlipay.value ? draft.channel_key.trim() : '',
        daily_cap_minor: cap ? parseYuanToFen(cap) : null,
        is_default: draft.enabled && draft.is_default,
        enabled: draft.enabled,
    };
};

// Saving never waits for the test: the result comes back with the saved config and is told here.
const announce = (saved: MerchantConfigView, retested: boolean) => {
    const done = isEdit.value ? '已保存' : '已新建';
    if (!retested || saved.test_status === 'untested') toast.success(done);
    else if (saved.test_status === 'pass') toast.success(`${done}，测通通过`);
    else toast.warning(`${done}，测通失败${saved.test_message ? `：${saved.test_message}` : ''}`);
};

const save = async () => {
    if (missing.value.length > 0) { toast.warning(`请填写：${missing.value.join('、')}`); return; }
    const problem = Object.values(invalid.value).find(Boolean);
    if (problem) { toast.warning(problem); return; }
    const body = buildBody();
    saving.value = true;
    try {
        if (isEdit.value) {
            const res = await api.put<MerchantConfigView>(`system/merchant-configs/${encodeURIComponent(props.configId!)}`, body);
            announce(res.data, res.data.tested_at !== current.value?.tested_at);
        } else {
            const create: MerchantConfigCreateBody = {
                ...body,
                pay_channel: draft.pay_channel,
                wallet: draft.wallet,
                merchant_id: draft.merchant_id.trim(),
                app_id: isAggregator.value ? '' : draft.app_id.trim(),
            };
            const res = await api.post<MerchantConfigView>('system/merchant-configs', create);
            announce(res.data, true);
        }
        router.push(PAYMENTS_TAB_PATH);
    } catch (error: unknown) {
        // Refusals such as a duplicate merchant ID or a certificate that would not download keep the form.
        toast.error(getErrorMessage(error, isEdit.value ? '保存失败' : '新建失败'));
    } finally {
        saving.value = false;
    }
};
</script>

<template>
    <div class="flex min-w-0 flex-1 flex-col">
        <div :ref="scrollbarAlignment.setScrollContainer" :data-testid="isEdit ? 'system-merchant-edit-page' : 'system-merchant-add-page'" class="flex-1 overflow-y-auto p-3 md:p-4 animate-in fade-in duration-300">
            <div :ref="scrollbarAlignment.setContentContainer" class="space-y-3 md:space-y-4">
                <ListLoadingState v-if="loading" />
                <ListErrorState v-else-if="loadError" title="收款配置暂时不可用" :message="loadError" @retry="load" />
                <template v-else-if="!isEdit || current">
                    <!-- Basic -->
                    <Card class="app-content-panel shadow-none border-muted">
                        <CardContent class="p-4">
                            <div class="mb-4 flex items-center space-x-2">
                                <CreditCard class="h-4 w-4 text-primary" />
                                <span class="font-bold">基本信息</span>
                            </div>
                            <div data-testid="merchant-form-basic" class="grid gap-4 md:grid-cols-2">
                                <div class="min-w-0 space-y-1.5">
                                    <div class="flex h-5 items-center justify-between gap-2">
                                        <Label for="merchant-form-name" class="text-xs">名称<span class="ml-0.5 text-destructive">*</span></Label>
                                        <span data-testid="merchant-form-name-count" class="text-[11px] tabular-nums text-muted-foreground">{{ nameChars }}/{{ MERCHANT_NAME_MAX_CHARS }}</span>
                                    </div>
                                    <Input
                                        id="merchant-form-name"
                                        v-model="draft.name"
                                        data-testid="merchant-form-name"
                                        :maxlength="MERCHANT_NAME_MAX_CHARS"
                                        autocomplete="off"
                                        placeholder="用于区分多套配置，如：公司 A 微信"
                                        :class="inputClass"
                                    />
                                    <p v-if="invalid.name" data-testid="merchant-form-name-invalid" class="truncate text-[11px] text-warning">{{ invalid.name }}</p>
                                </div>
                                <div class="min-w-0 space-y-1.5">
                                    <div class="flex h-5 items-center">
                                        <span id="merchant-form-channel-label" class="text-xs font-medium leading-none">渠道</span>
                                    </div>
                                    <output v-if="isEdit" data-testid="merchant-form-channel-readonly" :class="readonlyClass">{{ PAY_CHANNEL_LABELS[draft.pay_channel] }}</output>
                                    <SegmentedSlider
                                        v-else
                                        :model-value="draft.pay_channel"
                                        :options="channelOptions"
                                        aria-labelledby="merchant-form-channel-label"
                                        data-test-id="merchant-form-channel"
                                        @update:model-value="pickChannel"
                                    />
                                </div>
                                <div class="min-w-0 space-y-1.5">
                                    <div class="flex h-5 items-center">
                                        <Label for="merchant-form-merchant-id" class="text-xs">商户号<span v-if="!isEdit" class="ml-0.5 text-destructive">*</span></Label>
                                    </div>
                                    <output v-if="isEdit" data-testid="merchant-form-merchant-id-readonly" :class="[readonlyClass, 'font-mono text-xs']">{{ draft.merchant_id }}</output>
                                    <Input
                                        v-else
                                        id="merchant-form-merchant-id"
                                        v-model="draft.merchant_id"
                                        data-testid="merchant-form-merchant-id"
                                        autocomplete="off"
                                        spellcheck="false"
                                        :placeholder="MERCHANT_ID_PLACEHOLDERS[draft.pay_channel]"
                                        :class="[...inputClass, 'font-mono text-xs']"
                                    />
                                </div>
                                <div v-if="isAggregator" class="min-w-0 space-y-1.5">
                                    <div class="flex h-5 items-center">
                                        <span id="merchant-form-wallet-label" class="text-xs font-medium leading-none">钱包</span>
                                    </div>
                                    <output v-if="isEdit" data-testid="merchant-form-wallet-readonly" :class="readonlyClass">{{ PAY_WALLET_LABELS[draft.wallet] }}</output>
                                    <SegmentedSlider
                                        v-else
                                        v-model="draft.wallet"
                                        :options="walletOptions"
                                        aria-labelledby="merchant-form-wallet-label"
                                        data-test-id="merchant-form-wallet"
                                    />
                                </div>
                            </div>
                        </CardContent>
                    </Card>

                    <!-- Keys -->
                    <Card class="app-content-panel shadow-none border-muted">
                        <CardContent class="p-4">
                            <div class="mb-4 flex items-center space-x-2">
                                <KeyRound class="h-4 w-4 text-primary" />
                                <span class="font-bold">密钥</span>
                            </div>
                            <div data-testid="merchant-form-keys" class="grid gap-4 md:grid-cols-2">
                                <div v-if="!isAggregator" class="min-w-0 space-y-1.5">
                                    <div class="flex h-5 items-center">
                                        <Label for="merchant-form-app-id" class="text-xs">AppID<span v-if="!isEdit" class="ml-0.5 text-destructive">*</span></Label>
                                    </div>
                                    <output v-if="isEdit" data-testid="merchant-form-app-id-readonly" :class="[readonlyClass, 'font-mono text-xs']">{{ draft.app_id }}</output>
                                    <Input
                                        v-else
                                        id="merchant-form-app-id"
                                        v-model="draft.app_id"
                                        data-testid="merchant-form-app-id"
                                        autocomplete="off"
                                        spellcheck="false"
                                        :placeholder="isWeChat ? '公众号或小程序的 AppID，如 wx1234…' : '支付宝开放平台应用的 AppID'"
                                        :class="[...inputClass, 'font-mono text-xs']"
                                    />
                                </div>

                                <template v-if="isWeChat">
                                    <div class="min-w-0 space-y-1.5">
                                        <div class="flex h-5 items-center">
                                            <Label for="merchant-form-serial" class="text-xs">商户证书序列号<span class="ml-0.5 text-destructive">*</span></Label>
                                        </div>
                                        <Input
                                            id="merchant-form-serial"
                                            v-model="draft.merchant_key_serial"
                                            data-testid="merchant-form-serial"
                                            autocomplete="off"
                                            spellcheck="false"
                                            placeholder="商户 API 证书的序列号"
                                            :class="[...inputClass, 'font-mono text-xs']"
                                        />
                                    </div>
                                    <MerchantSecretField
                                        id="merchant-form-api-v3-key"
                                        v-model="draft.api_v3_key"
                                        v-model:replacing="replacing.api_v3_key"
                                        label="APIv3 密钥"
                                        :placeholder="`${WECHAT_API_V3_KEY_LENGTH} 位，商户平台里设置`"
                                        :stored="keyStored.api_v3_key"
                                        :invalid="invalid.api_v3_key"
                                    />
                                    <div class="min-w-0 space-y-1.5">
                                        <div class="flex h-5 items-center">
                                            <span id="merchant-form-verify-label" class="text-xs font-medium leading-none">验签方式</span>
                                        </div>
                                        <SegmentedSlider
                                            v-model="draft.verify_mode"
                                            :options="verifyOptions"
                                            aria-labelledby="merchant-form-verify-label"
                                            data-test-id="merchant-form-verify"
                                        />
                                    </div>
                                </template>

                                <MerchantSecretField
                                    id="merchant-form-merchant-key"
                                    v-model="draft.merchant_key"
                                    v-model:replacing="replacing.merchant_key"
                                    :class="!isAggregator && 'md:col-span-2'"
                                    :label="merchantKeyField.label"
                                    :placeholder="merchantKeyField.placeholder"
                                    :stored="keyStored.merchant_key"
                                    :multiline="!isAggregator"
                                />

                                <template v-if="usesPubKey">
                                    <div class="min-w-0 space-y-1.5 md:col-span-2">
                                        <div class="flex h-5 items-center">
                                            <Label for="merchant-form-key-id" class="text-xs">公钥 ID<span class="ml-0.5 text-destructive">*</span></Label>
                                        </div>
                                        <Input
                                            id="merchant-form-key-id"
                                            v-model="draft.channel_key_id"
                                            data-testid="merchant-form-key-id"
                                            autocomplete="off"
                                            spellcheck="false"
                                            :placeholder="`${WECHAT_PUB_KEY_ID_PREFIX}…`"
                                            :class="[...inputClass, 'font-mono text-xs']"
                                        />
                                        <p v-if="invalid.channel_key_id" data-testid="merchant-form-key-id-invalid" class="truncate text-[11px] text-warning">{{ invalid.channel_key_id }}</p>
                                    </div>
                                </template>
                                <div
                                    v-else-if="isWeChat"
                                    data-testid="merchant-form-cert-note"
                                    class="flex min-w-0 items-center gap-2 rounded-md border border-primary/30 bg-primary/5 px-3 py-2 text-xs text-foreground md:col-span-2"
                                >
                                    <Info class="h-3.5 w-3.5 shrink-0 text-primary" />
                                    <span class="hidden sm:inline">保存时用上面的密钥下载平台证书，下载不成存不下</span>
                                    <span class="sm:hidden">保存时下载平台证书，下载不成存不下</span>
                                </div>

                                <div v-if="usesPubKey || isAlipay" class="min-w-0 space-y-1.5 md:col-span-2">
                                    <div class="flex h-5 items-center">
                                        <Label for="merchant-form-channel-key" class="text-xs">{{ isAlipay ? '支付宝公钥' : '微信支付公钥' }}<span class="ml-0.5 text-destructive">*</span></Label>
                                    </div>
                                    <Textarea
                                        id="merchant-form-channel-key"
                                        v-model="draft.channel_key"
                                        data-testid="merchant-form-channel-key"
                                        autocomplete="off"
                                        spellcheck="false"
                                        :placeholder="isAlipay ? '支付宝开放平台里的支付宝公钥' : '-----BEGIN PUBLIC KEY-----\n...\n-----END PUBLIC KEY-----'"
                                        :class="['h-24 resize-none font-mono text-xs', dialogTextareaClass]"
                                    />
                                </div>
                            </div>
                        </CardContent>
                    </Card>

                    <!-- Collection -->
                    <Card class="app-content-panel shadow-none border-muted">
                        <CardContent class="p-4">
                            <div class="mb-4 flex items-center space-x-2">
                                <SlidersHorizontal class="h-4 w-4 text-primary" />
                                <span class="font-bold">收款设置</span>
                            </div>
                            <div data-testid="merchant-form-collect" class="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
                                <div class="min-w-0 space-y-1.5">
                                    <div class="flex h-5 items-center">
                                        <Label for="merchant-form-cap" class="text-xs">每日上限</Label>
                                    </div>
                                    <div class="relative">
                                        <span class="pointer-events-none absolute inset-y-0 left-3 flex items-center text-xs text-muted-foreground">¥</span>
                                        <Input
                                            id="merchant-form-cap"
                                            v-model="draft.daily_cap"
                                            data-testid="merchant-form-cap"
                                            inputmode="decimal"
                                            autocomplete="off"
                                            placeholder="空着不限"
                                            :class="[...inputClass, 'pl-7 font-mono text-xs']"
                                        />
                                    </div>
                                    <p v-if="invalid.daily_cap" data-testid="merchant-form-cap-invalid" class="truncate text-[11px] text-warning">{{ invalid.daily_cap }}</p>
                                </div>
                                <div class="min-w-0 space-y-1.5">
                                    <div class="flex h-5 items-center">
                                        <Label for="merchant-form-default" class="text-xs">设为默认</Label>
                                    </div>
                                    <div data-testid="merchant-form-default-box" :class="switchBoxClass">
                                        <Switch
                                            id="merchant-form-default"
                                            data-testid="merchant-form-default"
                                            :model-value="draft.is_default"
                                            :disabled="!draft.enabled"
                                            @update:model-value="value => draft.is_default = value"
                                        />
                                        <span class="truncate text-xs text-muted-foreground">{{ draft.enabled ? '同渠道同钱包只留一套默认' : '停用的不能设为默认' }}</span>
                                    </div>
                                </div>
                                <div class="min-w-0 space-y-1.5">
                                    <div class="flex h-5 items-center">
                                        <Label for="merchant-form-enabled" class="text-xs">启用</Label>
                                    </div>
                                    <div data-testid="merchant-form-enabled-box" :class="switchBoxClass">
                                        <Switch
                                            id="merchant-form-enabled"
                                            data-testid="merchant-form-enabled"
                                            :model-value="draft.enabled"
                                            @update:model-value="setEnabled"
                                        />
                                        <span class="truncate text-xs text-muted-foreground">{{ draft.enabled ? '启用后各线才能挑它' : '停用后不再用它收款' }}</span>
                                    </div>
                                </div>
                            </div>
                        </CardContent>
                    </Card>
                </template>
            </div>
        </div>

        <!-- Actions go to the layout footer, like the other 系统设置 tabs. -->
        <Teleport to="#page-footer-actions" defer>
            <div data-testid="merchant-form-footer" class="flex w-full items-center justify-between gap-2">
                <Button variant="ghost" size="sm" class="h-9 px-3 text-xs font-bold text-muted-foreground transition-colors hover:bg-primary/5 hover:text-primary" @click="router.push(PAYMENTS_TAB_PATH)">
                    <ArrowLeft class="w-3.5 h-3.5 mr-1.5" />返回列表
                </Button>
                <Button
                    data-testid="merchant-form-save"
                    size="sm"
                    :disabled="saving || loading || Boolean(loadError)"
                    class="h-9 px-6 text-xs font-bold shadow-md bg-primary text-primary-foreground transition-all duration-200 hover:bg-primary/90 hover:shadow-lg hover:shadow-primary/20"
                    @click="save"
                >
                    <Loader2 v-if="saving" class="w-3.5 h-3.5 mr-1.5 animate-spin" />
                    保存配置
                </Button>
            </div>
        </Teleport>
    </div>
</template>
