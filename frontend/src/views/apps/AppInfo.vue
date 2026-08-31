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
import { ref, onMounted, onUnmounted, reactive, computed, watch, type Component } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import api from '@/lib/axios';
import AppBusinessConfigCard from './components/AppBusinessConfigCard.vue';
import AppConfigGuideCard from './components/AppConfigGuideCard.vue';
import AppDeviceSecurityCard from './components/AppDeviceSecurityCard.vue';
import AppEncryptionConfigCard from './components/AppEncryptionConfigCard.vue';
import AppInfoFooterBar from './components/AppInfoFooterBar.vue';
import AppExtensionFeaturesCard from './components/AppExtensionFeaturesCard.vue';
import AppInfoHelpDialog from './components/AppInfoHelpDialog.vue';
import AppSecuritySettingsCard from './components/AppSecuritySettingsCard.vue';
import AppShopLinkDialog from './components/AppShopLinkDialog.vue';
import AppTrialConfigCard from './components/AppTrialConfigCard.vue';
import AppVersionManagementPanel from './components/AppVersionManagementPanel.vue';
import AppVersionKeyDialog from './components/AppVersionKeyDialog.vue';
import ConfirmDeleteDialog from '@/components/ConfirmDeleteDialog.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import { Badge } from '@/components/ui/badge';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import {
    Eye, Lock,
    Zap, Feather, Settings2, Shield,
    Target,
    Package
} from 'lucide-vue-next';
import { useClipboard } from '@vueuse/core';
import { dialogInputClass, dialogSelectTriggerClass, dialogTextareaClass } from '@/lib/dialogFormStyles';
import { useToast } from '@/composables/useToast';
import { useConfirm } from '@/composables/useConfirm';
import { useLongPressSort } from '@/composables/useLongPressSort';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { getErrorMessage } from '@/utils/errors';
import { secureRandomBase64 } from '@/utils/clientCrypto';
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
    name: string; description: string; encryption_mode: string; secret_key: string;
    obfuscation_key: string; // 混淆模式独立密钥
    x25519_public_key: string; // X25519 公钥（高效/混淆模式）
    mlkem_public_key: string; ed_public_key: string; login_mode: string; billing_mode: string;
    heartbeat_interval: number; bind_device: boolean; max_unbinds_daily: number; unbind_cost: number; unbind_cost_time: number;
    log_cost: boolean; allow_expired_login: boolean; captcha_scenes: string; trial_time: number;
    trial_points: number; trial_card_type: string; market_enabled: boolean; app_id: string; shop_key?: string; updated_at: string;
    min_version: string; force_update: boolean; trial_limit_enabled: boolean; trial_limit: number;
    // 注册与试用配置
    allow_register: boolean;      // 允许注册
    allow_trial: boolean;         // 允许试用
    // 自适应心跳配置
    adaptive_heartbeat: boolean;   // 是否启用自适应心跳
    min_heartbeat: number;         // 最小心跳间隔（秒）
    max_heartbeat: number;         // 最大心跳间隔（秒）
    // 并发会话配置
    allow_multi_instance: boolean;  // 允许同设备多开
    allow_multi_device: boolean;    // 允许多设备登录
    max_instances: number;          // 最大实例数
    max_devices: number;            // 最大设备数
    // 商城扩展配置
    market_auto_deliver: boolean;  // 自动发卡
    market_stock_alert: number;    // 库存预警阈值
    market_allow_refund: boolean;  // 允许退款
    promotion_enabled: boolean;    // 优惠活动
    // 代理商配置
    agent_enabled: boolean;        // 代理商系统
    // 云功能配置
    cloud_enabled: boolean;        // 云功能
    // 用户鉴权配置
    auth_methods: string;          // 鉴权方式（逗号分隔）
    reset_code_cooldown: number;   // 验证码冷却时间（秒）
    reset_code_daily_limit: number;// 每日验证码上限
    reset_fail_lock_minutes: number;// 验证失败锁定时间（分钟）
    reset_fail_max_attempts: number;// 最大验证失败次数
    reset_daily_limit: number;     // 每日重置密码上限
    reset_limit_cycle_days: number;// 重置次数周期（天）
    default_unbind_quota: number;  // 新用户默认换绑配额
}

type EncryptionMode = 'plain' | 'lightweight' | 'static' | 'dynamic' | 'stone';
type AnimationState = 'none' | 'enabled' | 'disabled';
type BillingModeAnimation = 'none' | 'time' | 'point';
type LoginModeAnimation = 'none' | 'account' | 'card';

interface EncryptionOption {
    value: Exclude<EncryptionMode, 'stone'>;
    label: string;
    specs: string[];
    desc: string;
    longDesc: string;
    icon: Component;
    color: string;
    bgColor: string;
    borderColor: string;
}

// 卡类选项（模拟数据）
const cardTypeOptions = [
    { value: 'none', label: '不赠送卡密' },
    { value: 'trial_1d', label: '体验卡 (1天)' },
    { value: 'trial_3d', label: '体验卡 (3天)' },
    { value: 'trial_7d', label: '体验卡 (7天)' },
    { value: 'basic_30d', label: '基础卡 (30天)' },
];

const loading = ref(true);
const saving = ref(false);
const showSecret = ref(false); // 默认隐藏，加载完成后再显示
const stoneTextEncrypted = ref(true); // 石器模式文字初始加密状态
const shopLinkEncrypted = ref(false);
const shopAliasDraft = ref('');
const shopAliasDialogDraft = ref('');
const shopAliasSaving = ref(false);
const shopAliasDialogOpen = ref(false);
let secretAutoHideTimer: ReturnType<typeof setTimeout> | null = null;
let shopLinkAnimationTimer: ReturnType<typeof setTimeout> | null = null;

// 显示密钥明文，5秒后自动隐藏
const startSecretAutoHide = () => {
    if (secretAutoHideTimer) clearTimeout(secretAutoHideTimer);
    // 延迟一帧确保数据已渲染
    setTimeout(() => {
        showSecret.value = true;
        secretAutoHideTimer = setTimeout(() => {
            showSecret.value = false;
        }, 5000);
    }, 100);
};

// 获取密钥
const fetchSecrets = async () => {
    if (!app.value) return;

    try {
        const res = await api.post(`/apps/${app.value.app_id}/secrets`, {});

        // 更新密钥数据
        if (res.data.secret_key) form.secret_key = res.data.secret_key;
        if (res.data.obfuscation_key) form.obfuscation_key = res.data.obfuscation_key;
        if (res.data.x25519_public_key) form.x25519_public_key = res.data.x25519_public_key;
        if (res.data.mlkem_public_key) form.mlkem_public_key = res.data.mlkem_public_key;
        if (res.data.ed_public_key) form.ed_public_key = res.data.ed_public_key;

        return true;
    } catch (error: unknown) {
        const errorMsg = getErrorMessage(error, '获取密钥失败');
        toast.error(errorMsg);
        return false;
    }
};

// 打开密钥显示/复制
const openSecretDialog = async (action: 'show' | 'copy' = 'show') => {
    // 检查密钥是否存在
    const key = currentSymmetricKey.value;
    const hasPublicKey = form.x25519_public_key || form.mlkem_public_key || form.ed_public_key;

    // 如果密钥存在，直接执行操作
    if (key || hasPublicKey) {
        if (action === 'show') {
            startSecretAutoHide();
        } else if (key) {
            copy(key);
            toast.success('密钥已复制到剪贴板');
        }
        return;
    }

    // 密钥不存在，自动获取
    const success = await fetchSecrets();
    if (success) {
        // 执行操作
        if (action === 'show') {
            startSecretAutoHide();
        } else {
            const newKey = currentSymmetricKey.value;
            if (newKey) {
                copy(newKey);
                toast.success('密钥已复制到剪贴板');
            }
        }
    }
};

