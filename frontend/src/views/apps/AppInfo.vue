/******************************************************************************
 *  File: frontend/src/views/apps/AppInfo.vue
 *  Description: Vue component AppInfo for AppInfo, with script setup and template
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

<script setup lang="ts">
import { ref, onMounted, onUnmounted, reactive, computed, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import api from '@/lib/axios';
import AppBusinessConfigCard from './components/AppBusinessConfigCard.vue';
import AppConfigGuideCard from './components/AppConfigGuideCard.vue';
import AppDeviceSessionCard from './components/AppDeviceSessionCard.vue';
import AppInfoFooterBar from './components/AppInfoFooterBar.vue';
import AppExtensionFeaturesCard from './components/AppExtensionFeaturesCard.vue';
import AppInfoHelpDialog from './components/AppInfoHelpDialog.vue';
import AppShopLinkDialog from './components/AppShopLinkDialog.vue';
import AppProductLineCard from './components/AppProductLineCard.vue';
import AppUserTierCard from './components/AppUserTierCard.vue';
import AppTrialConfigCard from './components/AppTrialConfigCard.vue';
import AppVersionManagementPanel from './components/AppVersionManagementPanel.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import { Badge } from '@/components/ui/badge';
import HoverTooltip from '@/components/HoverTooltip.vue';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { Zap, Settings2, ChartNoAxesColumnIncreasing, Target, Package } from 'lucide-vue-next';
import { useLineDeviceSession } from '@/composables/useLineDeviceSession';
import { useLinePolicy } from '@/composables/useLinePolicy';
import {
    DEFAULT_LINE_EDITIONS,
    DEFAULT_LINE_LEVEL,
    DEFAULT_LINE_SIGNUP,
    DEFAULT_LINE_STORE,
    LINE_EDITION_KEYS,
    LINE_LEVEL_KEYS,
    LINE_SIGNUP_KEYS,
    LINE_STORE_KEYS,
    type LineEditionSet,
    type LineLevelPolicy,
    type LineSignupPolicy,
    type LineStorePolicy,
} from '@/types/linePolicy';
import type { OAuthAppView } from '@/types/oauthApp';
import type { SenderConfigView } from '@/types/senderConfig';
import { OAUTH_TAB_PATH, SENDER_TAB_PATH } from '@/views/system/settingsPaths';
import { useClipboard } from '@vueuse/core';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import { useToast } from '@/composables/useToast';
import { useConfirm } from '@/composables/useConfirm';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { getErrorMessage } from '@/utils/errors';
import { useAppStore } from '@/stores/app';

const route = useRoute();
const router = useRouter();
const appStore = useAppStore();
const { copy } = useClipboard();
const toast = useToast();
const { confirm } = useConfirm();
const appInfoScrollbarAlignment = useScrollbarContentAlignment();

// Types & State
interface AppConfig {
    name: string; description: string; login_mode: string; billing_mode: string;
    market_enabled: boolean; app_id: string; shop_key?: string; updated_at: string;
    // 商城扩展配置
    market_allow_refund: boolean;  // 允许退款
    promotion_enabled: boolean;    // 优惠活动
    enterprise_enabled: boolean;   // Accepts enterprise (floating-seat) authorization; stored only for now
    risk_level: string;            // relaxed | standard | strict; stored only for now
    // 代理商配置
    agent_enabled: boolean;        // 代理商系统
    // 云功能配置
    cloud_enabled: boolean;        // 云功能
}

type AnimationState = 'none' | 'enabled' | 'disabled';
type BillingModeAnimation = 'none' | 'time' | 'points';
type LoginModeAnimation = 'none' | 'account' | 'card' | 'hardkey';

// 卡类选项（模拟数据）
const loading = ref(true);
const saving = ref(false);
const shopLinkEncrypted = ref(false);
const shopAliasDraft = ref('');
const shopAliasDialogDraft = ref('');
const shopAliasSaving = ref(false);
const shopAliasDialogOpen = ref(false);
let shopLinkAnimationTimer: ReturnType<typeof setTimeout> | null = null;

const allowTrialAnimation = ref<AnimationState>('none');
const marketAnimation = ref<AnimationState>('none');
const billingModeAnimation = ref<BillingModeAnimation>('none');
const loginModeAnimation = ref<LoginModeAnimation>('none');
const loginModeWarning = ref<string>('');
const app = ref<AppConfig | null>(null);
const infoDialog = ref<{ open: boolean; title: string; content: string[]; paged: boolean; currentIndex: number }>({
    open: false, title: '', content: [], paged: false, currentIndex: 0
});
const form = reactive<Partial<AppConfig>>({
    login_mode: 'account,card',
    market_allow_refund: false,
    promotion_enabled: true,
    agent_enabled: true,
    cloud_enabled: true,
    enterprise_enabled: false,
    risk_level: 'standard'
});

// 商城配置动画
const allowRefundAnimation = ref<AnimationState>('none');
const promotionAnimation = ref<AnimationState>('none');
const agentAnimation = ref<AnimationState>('none');
const cloudAnimation = ref<AnimationState>('none');

const allowRefundChecked = computed(() => form.market_allow_refund === true);
const promotionChecked = computed(() => form.promotion_enabled === true);
const agentChecked = computed(() => form.agent_enabled === true);
const cloudChecked = computed(() => form.cloud_enabled === true);

const toggleAllowRefund = (v: boolean) => {
    form.market_allow_refund = v;
    allowRefundAnimation.value = v ? 'enabled' : 'disabled';
    setTimeout(() => allowRefundAnimation.value = 'none', 600);
    v ? toast.enabled('已开启允许退款') : toast.disabled('已关闭允许退款');
};

const togglePromotion = (v: boolean) => {
    form.promotion_enabled = v;
    promotionAnimation.value = v ? 'enabled' : 'disabled';
    setTimeout(() => promotionAnimation.value = 'none', 600);
    v ? toast.enabled('已开启优惠活动') : toast.disabled('已关闭优惠活动');
};

const toggleAgent = (v: boolean) => {
    form.agent_enabled = v;
    agentAnimation.value = v ? 'enabled' : 'disabled';
    setTimeout(() => agentAnimation.value = 'none', 600);
    v ? toast.enabled('已开启游商机构') : toast.disabled('已关闭游商机构');
};

const toggleCloud = (v: boolean) => {
    form.cloud_enabled = v;
    cloudAnimation.value = v ? 'enabled' : 'disabled';
    setTimeout(() => cloudAnimation.value = 'none', 600);
    v ? toast.enabled('已开启云端业务') : toast.disabled('已关闭云端业务');
};

const helpInfo = {
    business: {
        title: '业务配置说明',
        content: [
            '【软件名称】用于在后台和客户端显示的软件标识名称。\n\n建议：使用简洁易记的名称，避免特殊字符。',
            '【软件标识】系统生成的唯一标识，创建后不可修改。\n\n• 用于 API 调用和客户端对接\n• 点击右侧按钮即可复制',
            '【收费模式】决定软件的计费方式。\n\n• 计时模式：按使用时长计费，适合会员订阅类软件\n• 计点模式：按功能调用次数计费，适合工具类软件\n\n提示：切换模式不影响用户已有余额，两种余额独立计算。',
            '【授权方式】决定用户如何登录使用软件。\n\n• 账密模式：用户注册账号密码登录，适合需要用户体系的场景\n• 卡密模式：用户直接使用卡密登录，适合快速分发授权\n\n建议：两种方式可同时开启，满足不同用户需求。'
        ]
    },
    billing: {
        title: '收费模式说明',
        content: [
            '计时模式：按用户使用时长计费，适合订阅制软件。用户购买后获得一定天数的使用权限。',
            '计点模式：按功能调用次数计费，适合工具类软件。用户购买点数，每次使用功能扣除相应点数。'
        ]
    },
    login: {
        title: '授权方式说明',
        content: [
            '账号密码：用户通过注册的账号和密码登录，适合需要用户管理的场景。',
            '卡密模式：用户通过购买的卡密直接登录，无需注册账号，适合一次性授权场景。',
            '提示：可同时开启两种方式，满足不同用户需求。'
        ]
    },
    device: {
        title: '设备会话说明',
        content: [
            '【会话节奏】\n\n• 绝对超时：从首次登录起算的硬上限，心跳保活和会话重建都不能延长，到期后用户需重新输入口令。留空使用平台默认，不能设为无限；财务医疗类可以调紧，单机工具可以放宽。\n• 会话限速：每个会话每分钟允许的日常请求数，心跳不计；留空使用平台默认，不能超过平台上限。\n• 硬件-离线宽限：断网后还能继续使用多久，单位天 / 周 / 月，最长 30 天；开启硬件授权时默认 3 天，填 0 为断网即停；只对硬件狗登录有意义。改小后下次握手即生效。',
            '【个人-设备限制】\n\n• 单机 / 多机：单机只绑一台设备；多机最多绑定「多机上限」台，满额后新设备登录按超出机制处理：拒绝新机，或踢掉最早的一台。设备绑满后换进新设备算一次换机，只退出登录不会空出名额。\n• 换机策略：免费——每个周期内限次免费换机，用完即拒绝；付费——每次换机都付费（扣费转绑按收费模式扣点数或时长，买卡转绑需使用换绑卡）；混合——先用免费次数，用完再付费。踢旧迎新只能选免费。\n• 免费换机规则：「每 N 月/季/年可免费换 M 次，两次至少间隔 X」。周期按自然月、季、年计算（每月 1 日、每季首日、每年 1 月 1 日重置）；换机间隔填 0 为不限制，且不能长到周期内的免费次数用不完（如每月 3 次，间隔最多 10 天）。付费换机不受间隔限制，也不占免费次数。',
            '【证书锁定】\n\n• 严格（默认）：客户端只接受预期的服务端证书，证书不符直接拒绝。\n• 宽松：客户网络里有证书代理等特殊环境时才使用。\n\n注意：设备会话配置目前只保存，新协议上线后才会生效；在此之前客户端仍按旧版规则校验。'
        ]
    },
    trial: {
        title: '注册配置说明',
        content: [
            '【注册开关】关闭后客户端不再开放自助注册，注册方式与注册福利随之停用。\n\n【闲号清理】从未付费、且在所选时长内一直没有登录的账号会被自动清除；默认关闭。\n\n【用户协议】填写你自己的用户协议链接，客户端注册页会展示「注册即同意」。',
            '【注册方式】决定新用户怎么自助注册。\n\n• 扫码注册：用微信、QQ、抖音扫码登录即自动注册\n• 账号注册：用邮箱或手机号注册，需验证码验证\n• 混合注册：两种都开放，客户端优先展示扫码注册\n\n提示：每组至少保留一个平台或账号类型。',
            '【福利开关】控制新用户注册后是否获得福利。\n\n• 开启后：新用户注册时可获得赠送时长/点数\n• 关闭后：注册福利将被禁用\n\n建议：商业软件建议开启，以吸引潜在客户。',
            '【注册福利】新用户注册后自动获得的体验额度。\n\n• 赠送时长：适用于计时模式，单位可选分 / 时 / 天，建议 30-60 分钟\n• 赠送点数：适用于计点模式，建议 10-50 点\n\n提示：只显示并发放与收费模式对应的一项，计时送时长，计点送点数。\n\n• 起始 / 结束时间：福利只在这段时间内发放，留空表示不限；「当前状态」显示未开始、进行中或已结束。'
        ]
    },
    market: {
        title: '扩展功能说明',
        content: [
            '【在线商城】用户自助购买卡密的功能。\n\n• 优惠活动：开启促销、折扣等营销功能\n• 允许退款：买家可发起退款申请，由你在后台审批\n• 退款时限：付款后多少小时内可以申请退款\n\n提示：收款后自动发卡，无需设置。',
            '【云端业务】云端服务的线级总闸。\n\n开着时终端可以：\n• 读动态配置：远程修改客户端参数，不用发新版\n• 取直链：教程视频、资源下载的地址\n• 存取凭证托管：用户自己的第三方存储账号\n• 上报埋点：在"遥测查询"里查看\n• 收你手动发的消息\n\n关掉时上面这些全部暂停，已有配置都留着，打开即恢复；服务端自动写的场景消息照发。',
            '【游商机构】多级分销体系支持。\n\n开启后可使用：\n• 代理商管理：添加和管理代理商\n• 供货管理：设置代理进货价格和配额\n• 提卡审计：追踪代理的卡密提取记录\n\n适合需要渠道分销的商业模式。'
        ]
    }
};

const showHelp = (type: 'business' | 'billing' | 'login' | 'device' | 'trial' | 'market', startIndex = 0) => {
    const info = helpInfo[type];
    const pagedTypes = ['business', 'device', 'trial', 'market'];
    infoDialog.value = {
        open: true,
        title: info.title,
        content: info.content,
        paged: pagedTypes.includes(type),
        currentIndex: Math.min(startIndex, info.content.length - 1)
    };
};

// Old links used ?tab=security for the tab now called "设备会话".
const currentTab = computed(() => {
    const tab = (route.query.tab as string) || 'basic';
    return tab === 'security' ? 'device' : tab;
});

const deviceSession = useLineDeviceSession();

const loadDeviceSession = async (appId: string) => {
    try {
        await deviceSession.load(appId);
    } catch {
        // The tab renders deviceSession.loadError with a retry action.
    }
};

// Per-line policies, each saved as a whole: sign-up and store on the 营销策略 tab,
// user levels and product lines on the 阶梯分级 tab.
const signupPolicy = useLinePolicy<LineSignupPolicy>('signup', LINE_SIGNUP_KEYS, DEFAULT_LINE_SIGNUP, '注册配置');
const storePolicy = useLinePolicy<LineStorePolicy>('store', LINE_STORE_KEYS, DEFAULT_LINE_STORE, '商城配置');
const levelPolicy = useLinePolicy<LineLevelPolicy>('level', LINE_LEVEL_KEYS, DEFAULT_LINE_LEVEL, '用户分级');
type LinePolicyHandle = Pick<typeof signupPolicy, 'loading' | 'loadError' | 'isDirty' | 'load' | 'save'>;
const editionPolicy = useLinePolicy<LineEditionSet>('editions', LINE_EDITION_KEYS, DEFAULT_LINE_EDITIONS, '产品分线');
// Level settings save before product lines, so a new level count is in place first.
const linePolicies: LinePolicyHandle[] = [signupPolicy, storePolicy, levelPolicy, editionPolicy];
const firstLoadError = (policies: LinePolicyHandle[]) => policies.map(policy => policy.loadError.value).find(Boolean) ?? '';
const marketingPoliciesLoading = computed(() => signupPolicy.loading.value || storePolicy.loading.value);
const marketingPoliciesError = computed(() => firstLoadError([signupPolicy, storePolicy]));
const tierPoliciesLoading = computed(() => levelPolicy.loading.value || editionPolicy.loading.value);
const tierPoliciesError = computed(() => firstLoadError([levelPolicy, editionPolicy]));
// The product line card offers the same levels as the user tier card.
const userTierCount = computed(() => levelPolicy.draft.level_count);

// The owner's sign-in apps, so 注册配置 can say which ticked scan platforms still lack one.
// Left undefined when they cannot be read; the card then shows no status.
const oauthApps = ref<OAuthAppView[] | undefined>(undefined);
const loadOAuthApps = async () => {
    try {
        const res = await api.get<{ items: OAuthAppView[] }>('system/oauth-apps');
        oauthApps.value = res.data.items ?? [];
    } catch {
        oauthApps.value = undefined;
    }
};

// The owner's sending services, so 注册配置 can say which ticked account kinds cannot get a code.
// Left undefined when they cannot be read; the card then shows no status.
const senderConfigs = ref<SenderConfigView[] | undefined>(undefined);
const loadSenderConfigs = async () => {
    try {
        const res = await api.get<{ items: SenderConfigView[] }>('system/sender-configs');
        senderConfigs.value = res.data.items ?? [];
    } catch {
        senderConfigs.value = undefined;
    }
};

const loadLinePolicies = async (appId: string) => {
    // Failures surface through each policy's loadError; the tab offers a retry.
    await Promise.allSettled(linePolicies.map(policy => policy.load(appId)));
};

const switchTab = (tab: string) => {
    router.replace({ query: { ...route.query, tab } });
};

// ========== 其他 ==========
// 使用 ref 缓存列表数据，避免 form 任意字段变化都触发重新计算
const loginModeList = ref<string[]>([]);

// 监听源数据变化时更新列表
watch(() => form.login_mode, (v) => {
    loginModeList.value = v?.split(',').filter(Boolean) || [];
}, { immediate: true });

const allowTrialChecked = computed(() => signupPolicy.draft.gift_enabled === true);
const marketEnabledChecked = computed(() => form.market_enabled === true);

const resolveAppId = async (): Promise<string | null> => {
    const routeId = typeof route.query.id === 'string' ? route.query.id : '';
    if (routeId) return routeId;

    if (!appStore.currentAppId) {
        await appStore.fetchApps();
    }

    if (appStore.currentAppId) {
        router.replace({ query: { ...route.query, id: appStore.currentAppId } });
        return appStore.currentAppId;
    }

    toast.error('请先创建应用');
    return null;
};

const fetchAppInfo = async () => {
    const id = await resolveAppId();
    if (!id) {
        return;
    }
    loading.value = true;
    try {
        const res = await api.get(`/apps/${id}`);
        app.value = res.data;
        shopAliasDraft.value = res.data.shop_key || '';
        Object.assign(form, res.data);
        void loadDeviceSession(id);
        void loadLinePolicies(id);
        void loadOAuthApps();
        void loadSenderConfigs();
    } catch (error: unknown) {
        toast.error(`加载失败: ${getErrorMessage(error, '应用不存在')}`);
    } finally {
        loading.value = false;
    }
};

// 监听路由参数变化，当应用ID变化时重新加载
watch(() => route.query.id, (newId, oldId) => {
    if (newId && newId !== oldId) {
        fetchAppInfo();
    }
});

const handleUpdate = async () => {
    const current = app.value;
    if (!current) return;
    saving.value = true;
    try {
        const saved = await api.put(`/apps/${current.app_id}`, form);
        // Move the unsaved-changes baseline to what the server now holds.
        if (saved.data?.app) {
            app.value = { ...current, ...saved.data.app };
        }
        if (shopAliasDraft.value.trim() && shopAliasDraft.value.trim() !== (app.value?.shop_key || '')) {
            const res = await api.put(`/apps/${current.app_id}/shop-alias`, { alias: shopAliasDraft.value.trim() });
            applyShopAliasUpdate(res.data.app);
        }
        await deviceSession.save();
        for (const policy of linePolicies) {
            await policy.save();
        }
        toast.success('配置已成功保存');
    } catch (error: unknown) {
        const errorMsg = getErrorMessage(error, '保存失败');
        toast.error(`保存失败: ${errorMsg}`);
    } finally {
        saving.value = false;
    }
};

// 检查是否有未保存的更改
const hasChanges = () => {
    if (!app.value) return false;

    // 需要比较的字段列表
    const fieldsToCompare: (keyof AppConfig)[] = [
        'name', 'description', 'login_mode', 'billing_mode', 'market_enabled',
        'market_allow_refund', 'promotion_enabled', 'agent_enabled', 'cloud_enabled', 'enterprise_enabled', 'risk_level'
    ];

    for (const field of fieldsToCompare) {
        const appValue = app.value[field];
        const formValue = form[field];

        // 比较值是否相同
        if (appValue !== formValue) {
            return true;
        }
    }

    if (shopAliasDraft.value.trim() !== (app.value.shop_key || '')) {
        return true;
    }

    return deviceSession.isDirty.value || linePolicies.some(policy => policy.isDirty.value);
};

const discardChanges = async () => {
    // 先检查是否有更改
    if (!hasChanges()) {
        toast.info('配置没有更改，无需放弃');
        return;
    }

    // 有更改，弹窗确认
    const confirmed = await confirm({
        title: '放弃更改',
        message: '确定要放弃所有未保存的更改吗？此操作不可撤销。',
        type: 'warning',
        confirmText: '放弃',
        cancelText: '继续编辑'
    });
    if (confirmed) {
        fetchAppInfo();
        toast.enabled('已恢复到上次保存的状态');
    }
};

const LOGIN_MODE_LABELS: Record<LoginModeAnimation, string> = {
    none: '',
    account: '账号密码',
    card: '卡密模式',
    hardkey: '硬件',
};

// Offline grace a line gets when hardware-key login is first turned on (3 days).
const DEFAULT_GRACE_WINDOW_SECONDS = 3 * 86400;

const toggleLoginMode = (item: Exclude<LoginModeAnimation, 'none'>) => {
    const modes = form.login_mode?.split(',').filter(Boolean) || [];
    const idx = modes.indexOf(item);
    const label = LOGIN_MODE_LABELS[item];
    if (idx > -1) {
        const remaining = modes.filter(mode => mode !== item);
        // A line serves at least one login mode.
        if (remaining.length === 0) {
            toast.warning('至少保留一种授权方式');
            loginModeWarning.value = item;
            setTimeout(() => loginModeWarning.value = '', 1000);
            return;
        }
        form.login_mode = remaining.join(',');
        toast.disabled(`已关闭「${label}」授权`);
        // The backend clears the stored offline grace window when hardware login is turned off.
        if (item === 'hardkey') deviceSession.update('grace_window_seconds', 0);
    } else {
        form.login_mode = [...modes, item].join(',');
        toast.enabled(`已开启「${label}」授权`);
        // Mirrors the backend: turning hardware login on gives an unset offline grace the default.
        if (item === 'hardkey' && deviceSession.draft.grace_window_seconds === 0) {
            deviceSession.update('grace_window_seconds', DEFAULT_GRACE_WINDOW_SECONDS);
        }
    }
    loginModeAnimation.value = item;
    setTimeout(() => loginModeAnimation.value = 'none', 600);
};

const enterpriseAnimation = ref<AnimationState>('none');

const RISK_LEVEL_LABELS: Record<string, string> = { relaxed: '宽松', standard: '标准', strict: '严格' };

const updateRiskLevel = (level: string) => {
    if (form.risk_level === level) return;
    form.risk_level = level;
    toast.success(`已切换为「${RISK_LEVEL_LABELS[level] ?? level}」风控档位`);
};

const toggleEnterprise = (enabled: boolean) => {
    form.enterprise_enabled = enabled;
    enterpriseAnimation.value = enabled ? 'enabled' : 'disabled';
    setTimeout(() => enterpriseAnimation.value = 'none', 600);
    enabled ? toast.enabled('已开启「企业」授权') : toast.disabled('已关闭「企业」授权');
};

const switchBillingMode = (mode: 'time' | 'points') => {
    if (form.billing_mode === mode) return;
    form.billing_mode = mode;
    billingModeAnimation.value = mode;
    setTimeout(() => billingModeAnimation.value = 'none', 600);
    toast.success(`已切换为「${mode === 'time' ? '计时' : '计点'}」模式`);
};

// The switch only offers full and bind_only; with sign-up off, existing identities can still bind.
const toggleAllowRegister = (v: boolean) => {
    signupPolicy.update('oauth_signup', v ? 'full' : 'bind_only');
    v ? toast.enabled('已开启注册') : toast.disabled('已关闭注册');
};

const toggleAllowTrial = (v: boolean) => {
    signupPolicy.update('gift_enabled', v);
    allowTrialAnimation.value = v ? 'enabled' : 'disabled';
    setTimeout(() => allowTrialAnimation.value = 'none', 600);
    v ? toast.enabled('已开启注册福利') : toast.disabled('已关闭注册福利');
};

const toggleMarket = (v: boolean) => {
    form.market_enabled = v;
    marketAnimation.value = v ? 'enabled' : 'disabled';
    setTimeout(() => marketAnimation.value = 'none', 600);
    v ? toast.enabled('已开启支持自购') : toast.disabled('已关闭支持自购');
};

// 销售链接
const shopUrl = computed(() => {
    const publicCode = shopAliasDraft.value || app.value?.shop_key || '';
    if (!publicCode) return '';
    return `${window.location.origin}/shop/${publicCode}`;
});

const shopUrlPrefix = computed(() => `${window.location.origin}/shop/`);

const shopLinkText = computed(() => {
    if (!marketEnabledChecked.value) {
        return '当前未启用商城，销售页面已移除~';
    }
    if (!shopUrl.value) {
        return '销售链接生成中，请刷新后重试';
    }
    return shopUrl.value;
});

watch(marketEnabledChecked, (enabled, previous) => {
    if (previous === undefined || enabled === previous) return;
    shopLinkEncrypted.value = true;
    if (shopLinkAnimationTimer) clearTimeout(shopLinkAnimationTimer);
    shopLinkAnimationTimer = setTimeout(() => {
        shopLinkEncrypted.value = false;
    }, 120);
});

const copyShopUrl = () => {
    if (!shopUrl.value) return;
    copy(shopUrl.value);
    toast.success('销售链接已复制');
};

const openShop = () => {
    if (!shopUrl.value) return;
    window.open(shopUrl.value, '_blank', 'noopener,noreferrer');
};

const applyShopAliasUpdate = (nextApp: AppConfig) => {
    app.value = { ...(app.value || nextApp), ...nextApp };
    shopAliasDraft.value = nextApp.shop_key || '';
    shopAliasDialogDraft.value = nextApp.shop_key || '';
    shopLinkEncrypted.value = true;
    if (shopLinkAnimationTimer) clearTimeout(shopLinkAnimationTimer);
    shopLinkAnimationTimer = setTimeout(() => {
        shopLinkEncrypted.value = false;
    }, 120);
};

const editShopUrl = () => {
    if (!app.value || shopAliasSaving.value) return;
    shopAliasDialogDraft.value = shopAliasDraft.value || app.value.shop_key || '';
    shopAliasDialogOpen.value = true;
};

const confirmShopUrl = () => {
    const nextCode = shopAliasDialogDraft.value.trim();
    if (!nextCode) return;
    shopAliasDraft.value = nextCode;
    shopAliasDialogOpen.value = false;
    shopLinkEncrypted.value = true;
    if (shopLinkAnimationTimer) clearTimeout(shopLinkAnimationTimer);
    shopLinkAnimationTimer = setTimeout(() => {
        shopLinkEncrypted.value = false;
    }, 120);
};

const randomizeShopAliasDraft = () => {
    const consonants = 'bcdfghjkmnpqrstvwxyz';
    const vowels = 'aeiou';
    const pick = (source: string) => source[Math.floor(Math.random() * source.length)] || source[0];
    const digits = Array.from({ length: 4 }, () => Math.floor(Math.random() * 10).toString()).join('');
    shopAliasDialogDraft.value = `${pick(consonants)}${pick(vowels)}${pick(consonants)}${pick(vowels)}-${digits}`;
};

const regenerateShopKey = async () => {
    if (!app.value || shopAliasSaving.value) return;
    shopAliasSaving.value = true;
    try {
        const res = await api.post(`/apps/${app.value.app_id}/shop-key/regenerate`);
        applyShopAliasUpdate(res.data.app);
        toast.success('销售链接已重新生成');
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '销售链接生成失败'));
    } finally {
        shopAliasSaving.value = false;
    }
};

const handleCopyAppId = () => {
    copy(app.value?.app_id || '');
    toast.success('已复制软件标识');
};

// 配置向导轮播
const guideTips = [
    '建议全开登录方式，以满足不同用户群体的需求',
    '计时模式适合订阅制，计点模式适合按次付费',
    '绝对超时从首次登录起算，心跳和会话重建都不能延长',
    '设备会话配置目前只保存，新协议上线后才会生效',
];
const currentTipIndex = ref(0);
let tipTimer: ReturnType<typeof setInterval> | null = null;

const startTipCarousel = () => {
    tipTimer = setInterval(() => {
        currentTipIndex.value = (currentTipIndex.value + 1) % guideTips.length;
    }, 4000);
};

onMounted(() => {
    fetchAppInfo();
    startTipCarousel();
});

onUnmounted(() => {
    if (tipTimer) clearInterval(tipTimer);
    if (shopLinkAnimationTimer) clearTimeout(shopLinkAnimationTimer);
});
</script>

<template>
    <!-- 容器占满全屏且禁止外部滚动 -->
    <div class="flex-1 flex flex-col h-full bg-transparent relative overflow-hidden">

        <ListLoadingState v-if="loading" class="flex-1 py-20" message="正在加载应用配置..." />

        <!-- 1. 独立滚动的内容区 -->
        <div v-else-if="app" :ref="appInfoScrollbarAlignment.setScrollContainer" data-testid="app-config-scroll" class="flex-1 overflow-y-auto overflow-x-hidden px-3 pb-3 pt-2 md:px-4 md:pb-4 animate-in fade-in duration-300">
            <div :ref="appInfoScrollbarAlignment.setContentContainer" data-testid="app-config-content" class="space-y-3">
            <Tabs :modelValue="currentTab" class="w-full">
                <!-- xl: two columns (title+id | description) over two rows, the first column driven by the
                     tabs row's own width, so the software-id badge lines up with the tabs' right edge and the
                     description fills the rest of the row out to the full width. Each block is pinned to its
                     cell: the description is optional, and without it auto-placement would pull the tabs up
                     beside the title. Below xl: plain stacked rows. -->
                <div data-testid="app-config-heading-group" class="xl:grid xl:w-full xl:grid-cols-[auto_1fr] xl:items-center xl:gap-x-2 xl:gap-y-2">
                    <!-- 终端标识 -->
                    <div data-testid="app-config-identity" class="flex flex-row items-center gap-2 opacity-70 mb-2 xl:col-start-1 xl:row-start-1 xl:mb-0">
                        <div data-testid="app-config-title-row" class="flex flex-1 min-w-0 items-center gap-2">
                            <Settings2 class="w-4 h-4 shrink-0 text-primary" />
                            <h2 class="min-w-0 truncate text-xs font-bold tracking-widest uppercase">配置管理: {{ form.name }}</h2>
                        </div>
                        <Badge data-testid="app-config-app-id" variant="secondary" class="max-w-[8rem] shrink-0 truncate font-mono text-[10px] h-4">{{ app.app_id }}</Badge>
                    </div>
                    <HoverTooltip v-if="form.description?.trim()" :content="form.description" side="bottom">
                        <span
                            data-testid="app-config-description"
                            class="hidden min-w-0 truncate text-right text-[10px] text-muted-foreground xl:col-start-2 xl:row-start-1 xl:block"
                        >{{ form.description }}</span>
                    </HoverTooltip>

                    <div data-testid="app-config-tabs-scroll" class="mb-4 overflow-x-auto overflow-y-hidden pb-1 xl:col-start-1 xl:row-start-2 xl:overflow-visible">
                    <TabsList data-testid="app-config-tabs-list" class="grid h-10 w-full grid-cols-4 border xl:inline-flex xl:w-auto xl:min-w-max">
                        <TabsTrigger value="basic" class="justify-center shrink-0 text-xs sm:text-sm px-2 sm:px-3 py-1 h-8 data-[state=active]:bg-primary data-[state=active]:text-primary-foreground data-[state=active]:shadow-none transition-all" @click="switchTab('basic')">
                            <Zap class="w-4 h-4 mr-1 sm:mr-2" /> 基础配置
                        </TabsTrigger>
                        <TabsTrigger value="device" class="justify-center shrink-0 text-xs sm:text-sm px-2 sm:px-3 py-1 h-8 data-[state=active]:bg-primary data-[state=active]:text-primary-foreground data-[state=active]:shadow-none transition-all" @click="switchTab('device')">
                            <ChartNoAxesColumnIncreasing class="w-4 h-4 mr-1 sm:mr-2" /> 阶梯分级
                        </TabsTrigger>
                        <TabsTrigger value="trial" class="justify-center shrink-0 text-xs sm:text-sm px-2 sm:px-3 py-1 h-8 data-[state=active]:bg-primary data-[state=active]:text-primary-foreground data-[state=active]:shadow-none transition-all" @click="switchTab('trial')">
                            <Target class="w-4 h-4 mr-1 sm:mr-2" /> 营销策略
                        </TabsTrigger>
                        <TabsTrigger value="versions" class="justify-center shrink-0 text-xs sm:text-sm px-2 sm:px-3 py-1 h-8 data-[state=active]:bg-primary data-[state=active]:text-primary-foreground data-[state=active]:shadow-none transition-all" @click="switchTab('versions')">
                            <Package class="w-4 h-4 mr-1 sm:mr-2" /> 版本管理
                        </TabsTrigger>
                    </TabsList>
                    </div>
                </div>

                <TabsContent value="basic" data-testid="app-config-basic-layout" class="grid lg:grid-cols-2 gap-4 items-start mt-0">
                    <div data-testid="app-config-basic-main" class="min-w-0 space-y-4">
                        <AppBusinessConfigCard
                            :name="form.name"
                            :app-id="app?.app_id"
                            :billing-mode="form.billing_mode"
                            :billing-mode-animation="billingModeAnimation"
                            :login-modes="loginModeList"
                            :login-mode-warning="loginModeWarning"
                            :login-mode-animation="loginModeAnimation"
                            :enterprise-enabled="form.enterprise_enabled === true"
                            :enterprise-animation="enterpriseAnimation"
                            :risk-level="form.risk_level"
                            @show-help="showHelp('business')"
                            @update:name="form.name = $event"
                            @copy-app-id="handleCopyAppId"
                            @switch-billing-mode="switchBillingMode"
                            @toggle-login-mode="toggleLoginMode"
                            @toggle-enterprise="toggleEnterprise"
                            @update:risk-level="updateRiskLevel"
                        />
                        <AppConfigGuideCard :tips="guideTips" :current-index="currentTipIndex" />
                    </div>
                    <div data-testid="app-config-basic-side" class="min-w-0 space-y-4">
                        <ListLoadingState v-if="deviceSession.loading.value" class="py-12" message="正在加载设备会话配置..." />
                        <ListErrorState
                            v-else-if="deviceSession.loadError.value"
                            title="设备会话配置暂时不可用"
                            :message="deviceSession.loadError.value"
                            @retry="app && loadDeviceSession(app.app_id)"
                        />
                        <AppDeviceSessionCard
                            v-else
                            :settings="deviceSession.draft"
                            :limits="deviceSession.limits.value"
                            :supports-grace-window="loginModeList.includes('hardkey')"
                            :billing-mode="form.billing_mode ?? ''"
                            @update:field="deviceSession.update"
                            @show-help="showHelp('device')"
                        />
                    </div>
                </TabsContent>

                <!-- 阶梯分级: user tiers on the left, product lines on the right. -->
                <TabsContent value="device" data-testid="app-config-device-layout" class="grid lg:grid-cols-2 gap-4 items-start mt-0">
                    <ListLoadingState v-if="tierPoliciesLoading" class="py-12 lg:col-span-2" message="正在加载阶梯分级配置..." />
                    <ListErrorState
                        v-else-if="tierPoliciesError"
                        class="lg:col-span-2"
                        title="阶梯分级配置暂时不可用"
                        :message="tierPoliciesError"
                        @retry="app && loadLinePolicies(app.app_id)"
                    />
                    <template v-else>
                        <AppUserTierCard
                            :level="levelPolicy.draft"
                            data-testid="app-tier-user-card"
                            @update:level="value => Object.assign(levelPolicy.draft, value)"
                        />
                        <AppProductLineCard
                            :tier-count="userTierCount"
                            :editions="editionPolicy.draft"
                            :main-discount-level="levelPolicy.draft.main_discount_level"
                            :main-discount-rate="levelPolicy.draft.main_discount_rate"
                            data-testid="app-tier-product-card"
                            @update:editions="value => Object.assign(editionPolicy.draft, value)"
                            @update:main-discount-level="value => levelPolicy.update('main_discount_level', value)"
                            @update:main-discount-rate="value => levelPolicy.update('main_discount_rate', value)"
                        />
                    </template>
                </TabsContent>

                <!-- Trial Tab -->
                <TabsContent value="trial" data-testid="app-config-trial-layout" class="grid xl:grid-cols-2 gap-4 mt-0">
                    <ListLoadingState v-if="marketingPoliciesLoading" class="py-12 xl:col-span-2" message="正在加载营销策略配置..." />
                    <ListErrorState
                        v-else-if="marketingPoliciesError"
                        class="xl:col-span-2"
                        title="营销策略配置暂时不可用"
                        :message="marketingPoliciesError"
                        @retry="app && loadLinePolicies(app.app_id)"
                    />
                    <template v-else>
                    <AppTrialConfigCard
                        :signup="signupPolicy.draft"
                        :oauth-apps="oauthApps"
                        :sender-configs="senderConfigs"
                        @update:signup="value => Object.assign(signupPolicy.draft, value)"
                        @configure-oauth="router.push(OAUTH_TAB_PATH)"
                        @configure-sender="router.push(SENDER_TAB_PATH)"
                        :allow-register="signupPolicy.draft.oauth_signup === 'full'"
                        :allow-trial="allowTrialChecked"
                        :billing-mode="form.billing_mode"
                        :trial-time="signupPolicy.draft.gift_minutes"
                        :trial-points="signupPolicy.draft.gift_coin"
                        :allow-trial-animation="allowTrialAnimation"
                        @show-help="showHelp('trial')"
                        @toggle-allow-register="toggleAllowRegister"
                        @toggle-allow-trial="toggleAllowTrial"
                        @update:trial-time="signupPolicy.update('gift_minutes', $event)"
                        @update:trial-points="signupPolicy.update('gift_coin', $event)"
                    />
                    <AppExtensionFeaturesCard
                        :refund-window-hours="storePolicy.draft.refund_window_hours"
                        @update:refund-window-hours="value => storePolicy.update('refund_window_hours', value)"
                        :market-enabled="marketEnabledChecked"
                        :shop-link-text="shopLinkText"
                        :shop-link-encrypted="shopLinkEncrypted"
                        :shop-alias-saving="shopAliasSaving"
                        :promotion-enabled="promotionChecked"
                        :allow-refund-enabled="allowRefundChecked"
                        :cloud-enabled="cloudChecked"
                        :agent-enabled="agentChecked"
                        :market-animation="marketAnimation"
                        :promotion-animation="promotionAnimation"
                        :allow-refund-animation="allowRefundAnimation"
                        :cloud-animation="cloudAnimation"
                        :agent-animation="agentAnimation"
                        @show-help="showHelp('market')"
                        @toggle-market="toggleMarket"
                        @edit-shop-url="editShopUrl"
                        @copy-shop-url="copyShopUrl"
                        @open-shop="openShop"
                        @regenerate-shop-key="regenerateShopKey"
                        @toggle-promotion="togglePromotion"
                        @toggle-refund="toggleAllowRefund"
                        @toggle-cloud="toggleCloud"
                        @toggle-agent="toggleAgent"
                    />
                    </template>
                </TabsContent>

                <!-- 版本管理: the panel loads and edits the line's versions on its own. -->
                <TabsContent value="versions" class="mt-0">
                    <AppVersionManagementPanel :app-id="app.app_id" />
                </TabsContent>
            </Tabs>
            </div>
        </div>

        <AppInfoFooterBar
            :saving="saving"
            @back="router.push('/dashboard/overview')"
            @discard="discardChanges"
            @save="handleUpdate"
        />
    </div>

    <AppInfoHelpDialog
        :open="infoDialog.open"
        :title="infoDialog.title"
        :content="infoDialog.content"
        :paged="infoDialog.paged"
        :current-index="infoDialog.currentIndex"
        @update:open="infoDialog.open = $event"
        @update:current-index="infoDialog.currentIndex = $event"
    />

    <AppShopLinkDialog
        :open="shopAliasDialogOpen"
        :prefix="shopUrlPrefix"
        :model-value="shopAliasDialogDraft"
        :input-class="dialogInputClass"
        :saving="shopAliasSaving"
        @update:open="shopAliasDialogOpen = $event"
        @update:model-value="shopAliasDialogDraft = $event"
        @randomize="randomizeShopAliasDraft"
        @save="confirmShopUrl"
    />
</template>