const trialLimitAnimation = ref<AnimationState>('none');
const bindDeviceAnimation = ref<AnimationState>('none');
const expiredLoginAnimation = ref<AnimationState>('none');
const allowRegisterAnimation = ref<AnimationState>('none');
const allowTrialAnimation = ref<AnimationState>('none');
const adaptiveHeartbeatAnimation = ref<AnimationState>('none');
const marketAnimation = ref<AnimationState>('none');
const billingModeAnimation = ref<BillingModeAnimation>('none');
const loginModeAnimation = ref<LoginModeAnimation>('none');
const captchaAnimation = ref<string>('');
const loginModeWarning = ref<string>('');
const authMethodWarning = ref<string>('');
const app = ref<AppConfig | null>(null);
const infoDialog = ref<{ open: boolean; title: string; content: string[]; paged: boolean; currentIndex: number }>({
    open: false, title: '', content: [], paged: false, currentIndex: 0
});
const form = reactive<Partial<AppConfig>>({
    login_mode: 'account,card',
    captcha_scenes: '',
    min_version: '1.0.0',
    force_update: false,
    trial_limit_enabled: false,
    trial_limit: 1,
    trial_card_type: 'none',
    allow_register: true,   // 默认允许注册
    allow_trial: false,     // 默认不允许试用
    adaptive_heartbeat: false,
    min_heartbeat: 30,
    max_heartbeat: 300,
    market_auto_deliver: true,
    market_stock_alert: 10,
    market_allow_refund: false,
    promotion_enabled: true,
    agent_enabled: true,
    cloud_enabled: true,
    // 用户鉴权默认值
    auth_methods: 'device,card,manual',
    reset_code_cooldown: 60,
    reset_code_daily_limit: 5,
    reset_fail_lock_minutes: 30,
    reset_fail_max_attempts: 5,
    reset_daily_limit: 3,
    reset_limit_cycle_days: 1,
    default_unbind_quota: 3,
    unbind_cost_time: 60,
    unbind_cost: 30,
    // 并发控制
    allow_multi_instance: false,
    allow_multi_device: false,
    max_instances: 1,
    max_devices: 1
});

// 商城配置动画
const autoDeliverAnimation = ref<AnimationState>('none');
const allowRefundAnimation = ref<AnimationState>('none');
const promotionAnimation = ref<AnimationState>('none');
const agentAnimation = ref<AnimationState>('none');
const cloudAnimation = ref<AnimationState>('none');

// 用户鉴权配置
const authMethodAnimation = ref<string>('');
const codeAuthAnimation = ref<AnimationState>('none');
const authMethodOptions = [
    { value: 'email', label: '邮箱验证' },
    { value: 'sms', label: '短信验证' },
    { value: 'security', label: '密保问题' },
    { value: 'device', label: '设备验证' },
    { value: 'card', label: '卡密验证' },
    { value: 'manual', label: '人工客服' },
];

const isCodeAuthMethod = (method: string) => method === 'email' || method === 'sms';

const preventLastCodeAuthRemoval = (method: string, methods: string[]) => {
    if (!captchaScenesList.value.includes('register') || !isCodeAuthMethod(method)) return false;
    if (methods.filter(isCodeAuthMethod).length > 1) return false;

    authMethodWarning.value = method;
    setTimeout(() => authMethodWarning.value = '', 1000);
    toast.warning('注册验证开启时，至少保留一种邮箱或短信验证方式');
    return true;
};

const toggleAuthMethod = (method: string) => {
    let methods = form.auth_methods?.split(',').filter(Boolean) || [];
    const idx = methods.indexOf(method);
    const opt = authMethodOptions.find(o => o.value === method);
    const wasCodeBased = methods.some(isCodeAuthMethod);
    if (idx > -1) {
        if (preventLastCodeAuthRemoval(method, methods)) return;
        if (methods.length <= 1) {
            toast.warning('至少保留一种鉴权方式');
            return;
        }
        methods.splice(idx, 1);
        toast.disabled(`已关闭「${opt?.label}」`);
    } else {
        methods.push(method);
        toast.enabled(`已开启「${opt?.label}」`);
    }
    form.auth_methods = methods.join(',');
    authMethodAnimation.value = method;
    setTimeout(() => authMethodAnimation.value = '', 600);

    // 当 email 或 sms 变化时，触发验证码输入框动画
    if (method === 'email' || method === 'sms') {
        const isCodeBased = methods.some(isCodeAuthMethod);
        if (wasCodeBased !== isCodeBased) {
            codeAuthAnimation.value = isCodeBased ? 'enabled' : 'disabled';
            setTimeout(() => codeAuthAnimation.value = 'none', 600);
        }
    }
};

const autoDeliverChecked = computed(() => form.market_auto_deliver === true);
const allowRefundChecked = computed(() => form.market_allow_refund === true);
const promotionChecked = computed(() => form.promotion_enabled === true);
const agentChecked = computed(() => form.agent_enabled === true);
const cloudChecked = computed(() => form.cloud_enabled === true);

const toggleAutoDeliver = (v: boolean) => {
    form.market_auto_deliver = v;
    autoDeliverAnimation.value = v ? 'enabled' : 'disabled';
    setTimeout(() => autoDeliverAnimation.value = 'none', 600);
    v ? toast.enabled('已开启自动发卡') : toast.disabled('已关闭自动发卡');
};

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
    v ? toast.enabled('已开启代理商系统') : toast.disabled('已关闭代理商系统');
};

const toggleCloud = (v: boolean) => {
    form.cloud_enabled = v;
    cloudAnimation.value = v ? 'enabled' : 'disabled';
    setTimeout(() => cloudAnimation.value = 'none', 600);
    v ? toast.enabled('已开启云功能') : toast.disabled('已关闭云功能');
};

const helpInfo = {
    business: {
        title: '业务配置说明',
        content: [
            '【软件名称】用于在后台和客户端显示的软件标识名称。\n\n建议：使用简洁易记的名称，避免特殊字符。',
            '【软件 ID】系统自动生成的 12 位唯一标识符。\n\n• 用于 API 调用和客户端对接\n• 可点击复制或重新生成\n• 重置后旧 ID 立即失效，客户端需同步更新\n\n注意：请妥善保存，切勿泄露。',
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
    encryption: {
        title: '通信加密技术说明',
        content: [
            '【明文模式】数据以明文方式传输，不进行任何加密。\n\n⚠️ 仅用于开发调试！生产环境使用将导致数据完全暴露。\n\n✓ 优点：零延迟，便于抓包调试\n✗ 缺点：毫无安全性可言',
            '【轻量模式】使用版本密钥进行 XOR 混淆。\n\n✓ 优点：极低计算开销，适合性能敏感场景\n✗ 缺点：无前向保密，密钥泄露可解密历史数据\n\n密钥：32 字节版本密钥，由 Blake3 + 随机 nonce 派生。',
            '【静态模式】服务端 X25519 公钥直接加密 + AES-128-GCM。\n\n✓ 优点：无需临时密钥协商，稳定可靠\n✗ 缺点：无前向保密，服务端私钥泄露可解密所有历史数据\n\n适用场景：对前向保密无要求的内网或低敏感应用。',
            '【动态模式】X25519 ECDH 临时密钥 + AES-128-GCM + PFS。\n\n✓ 优点：真正的前向保密，每次请求使用临时密钥\n✓ 服务端完全无状态，天然容错\n✓ 支持三级安全：请求级（最高安全）/ 时效级 / 会话级（最高性能）\n\n密钥生命周期由客户端通过 X-Key-Lifecycle header 控制：\n• request（默认）：每次请求/响应都生成新密钥\n• session：复用会话密钥，性能最高\n\n适用场景：推荐 90% 场景使用，兼顾安全与性能。',
            '【安全算法对比】\n\n本系统仅采用经过现代密码学验证的安全算法：\n\n• X25519：Curve25519 椭圆曲线，128 位安全强度\n• AES-128-GCM：NIST 认证的 AEAD 加密\n• Blake3：比 SHA-3 更快的密码学哈希\n\n已淘汰的算法：MD5、SHA-1、DES 等均不安全。'
        ]
    },
    heartbeat: {
        title: '设备安全说明',
        content: [
            '【验证场景】在指定操作时要求用户输入验证码，可有效防止暴力破解和机器人攻击。\n\n• 登录验证：建议必开\n• 注册验证：建议开启（需先开启允许注册）\n• 充值验证：按需配置\n• 改密验证：建议开启',
            '【绑定机器】开启后，用户账号将锁定在首次登录的设备上，更换设备需要进行转绑操作。适合防止账号共享的场景。\n\n建议：商业软件建议开启，可有效防止一号多用。',
            '【逾期可登】开启后，授权到期的用户仍可登录软件，但无法使用付费功能。适合需要用户查看历史数据的场景。\n\n建议：根据业务需求决定，一般建议关闭。',
            '【允许注册】控制是否允许新用户注册账号。关闭后注册接口将禁用，注册验证也会同步失效。\n\n建议：内测阶段可关闭，正式上线后开启。',
            '【转绑设置】用户更换绑定设备时的限制。\n\n• 免费配额：优先使用的免费转绑次数\n• 扣除时长：免费配额用完后，每次转绑扣除的分钟数\n• 扣除点数：免费配额用完后，每次转绑扣除的点数\n• 每日上限：每天最多转绑次数（0 为禁止自助）\n\n转绑逻辑：\n1. 优先使用免费配额（不扣费）\n2. 免费配额用完后，扣费转绑（不占用配额）\n\n建议设置：\n• 内测用户：时长 0、点数 0（免费转绑）\n• 适度限制：时长 60、点数 30（当前默认）\n• 标准商用：时长 120、点数 50\n• 严格限制：时长 180、点数 100\n\n免费配额建议 3 次，配合扣费机制可有效减少恶意转绑。'
        ]
    },
    captcha: {
        title: '安全设置说明',
        content: [
            '【用户鉴权】用户重置密码时的身份验证方式，至少保留一种。\n\n• 邮箱验证：发送验证码到绑定邮箱\n• 短信验证：发送验证码到绑定手机\n• 密保问题：回答预设的安全问题\n• 设备验证：通过已绑定设备确认\n• 卡密验证：使用有效卡密验证身份\n• 人工客服：联系客服人工处理',
            '【安全配置】\n• 失败锁定(分)：登录/验证失败后锁定账户的时间\n• 最大失败次数：触发锁定前允许的失败次数\n• 重置上限：一个周期内最多重置密码次数\n• 重置周期(天)：重置次数的计数周期\n\n建议：失败锁定 30 分钟，最大失败 5 次，每 7 天最多重置 3 次。',
            '【验证码配置】仅在开启邮箱或短信验证时生效。\n\n• 验证码冷却(秒)：两次发送验证码的最小间隔\n• 每日验证码：每天最多发送验证码次数\n\n建议：冷却 60 秒，每日上限 5 次，防止滥用。',
            '【心跳间隙】客户端定期向服务器发送心跳包的时间间隔，用于检测在线状态和防止多开。\n\n建议值：60-180 秒（1-3 分钟）。\n• 60秒：适合对实时性要求高的场景\n• 120秒：平衡服务器压力与检测及时性（推荐）\n• 180秒：适合用户量大、服务器资源有限的场景',
            '【自适应心跳】开启后，服务器会根据负载情况动态调整心跳间隔。\n\n触发逻辑：\n• 低负载：基准间隔 × 1.0 倍\n• 中负载：基准间隔 × 1.5 倍\n• 高负载：基准间隔 × 2.0 倍\n• 危险负载：基准间隔 × 3.0 倍\n\n最小/最大阈值用于限制动态心跳的范围。',
            '【并发会话】控制用户同时在线的设备数量。\n\n• 允许多开：同一设备可运行多个实例\n• 允许多机：同一账号可在不同设备登录\n• 最大实例数/设备数：设置上限\n\n注意：允许多机后，转绑功能将自动禁用。'
        ]
    },
    trial: {
        title: '试用配置说明',
        content: [
            '【允许试用】控制是否允许用户免费试用软件功能。\n\n• 开启后：新用户注册时可获得试用时长/点数\n• 关闭后：试用福利和试用限制将被禁用\n\n建议：商业软件建议开启试用以吸引潜在客户。',
            '【试用福利】新用户注册后自动获得的体验额度。\n\n• 赠送时长(分)：适用于计时模式，建议 30-60 分钟\n• 赠送点数：适用于计点模式，建议 10-50 点\n• 赠送卡类模版：可选择预设体验卡，也可设为「不赠送」\n\n提示：时长和点数可同时设置，系统会根据收费模式自动应用。',
            '【试用限制】防止用户通过重复注册无限获取试用。\n\n• 限制次数：每个设备/IP 可试用的次数\n• 启用限制：开关控制是否生效\n\n建议：设为 1 次可有效防止刷试用行为，关闭则不限制。'
        ]
    },
    market: {
        title: '扩展功能说明',
        content: [
            '【商城配置】用户自助购买卡密的功能。\n\n• 库存预警：卡密库存低于此值时发送通知\n• 优惠活动：开启促销、折扣等营销功能\n• 允许退款：用户可申请订单退款\n• 自动发卡：支付成功后自动发送卡密\n\n建议：自动发卡配合支付接口可实现全自动销售。',
            '【云功能】远程管理与数据同步服务。\n\n开启后可使用：\n• 动态配置：远程修改客户端参数\n• 云端函数：执行自定义业务逻辑\n• 消息推送：向客户端发送通知\n• 云端存档：用户数据云端备份\n\n适合需要远程控制和数据同步的场景。',
            '【代理商系统】多级分销体系支持。\n\n开启后可使用：\n• 代理商管理：添加和管理代理商\n• 供货管理：设置代理进货价格和配额\n• 提卡审计：追踪代理的卡密提取记录\n\n适合需要渠道分销的商业模式。'
        ]
    }
};

const showHelp = (type: 'business' | 'billing' | 'login' | 'encryption' | 'heartbeat' | 'captcha' | 'trial' | 'market') => {
    const info = helpInfo[type];
    const pagedTypes = ['business', 'encryption', 'heartbeat', 'captcha', 'trial', 'market'];
    infoDialog.value = {
        open: true,
        title: info.title,
        content: info.content,
        paged: pagedTypes.includes(type),
        currentIndex: 0
    };
};

const currentTab = computed(() => (route.query.tab as string) || 'basic');

const switchTab = (tab: string) => {
    router.replace({ query: { ...route.query, tab } });
    if (tab === 'versions') {
        loadVersions();
    }
};

// ========== 版本管理 ==========
interface AppVersion {
    id: string;
    app_id: string;
    version: string;
    version_code: number;
    version_key: string;  // 版本密钥，用于 API 请求方式变更
    title: string;
    description: string;
    download_url: string;
    file_size: number;
    file_hash: string;
    platform: string;
    force_update: boolean;
    min_version: string;
    status: string;
    published_at: string;
    created_at: string;
}

const versions = ref<AppVersion[]>([]);
const versionLoadError = ref('');
const versionDragging = ref(false);
const versionUploading = ref(false);
const versionUploadProgress = ref(0);
const selectedVersionFile = ref<File | null>(null);
const deletingVersionId = ref('');
const resettingVersionKeyId = ref('');
const regeneratingKeyType = ref('');

const newVersion = reactive({
    version: '',
    platform: 'all',
    description: '',
    download_url: '',
    file_size: 0,
    force_update: false,
    min_version: ''
});
const newVersionPublishType = ref<'upload' | 'link'>('upload');

const updateNewVersionField = (field: keyof typeof newVersion, value: string | number | boolean) => {
    switch (field) {
        case 'version':
        case 'platform':
        case 'description':
        case 'download_url':
        case 'min_version':
            newVersion[field] = String(value);
            break;
        case 'file_size':
            newVersion.file_size = Number(value) || 0;
            break;
        case 'force_update':
            newVersion.force_update = Boolean(value);
            break;
    }
};

const loadVersions = async () => {
    if (!app.value) return;
    versionLoadError.value = '';
    try {
        const res = await api.get(`/apps/${app.value.app_id}/versions`);
        versions.value = res.data.items || [];
        if (versions.value.length === 0) {
            selectedVersionId.value = '';
            return;
        }

        const hasSelectedVersion = versions.value.some(v => v.id === selectedVersionId.value);
        if (!hasSelectedVersion) {
            selectedVersionId.value = versions.value[0]?.id ?? '';
        }
    } catch (error: unknown) {
        versionLoadError.value = '版本列表加载失败，请稍后重试';
        toast.error(getErrorMessage(error, versionLoadError.value));
    }
};

const uploadSelectedFile = async () => {
    if (versionUploading.value) return;
    if (!selectedVersionFile.value) return;
    await uploadVersionFile(selectedVersionFile.value);
};

const uploadVersionFile = async (file: File) => {
    if (!app.value) return;
    if (versionUploading.value) return;
    if (!newVersion.version) {
        toast.warning('请先填写版本号');
        return;
    }

    versionUploading.value = true;
    versionUploadProgress.value = 0;

    const formData = new FormData();
    formData.append('file', file);
    formData.append('version', newVersion.version);
    formData.append('platform', newVersion.platform);
    formData.append('description', newVersion.description);
    formData.append('force_update', String(newVersion.force_update));
    if (newVersion.min_version) {
        formData.append('min_version', newVersion.min_version);
    }

    try {
        const res = await api.post(`/apps/${app.value.app_id}/versions/upload`, formData, {
            headers: { 'Content-Type': 'multipart/form-data' },
            onUploadProgress: (e) => {
                if (e.total) {
                    versionUploadProgress.value = Math.round((e.loaded / e.total) * 100);
                }
            }
        });
        toast.success('版本发布成功');
        versions.value.unshift(res.data);
        // 重置表单
        newVersion.version = '';
        newVersion.description = '';
        newVersion.force_update = false;
        newVersion.min_version = '';
        selectedVersionFile.value = null;
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '上传失败'));
    } finally {
        versionUploading.value = false;
        versionUploadProgress.value = 0;
    }
};

const handleCreateVersion = async () => {
    if (!app.value) return;
    if (versionUploading.value) return;
    if (!newVersion.version) {
        toast.warning('请填写版本号');
        return;
    }
    if (newVersionPublishType.value === 'link' && !newVersion.download_url) {
        toast.warning('请填写下载链接');
        return;
    }

    versionUploading.value = true;
    try {
        const res = await api.post(`/apps/${app.value.app_id}/versions`, newVersion);
        toast.success('版本发布成功');
        versions.value.unshift(res.data);
        // 重置表单
        newVersion.version = '';
        newVersion.download_url = '';
        newVersion.file_size = 0;
        newVersion.description = '';
        newVersion.force_update = false;
        newVersion.min_version = '';
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '发布失败'));
    } finally {
        versionUploading.value = false;
    }
};

// 删除版本确认弹窗
const deleteVersionDialogOpen = ref(false);
const versionToDelete = ref<AppVersion | null>(null);

const requestDeleteVersion = (v: AppVersion) => {
    versionToDelete.value = v;
    deleteVersionDialogOpen.value = true;
};

const doDeleteVersion = async () => {
    const v = versionToDelete.value;
    if (!v || deletingVersionId.value) return;
    deletingVersionId.value = v.id;
    try {
        await api.delete(`/apps/versions/${v.id}`);
        versions.value = versions.value.filter(item => item.id !== v.id);
        if (selectedVersionId.value === v.id) {
            selectedVersionId.value = versions.value[0]?.id ?? '';
        }
        toast.deleted('版本已删除');
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '删除失败'));
    } finally {
        deletingVersionId.value = '';
        deleteVersionDialogOpen.value = false;
        versionToDelete.value = null;
    }
};

// 长按排序和删除
const versionDragMode = ref(false);
const versionDragIndex = ref<number | null>(null);
const versionDragOverIndex = ref<number | null>(null);

const { handlers: versionLongPressHandlers } = useLongPressSort({
    onTrigger: () => {
        versionDragMode.value = true;
        toast.processing('进入排序模式，拖拽调整顺序，点击右上角删除');
    },
});

const onVersionDragStart = (e: DragEvent, index: number) => {
    if (!versionDragMode.value) { e.preventDefault(); return; }
    versionDragIndex.value = index;
    if (e.dataTransfer) { e.dataTransfer.effectAllowed = 'move'; e.dataTransfer.setData('text/plain', index.toString()); }
};

const onVersionDragOver = (e: DragEvent, index: number) => {
    e.preventDefault();
    if (e.dataTransfer) e.dataTransfer.dropEffect = 'move';
    versionDragOverIndex.value = index;
};

const onVersionDragLeave = () => { versionDragOverIndex.value = null; };

const onVersionDrop = async (e: DragEvent, toIndex: number) => {
    e.preventDefault();
    const fromIndex = versionDragIndex.value;
    if (fromIndex === null || fromIndex === toIndex) { versionDragIndex.value = null; versionDragOverIndex.value = null; return; }
    const item = versions.value.splice(fromIndex, 1)[0];
    if (!item) {
        versionDragIndex.value = null;
        versionDragOverIndex.value = null;
        return;
    }
    versions.value.splice(toIndex, 0, item);
    versionDragIndex.value = null;
    versionDragOverIndex.value = null;
    await saveVersionSort();
};

const onVersionDragEnd = () => { versionDragIndex.value = null; versionDragOverIndex.value = null; };

const exitVersionDragMode = () => { versionDragMode.value = false; versionDragIndex.value = null; versionDragOverIndex.value = null; };

const saveVersionSort = async () => {
    try {
        const orders = versions.value.map((v, idx) => ({ id: v.id, sort_order: idx }));
        await api.post('apps/versions/sort', { orders });
        toast.success('排序已保存');
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '保存排序失败'));
        await loadVersions();
    }
};

// 强制更新开关
const toggleVersionForceUpdate = async (v: AppVersion) => {
    try {
        const newValue = !v.force_update;
        await api.put(`/apps/versions/${v.id}`, { force_update: newValue });
        v.force_update = newValue;
        newValue ? toast.enabled('已开启强制更新') : toast.disabled('已关闭强制更新');
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '操作失败'));
    }
};

const toggleVersionStatus = async (v: AppVersion) => {
    try {
        const res = await api.post(`/apps/versions/${v.id}/toggle`);
        v.status = res.data.status;
        v.status === 'active' ? toast.enabled('版本已启用') : toast.disabled('版本已禁用');
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '操作失败'));
    }
};

// 编辑版本密钥
const editingVersionKey = ref<AppVersion | null>(null);
const versionKeyInput = ref('');

// 版本密钥选择器
const selectedVersionId = ref<string>('');
const selectedVersionKey = computed(() => {
    if (!selectedVersionId.value) return '';
    const version = versions.value.find(v => v.id === selectedVersionId.value);
    return version?.version_key || '';
});

const onVersionSelect = (versionId: unknown) => {
    if (typeof versionId === 'string') {
        selectedVersionId.value = versionId;
    }
};

const resetVersionKey = async () => {
    if (!selectedVersionId.value) return;
    const version = versions.value.find(v => v.id === selectedVersionId.value);
    if (!version) return;
    if (resettingVersionKeyId.value) return;

    resettingVersionKeyId.value = version.id;
    try {
        const confirmed = await confirm({
            title: '重置版本密钥',
            message: `确定要重置版本 ${version.version} 的密钥吗？\n重置后旧密钥将立即失效，\n使用该版本的客户端将无法正常连接。`,
            type: 'warning',
            confirmText: '重置',
            cancelText: '取消'
        });
        if (!confirmed) return;

        const newKey = generateVersionKey();
        await api.put(`/apps/versions/${version.id}`, {
            version_key: newKey
        });
        // 更新本地数据
        const idx = versions.value.findIndex(v => v.id === version.id);
        if (idx !== -1) {
            const currentVersion = versions.value[idx];
            if (currentVersion) {
                currentVersion.version_key = newKey;
            }
        }
        toast.success('版本密钥已重置');
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '重置失败'));
    } finally {
        resettingVersionKeyId.value = '';
    }
};

const resetVersionKeyFor = async (v: AppVersion) => {
    selectedVersionId.value = v.id;
    await resetVersionKey();
};

const revealVersionKey = () => {
    startSecretAutoHide();
};

const editVersionKeyDialog = () => {
    if (!selectedVersionId.value) return;
    const version = versions.value.find(v => v.id === selectedVersionId.value);
    if (version) {
        editVersionKey(version);
    }
};

const generateVersionKey = () => {
    return secureRandomBase64(32);
};

const editVersionKey = (v: AppVersion) => {
    editingVersionKey.value = v;
    versionKeyInput.value = v.version_key || '';
};

const saveVersionKey = async () => {
    if (!editingVersionKey.value) return;
    
    try {
        await api.put(`/apps/versions/${editingVersionKey.value.id}`, {
            version_key: versionKeyInput.value
        });
        // 更新本地数据
        const idx = versions.value.findIndex(item => item.id === editingVersionKey.value!.id);
        if (idx !== -1) {
            const currentVersion = versions.value[idx];
            if (currentVersion) {
                currentVersion.version_key = versionKeyInput.value;
            }
        }
        toast.success('版本密钥已更新');
        editingVersionKey.value = null;
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '更新失败'));
    }
};

// ========== 其他 ==========
// 使用 ref 缓存列表数据，避免 form 任意字段变化都触发重新计算
const loginModeList = ref<string[]>([]);
const captchaScenesList = ref<string[]>([]);
const authMethodsList = ref<string[]>([]);

// 监听源数据变化时更新列表
watch(() => form.login_mode, (v) => {
    loginModeList.value = v?.split(',').filter(Boolean) || [];
}, { immediate: true });

watch(() => form.captcha_scenes, (v) => {
    captchaScenesList.value = v?.split(',').filter(Boolean) || [];
}, { immediate: true });

watch(() => form.auth_methods, (v) => {
    authMethodsList.value = v?.split(',').filter(Boolean) || [];
}, { immediate: true });

// hasCodeBasedAuth 也改为 ref
const hasCodeBasedAuth = ref(false);
watch(authMethodsList, (list) => {
    hasCodeBasedAuth.value = list.includes('email') || list.includes('sms');
}, { immediate: true });

const captchaOptions = [
    { value: 'login', label: '登录验证', desc: '用户登录时需验证码' },
    { value: 'recharge', label: '充值验证', desc: '充值卡密时需验证码' },
    { value: 'register', label: '注册验证', desc: '新用户注册需验证码' },
    { value: 'reset_pwd', label: '改密验证', desc: '修改密码时需验证码' },
];

const encryptionOptions: EncryptionOption[] = [
    { value: 'plain', label: '明文模式', specs: ['无加密'], desc: '明文传输，仅限测试', longDesc: '不进行任何加密，数据明文传输。仅限测试环境使用，生产环境请勿使用！', icon: Eye, color: 'text-amber-700', bgColor: 'bg-amber-500/10', borderColor: 'border-amber-500/30' },
    { value: 'lightweight', label: '轻量模式', specs: ['XOR 混淆'], desc: '轻量混淆，快速传输', longDesc: '使用版本密钥进行 XOR 混淆。轻量高效，适合对性能要求极高的场景。', icon: Feather, color: 'text-green-600', bgColor: 'bg-green-500/10', borderColor: 'border-green-500/30' },
    { value: 'static', label: '静态模式', specs: ['X25519', 'AES-128-GCM'], desc: '静态密钥，稳定可靠', longDesc: '使用服务端 X25519 公钥直接加密。无需临时密钥协商，适合对前向保密无要求的场景。', icon: Lock, color: 'text-violet-600', bgColor: 'bg-violet-500/10', borderColor: 'border-violet-500/30' },
    { value: 'dynamic', label: '动态模式', specs: ['X25519', 'AES-128-GCM', 'PFS'], desc: '临时密钥，前向保密', longDesc: 'X25519 ECDH 临时密钥 + PFS 前向保密。支持请求级（最高安全）和会话级（最高性能），由客户端通过 X-Key-Lifecycle 控制。', icon: Zap, color: 'text-blue-600', bgColor: 'bg-blue-500/10', borderColor: 'border-blue-500/30' }];

const isTrialLimitDisabled = computed(() => form.trial_limit_enabled !== true);
const trialLimitChecked = computed(() => form.trial_limit_enabled === true);
const bindDeviceChecked = computed(() => form.bind_device === true);
const expiredLoginChecked = computed(() => form.allow_expired_login === true);
const allowRegisterChecked = computed(() => form.allow_register === true);
const allowTrialChecked = computed(() => form.allow_trial === true);
const adaptiveHeartbeatChecked = computed(() => form.adaptive_heartbeat === true);
const marketEnabledChecked = computed(() => form.market_enabled === true);

// 并发控制
const multiInstanceAnimation = ref<'none' | 'enabled' | 'disabled'>('none');
const multiDeviceAnimation = ref<'none' | 'enabled' | 'disabled'>('none');
const isMaxInstancesDisabled = computed(() => !form.allow_multi_instance);
const isMaxDevicesDisabled = computed(() => !form.allow_multi_device);
const isUnbindDisabled = computed(() => form.allow_multi_device === true); // 多机开启时禁用转绑

const toggleMultiInstance = (v: boolean) => {
    form.allow_multi_instance = v;
    multiInstanceAnimation.value = v ? 'enabled' : 'disabled';
    setTimeout(() => multiInstanceAnimation.value = 'none', 600);
    v ? toast.enabled('已开启多开') : toast.disabled('已关闭多开');
};

const toggleMultiDevice = (v: boolean) => {
    form.allow_multi_device = v;
    multiDeviceAnimation.value = v ? 'enabled' : 'disabled';
    setTimeout(() => multiDeviceAnimation.value = 'none', 600);
    v ? toast.enabled('已开启多机') : toast.disabled('已关闭多机');
};

// 密钥显示值（根据当前模式显示对应密钥）
const currentSymmetricKey = computed(() => {
    if (form.encryption_mode === 'lightweight') {
        return form.secret_key || '';  // 轻量模式使用版本密钥
    }
    if (form.encryption_mode === 'static' || form.encryption_mode === 'dynamic') {
        return form.x25519_public_key || '';  // 静态/动态模式使用 X25519 公钥
    }
    return '';
});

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
        // 确保布尔值正确
        form.force_update = form.force_update === true;
        form.trial_limit_enabled = form.trial_limit_enabled === true;
        // 密钥不再返回，需要验证后才能获取
        form.secret_key = '';
        form.obfuscation_key = '';
        form.mlkem_public_key = '';
        form.ed_public_key = '';
        showSecret.value = false;

        // 自动获取密钥并显示5秒
        await fetchSecrets();
        startSecretAutoHide();

        // 如果是轻量、静态或动态模式，加载版本列表（用于版本密钥选择器）
        if (form.encryption_mode === 'lightweight' || form.encryption_mode === 'static' || form.encryption_mode === 'dynamic') {
            loadVersions();
        }

        // 如果是明文模式，触发文字解密动画
        if (form.encryption_mode === 'plain' || form.encryption_mode === 'stone') {
            setTimeout(() => {
                stoneTextEncrypted.value = false;
            }, 500);
        }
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
    if (!app.value) return;
    saving.value = true;
    try {
        await api.put(`/apps/${app.value.app_id}`, form);
        if (shopAliasDraft.value.trim() && shopAliasDraft.value.trim() !== (app.value.shop_key || '')) {
            const res = await api.put(`/apps/${app.value.app_id}/shop-alias`, { alias: shopAliasDraft.value.trim() });
            applyShopAliasUpdate(res.data.app);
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
        'name', 'description', 'encryption_mode', 'login_mode', 'billing_mode',
        'heartbeat_interval', 'bind_device', 'max_unbinds_daily', 'unbind_cost',
        'log_cost', 'allow_expired_login', 'captcha_scenes', 'trial_time',
        'trial_points', 'trial_card_type', 'market_enabled', 'min_version',
        'force_update', 'trial_limit_enabled', 'trial_limit', 'allow_register', 'allow_trial', 'adaptive_heartbeat',
        'min_heartbeat', 'max_heartbeat', 'allow_multi_instance', 'allow_multi_device', 'max_instances', 'max_devices',
        'market_auto_deliver', 'market_stock_alert',
        'market_allow_refund', 'promotion_enabled', 'agent_enabled', 'cloud_enabled',
        'auth_methods', 'reset_code_cooldown', 'reset_code_daily_limit',
        'reset_fail_lock_minutes', 'reset_fail_max_attempts', 'reset_daily_limit',
        'reset_limit_cycle_days', 'default_unbind_quota', 'unbind_cost_time'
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

    return false;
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

const toggleLoginMode = (item: string) => {
    let modes = form.login_mode?.split(',').filter(Boolean) || [];
    const idx = modes.indexOf(item);
    const label = item === 'account' ? '账号密码' : '卡密模式';
    if (idx > -1) {
        if (modes.length > 1) {
            modes.splice(idx, 1);
            toast.disabled(`已关闭「${label}」授权`);
            form.login_mode = modes.join(',');
            loginModeAnimation.value = item as 'account' | 'card';
            setTimeout(() => loginModeAnimation.value = 'none', 600);
        } else {
            toast.warning('至少保留一种授权方式');
            loginModeWarning.value = item;
            setTimeout(() => loginModeWarning.value = '', 1000);
            return;
        }
    } else {
        modes.push(item);
        toast.enabled(`已开启「${label}」授权`);
        form.login_mode = modes.join(',');
        loginModeAnimation.value = item as 'account' | 'card';
        setTimeout(() => loginModeAnimation.value = 'none', 600);
    }
};

const switchBillingMode = (mode: 'time' | 'point') => {
    if (form.billing_mode === mode) return;
    form.billing_mode = mode;
    billingModeAnimation.value = mode;
    setTimeout(() => billingModeAnimation.value = 'none', 600);
    toast.success(`已切换为「${mode === 'time' ? '计时' : '计点'}」模式`);
};

const switchEncryptionMode = async (mode: EncryptionMode) => {
    if (form.encryption_mode === mode) return;
    if (!app.value) return;

    const opt = encryptionOptions.find(o => o.value === mode);

    try {
        // 只更新加密模式，不重置密钥
        form.encryption_mode = mode;
        await api.put(`/apps/${app.value.app_id}`, { encryption_mode: mode });

        if (mode === 'plain' || mode === 'stone') {
            // 触发明文模式文字解密动画
            stoneTextEncrypted.value = true;
            setTimeout(() => {
                stoneTextEncrypted.value = false;
            }, 100);
            toast.success(`已切换为「${opt?.label}」，数据将以明文传输`);
        } else {
            toast.success(`已切换为「${opt?.label}」`);
            // 切换到加密模式时，显示密钥5秒
            startSecretAutoHide();
            // 切换到轻量、静态或动态模式时，加载版本列表
            if (mode === 'lightweight' || mode === 'static' || mode === 'dynamic') {
                loadVersions();
            }
        }
    } catch (error: unknown) {
        const errorMsg = getErrorMessage(error, '切换失败');
        toast.error(`切换失败: ${errorMsg}`);
    }
};

const toggleBindDevice = (v: boolean) => {
    form.bind_device = v;
    bindDeviceAnimation.value = v ? 'enabled' : 'disabled';
    setTimeout(() => bindDeviceAnimation.value = 'none', 600);
    v ? toast.enabled('已开启机器绑定') : toast.disabled('已关闭机器绑定');
};

const toggleExpiredLogin = (v: boolean) => {
    form.allow_expired_login = v;
    expiredLoginAnimation.value = v ? 'enabled' : 'disabled';
    setTimeout(() => expiredLoginAnimation.value = 'none', 600);
    toast.info(v ? '允许到期用户登录' : '禁止到期用户登录');
};

const toggleAllowRegister = (v: boolean) => {
    form.allow_register = v;
    allowRegisterAnimation.value = v ? 'enabled' : 'disabled';
    setTimeout(() => allowRegisterAnimation.value = 'none', 600);
    v ? toast.enabled('已开启注册功能') : toast.disabled('已关闭注册功能');
};

const toggleAllowTrial = (v: boolean) => {
    form.allow_trial = v;
    allowTrialAnimation.value = v ? 'enabled' : 'disabled';
    setTimeout(() => allowTrialAnimation.value = 'none', 600);
    v ? toast.enabled('已开启试用功能') : toast.disabled('已关闭试用功能');
};

const toggleAdaptiveHeartbeat = (v: boolean) => {
    form.adaptive_heartbeat = v;
    adaptiveHeartbeatAnimation.value = v ? 'enabled' : 'disabled';
    setTimeout(() => adaptiveHeartbeatAnimation.value = 'none', 600);
    v ? toast.enabled('已开启自适应心跳') : toast.disabled('已关闭自适应心跳');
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

const toggleCaptcha = (item: string) => {
    let scenes = form.captcha_scenes?.split(',').filter(Boolean) || [];
    const idx = scenes.indexOf(item);
    const opt = captchaOptions.find(o => o.value === item);

    // 如果是开启注册验证，检查是否至少有一个邮箱或短信验证方式
    if (item === 'register' && idx === -1) {
        const hasEmailOrSms = authMethodsList.value.includes('email') || authMethodsList.value.includes('sms');
        if (!hasEmailOrSms) {
            toast.warning('开启注册验证需要至少选择「邮箱验证」或「短信验证」');
            return;
        }
    }

    if (idx > -1) {
        scenes.splice(idx, 1);
        toast.disabled(`已关闭「${opt?.label}」`);
    } else {
        scenes.push(item);
        toast.enabled(`已开启「${opt?.label}」`);
    }
    form.captcha_scenes = scenes.join(',');
    captchaAnimation.value = item;
    setTimeout(() => captchaAnimation.value = '', 600);
};

const handleRegenerate = async (type: string) => {
    if (!app.value) return;
    if (regeneratingKeyType.value) return;
    const typeLabels: Record<string, string> = {
        efficient: '高效模式密钥',
        obfuscation: '混淆模式密钥',
        static: '协商公钥',
        dynamic: '协商公钥',
        advanced: '后量子密钥对'
    };
    const isNegotiationPublicKey = type === 'static' || type === 'dynamic';
    regeneratingKeyType.value = type;
    try {
        const confirmed = await confirm({
            title: isNegotiationPublicKey ? '重置协商公钥' : '重置确认',
            message: isNegotiationPublicKey
                ? '确定要重新生成当前加密模式的协商公钥吗？\n重置后旧公钥将立即失效，\n使用旧公钥的客户端将无法完成加密协商。'
                : `确定要重新生成${typeLabels[type] || '密钥'}吗？将创建新版本密钥，旧密钥仍可使用，直到手动停用。客户端可以通过 X-Key-Version 头指定使用哪个版本的密钥。`,
            type: 'warning',
            confirmText: isNegotiationPublicKey ? '重置' : '确认重置',
            cancelText: '取消'
        });
        if (!confirmed) return;

        const res = await api.post(`/apps/${app.value.app_id}/regenerate`, { type });
        if (res.data.updates) {
            Object.assign(form, res.data.updates);
            if (res.data.updates.secret_key) app.value.secret_key = res.data.updates.secret_key;
            if (res.data.updates.obfuscation_key) app.value.obfuscation_key = res.data.updates.obfuscation_key;
        }
        toast.success(`${typeLabels[type] || '密钥'}已重置`);
        startSecretAutoHide();
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '重置失败'));
    } finally {
        regeneratingKeyType.value = '';
    }
};

const handleCopyAppId = () => {
    copy(app.value?.app_id || '');
    toast.success('已复制软件 ID');
};

const copyToClipboard = (text: string, label: string) => {
    if (!text) {
        toast.warning('内容为空');
        return;
    }
    copy(text);
    toast.success(`已复制${label}`);
};

const toggleTrialLimit = (v: boolean) => {
    form.trial_limit_enabled = v;
    // 触发边框动画
    trialLimitAnimation.value = v ? 'enabled' : 'disabled';
    setTimeout(() => trialLimitAnimation.value = 'none', 600);
    v ? toast.enabled('已开启试用限制') : toast.disabled('已关闭试用限制');
};

// 配置向导轮播
const guideTips = [
    '建议全开登录方式，以满足不同用户群体的需求',
    '修改加密模式后，需要同步更新客户端SDK版本',
    '心跳间隔推荐 60-180 秒，平衡检测与性能',
    '开启机器绑定可有效防止账号共享问题',
    '验证场景建议至少开启登录验证以防暴力破解',
    '计时模式适合订阅制，计点模式适合按次付费',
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
        <div v-else-if="app" :ref="appInfoScrollbarAlignment.setScrollContainer" data-testid="app-config-scroll" class="flex-1 overflow-y-auto overflow-x-hidden p-3 md:p-4 animate-in fade-in duration-300">
            <div :ref="appInfoScrollbarAlignment.setContentContainer" data-testid="app-config-content" class="space-y-3">
            <Tabs :modelValue="currentTab" class="w-full">
                <div data-testid="app-config-heading-group" class="xl:inline-grid xl:grid-cols-1">
                    <!-- 终端标识 -->
                    <div data-testid="app-config-identity" class="flex flex-row items-center gap-2 opacity-70 mb-2 xl:w-full">
                        <div data-testid="app-config-title-row" class="flex flex-1 min-w-0 items-center gap-2">
                            <Settings2 class="w-4 h-4 shrink-0 text-primary" />
                            <h2 class="min-w-0 truncate text-xs font-bold tracking-widest uppercase">配置管理: {{ form.name }}</h2>
                        </div>
                        <Badge data-testid="app-config-app-id" variant="secondary" class="max-w-[8rem] shrink-0 truncate font-mono text-[10px] h-4">{{ app.app_id }}</Badge>
                    </div>

                    <div data-testid="app-config-tabs-scroll" class="mb-4 overflow-x-auto overflow-y-hidden pb-1 xl:overflow-visible">
                    <TabsList data-testid="app-config-tabs-list" class="grid h-10 w-full grid-cols-4 border xl:inline-flex xl:w-auto xl:min-w-max">
                        <TabsTrigger value="basic" class="justify-center shrink-0 text-xs sm:text-sm px-2 sm:px-3 py-1 h-8 data-[state=active]:bg-primary data-[state=active]:text-primary-foreground data-[state=active]:shadow-none transition-all" @click="switchTab('basic')">
                            <Zap class="w-4 h-4 mr-1 sm:mr-2" /> 基础配置
                        </TabsTrigger>
                        <TabsTrigger value="security" class="justify-center shrink-0 text-xs sm:text-sm px-2 sm:px-3 py-1 h-8 data-[state=active]:bg-primary data-[state=active]:text-primary-foreground data-[state=active]:shadow-none transition-all" @click="switchTab('security')">
                            <Shield class="w-4 h-4 mr-1 sm:mr-2" /> 安全防御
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

                <TabsContent value="basic" data-testid="app-config-basic-layout" class="grid xl:grid-cols-2 gap-4 items-start mt-0">
                    <div class="space-y-4 flex flex-col">
                        <AppBusinessConfigCard
                            :name="form.name"
                            :description="form.description"
                            :app-id="app?.app_id"
                            :billing-mode="form.billing_mode"
                            :billing-mode-animation="billingModeAnimation"
                            :login-modes="loginModeList"
                            :login-mode-warning="loginModeWarning"
                            :login-mode-animation="loginModeAnimation"
                            @show-help="showHelp('business')"
                            @update:name="form.name = $event"
                            @copy-app-id="handleCopyAppId"
                            @switch-billing-mode="switchBillingMode"
                            @toggle-login-mode="toggleLoginMode"
                        />
                        <AppConfigGuideCard :tips="guideTips" :current-index="currentTipIndex" />
                    </div>

                    <AppEncryptionConfigCard
                        :encryption-mode="form.encryption_mode"
                        :encryption-options="encryptionOptions"
                        :stone-text-encrypted="stoneTextEncrypted"
                        :show-secret="showSecret"
                        :x25519-public-key="form.x25519_public_key"
                        :versions="versions"
                        :selected-version-id="selectedVersionId"
                        :selected-version-key="selectedVersionKey"
                        :version-key-resetting="!!resettingVersionKeyId"
                        :regenerating-key-type="regeneratingKeyType"
                        @show-help="showHelp('encryption')"
                        @switch-encryption-mode="switchEncryptionMode"
                        @show-secret="openSecretDialog('show')"
                        @select-version="onVersionSelect"
                        @edit-version-key="editVersionKeyDialog"
                        @reset-version-key="resetVersionKey"
                        @copy-version-key="copyToClipboard(selectedVersionKey, '版本密钥')"
                        @regenerate-key="handleRegenerate"
                        @copy-key="copyToClipboard(form.x25519_public_key || '', '协商密钥')"
                    />
                </TabsContent>

                <!-- Security Tab -->
                <TabsContent value="security" data-testid="app-config-security-layout" class="grid xl:grid-cols-2 gap-4 mt-0">
                    <AppDeviceSecurityCard
                        :captcha-options="captchaOptions"
                        :captcha-scenes="captchaScenesList"
                        :captcha-animation="captchaAnimation"
                        :allow-register-checked="allowRegisterChecked"
                        :bind-device-checked="bindDeviceChecked"
                        :bind-device-animation="bindDeviceAnimation"
                        :expired-login-checked="expiredLoginChecked"
                        :expired-login-animation="expiredLoginAnimation"
                        :allow-register-animation="allowRegisterAnimation"
                        :adaptive-heartbeat-checked="adaptiveHeartbeatChecked"
                        :adaptive-heartbeat-animation="adaptiveHeartbeatAnimation"
                        :heartbeat-interval="form.heartbeat_interval"
                        :min-heartbeat="form.min_heartbeat"
                        :max-heartbeat="form.max_heartbeat"
                        :allow-multi-instance="form.allow_multi_instance"
                        :allow-multi-device="form.allow_multi_device"
                        :max-instances="form.max_instances"
                        :max-devices="form.max_devices"
                        :max-instances-disabled="isMaxInstancesDisabled"
                        :max-devices-disabled="isMaxDevicesDisabled"
                        :multi-instance-animation="multiInstanceAnimation"
                        :multi-device-animation="multiDeviceAnimation"
                        @show-help="showHelp('heartbeat')"
                        @toggle-captcha="toggleCaptcha"
                        @toggle-bind-device="toggleBindDevice"
                        @toggle-expired-login="toggleExpiredLogin"
                        @toggle-allow-register="toggleAllowRegister"
                        @toggle-adaptive-heartbeat="toggleAdaptiveHeartbeat"
                        @update:heartbeat-interval="form.heartbeat_interval = $event"
                        @update:min-heartbeat="form.min_heartbeat = $event"
                        @update:max-heartbeat="form.max_heartbeat = $event"
                        @toggle-multi-instance="toggleMultiInstance"
                        @update:max-instances="form.max_instances = $event"
                        @toggle-multi-device="toggleMultiDevice"
                        @update:max-devices="form.max_devices = $event"
                    />
                    <AppSecuritySettingsCard
                        :unbind-disabled="isUnbindDisabled"
                        :default-unbind-quota="form.default_unbind_quota"
                        :unbind-cost-time="form.unbind_cost_time"
                        :unbind-cost="form.unbind_cost"
                        :max-unbinds-daily="form.max_unbinds_daily"
                        :auth-method-options="authMethodOptions"
                        :auth-methods="authMethodsList"
                        :auth-method-warning="authMethodWarning"
                        :auth-method-animation="authMethodAnimation"
                        :reset-fail-lock-minutes="form.reset_fail_lock_minutes"
                        :reset-fail-max-attempts="form.reset_fail_max_attempts"
                        :reset-daily-limit="form.reset_daily_limit"
                        :reset-code-cooldown="form.reset_code_cooldown"
                        :reset-code-daily-limit="form.reset_code_daily_limit"
                        :reset-limit-cycle-days="form.reset_limit_cycle_days"
                        :has-code-based-auth="hasCodeBasedAuth"
                        :code-auth-animation="codeAuthAnimation"
                        @show-help="showHelp('captcha')"
                        @update:default-unbind-quota="form.default_unbind_quota = $event"
                        @update:unbind-cost-time="form.unbind_cost_time = $event"
                        @update:unbind-cost="form.unbind_cost = $event"
                        @update:max-unbinds-daily="form.max_unbinds_daily = $event"
                        @toggle-auth-method="toggleAuthMethod"
                        @update:reset-fail-lock-minutes="form.reset_fail_lock_minutes = $event"
                        @update:reset-fail-max-attempts="form.reset_fail_max_attempts = $event"
                        @update:reset-daily-limit="form.reset_daily_limit = $event"
                        @update:reset-code-cooldown="form.reset_code_cooldown = $event"
                        @update:reset-code-daily-limit="form.reset_code_daily_limit = $event"
                        @update:reset-limit-cycle-days="form.reset_limit_cycle_days = $event"
                    />
                </TabsContent>

                <!-- Trial Tab -->
                <TabsContent value="trial" data-testid="app-config-trial-layout" class="grid xl:grid-cols-2 gap-4 mt-0">
                    <AppTrialConfigCard
                        :allow-trial="allowTrialChecked"
                        :trial-time="form.trial_time"
                        :trial-points="form.trial_points"
                        :trial-card-type="form.trial_card_type"
                        :card-type-options="cardTypeOptions"
                        :trial-limit="form.trial_limit"
                        :trial-limit-enabled="trialLimitChecked"
                        :trial-limit-disabled="isTrialLimitDisabled"
                        :allow-trial-animation="allowTrialAnimation"
                        :trial-limit-animation="trialLimitAnimation"
                        @show-help="showHelp('trial')"
                        @toggle-allow-trial="toggleAllowTrial"
                        @update:trial-time="form.trial_time = $event"
                        @update:trial-points="form.trial_points = $event"
                        @update:trial-card-type="form.trial_card_type = $event"
                        @update:trial-limit="form.trial_limit = $event"
                        @toggle-trial-limit="toggleTrialLimit"
                    />
                    <AppExtensionFeaturesCard
                        :market-enabled="marketEnabledChecked"
                        :shop-link-text="shopLinkText"
                        :shop-link-encrypted="shopLinkEncrypted"
                        :shop-alias-saving="shopAliasSaving"
                        :market-stock-alert="form.market_stock_alert"
                        :promotion-enabled="promotionChecked"
                        :allow-refund-enabled="allowRefundChecked"
                        :auto-deliver-enabled="autoDeliverChecked"
                        :cloud-enabled="cloudChecked"
                        :agent-enabled="agentChecked"
                        :market-animation="marketAnimation"
                        :promotion-animation="promotionAnimation"
                        :allow-refund-animation="allowRefundAnimation"
                        :auto-deliver-animation="autoDeliverAnimation"
                        :cloud-animation="cloudAnimation"
                        :agent-animation="agentAnimation"
                        @show-help="showHelp('market')"
                        @toggle-market="toggleMarket"
                        @edit-shop-url="editShopUrl"
                        @copy-shop-url="copyShopUrl"
                        @open-shop="openShop"
                        @regenerate-shop-key="regenerateShopKey"
                        @update:market-stock-alert="form.market_stock_alert = $event"
                        @toggle-promotion="togglePromotion"
                        @toggle-refund="toggleAllowRefund"
                        @toggle-auto-deliver="toggleAutoDeliver"
                        @toggle-cloud="toggleCloud"
                        @toggle-agent="toggleAgent"
                    />
                </TabsContent>

                <!-- Versions Tab -->
                <TabsContent value="versions" class="mt-0">
                    <AppVersionManagementPanel
                        :versions="versions"
                        :version-load-error="versionLoadError"
                        :version-drag-mode="versionDragMode"
                        :version-drag-index="versionDragIndex"
                        :version-drag-over-index="versionDragOverIndex"
                        :version-long-press-handlers="versionLongPressHandlers"
                        :show-secret="showSecret"
                        :publish-type="newVersionPublishType"
                        :new-version="newVersion"
                        :version-dragging="versionDragging"
                        :version-uploading="versionUploading"
                        :version-upload-progress="versionUploadProgress"
                        :selected-version-file="selectedVersionFile"
                        :version-deleting-id="deletingVersionId"
                        :version-key-resetting-id="resettingVersionKeyId"
                        :dialog-input-class="dialogInputClass"
                        :dialog-select-trigger-class="dialogSelectTriggerClass"
                        :dialog-textarea-class="dialogTextareaClass"
                        @retry-load="loadVersions"
                        @exit-drag-mode="exitVersionDragMode"
                        @drag-start="onVersionDragStart"
                        @drag-over="onVersionDragOver"
                        @drag-leave="onVersionDragLeave"
                        @drop-version="onVersionDrop"
                        @drag-end="onVersionDragEnd"
                        @delete-version="requestDeleteVersion"
                        @toggle-version-status="toggleVersionStatus"
                        @toggle-version-force-update="toggleVersionForceUpdate"
                        @reveal-version-key="revealVersionKey"
                        @edit-version-key="editVersionKey"
                        @reset-version-key="resetVersionKeyFor"
                        @copy-version-key="copyToClipboard($event, '版本密钥')"
                        @update:publish-type="newVersionPublishType = $event"
                        @update:new-version-field="updateNewVersionField"
                        @update:version-dragging="versionDragging = $event"
                        @select-version-file="selectedVersionFile = $event"
                        @upload-selected-file="uploadSelectedFile"
                        @create-version="handleCreateVersion"
                    />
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

    <AppVersionKeyDialog
        :open="!!editingVersionKey"
        :model-value="versionKeyInput"
        :input-class="dialogInputClass"
        @update:open="v => !v && (editingVersionKey = null)"
        @update:model-value="versionKeyInput = $event"
        @randomize="versionKeyInput = generateVersionKey()"
        @copy="copyToClipboard($event, '版本密钥')"
        @save="saveVersionKey"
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

    <!-- 删除版本确认弹窗 -->
    <ConfirmDeleteDialog
        :open="deleteVersionDialogOpen"
        :object-name="versionToDelete?.version ?? ''"
        object-label="版本"
        :is-processing="deletingVersionId !== ''"
        @update:open="v => deleteVersionDialogOpen = v"
        @confirm="doDeleteVersion"
    />
</template>

<style scoped>
/* 边框扫描动画 */
.border-sweep-green,
.border-sweep-red {
    position: relative;
    isolation: isolate;
    border-radius: 0.5rem;
    overflow: hidden;
}

.border-sweep-green::after,
.border-sweep-red::after {
    content: '';
    position: absolute;
    inset: 0;
    border-radius: 0.5rem;
    pointer-events: none;
}

.border-sweep-green::after {
    box-shadow: inset 0 0 0 2px hsl(var(--success));
    animation: flash-green 0.6s ease-out;
}

.border-sweep-red::after {
    box-shadow: inset 0 0 0 2px hsl(var(--destructive));
    animation: flash-red 0.6s ease-out;
}

@keyframes flash-green {
    0% { box-shadow: inset 0 0 0 0px transparent, 0 0 0px transparent; opacity: 0; }
    20% { box-shadow: inset 0 0 0 2px hsl(var(--success)), 0 0 15px hsl(var(--success)); opacity: 1; }
    50% { box-shadow: inset 0 0 0 2px hsl(var(--success)), 0 0 25px hsl(var(--success)); opacity: 1; }
    80% { box-shadow: inset 0 0 0 2px hsl(var(--success)), 0 0 15px hsl(var(--success)); opacity: 0.6; }
    100% { box-shadow: inset 0 0 0 0px transparent, 0 0 0px transparent; opacity: 0; }
}

@keyframes flash-red {
    0% { box-shadow: inset 0 0 0 0px transparent, 0 0 0px transparent; opacity: 0; }
    20% { box-shadow: inset 0 0 0 2px hsl(var(--destructive)), 0 0 15px hsl(var(--destructive)); opacity: 1; }
    50% { box-shadow: inset 0 0 0 2px hsl(var(--destructive)), 0 0 25px hsl(var(--destructive)); opacity: 1; }
    80% { box-shadow: inset 0 0 0 2px hsl(var(--destructive)), 0 0 15px hsl(var(--destructive)); opacity: 0.6; }
    100% { box-shadow: inset 0 0 0 0px transparent, 0 0 0px transparent; opacity: 0; }
}

/* 警告抖动动画 */
.shake-warning {
    animation: shake 0.5s ease-in-out;
}

@keyframes shake {
    0%, 100% { transform: translateX(0); }
    10%, 30%, 50%, 70%, 90% { transform: translateX(-4px); }
    20%, 40%, 60%, 80% { transform: translateX(4px); }
}
</style>
