<script setup lang="ts">
import { ref, onMounted, computed } from 'vue';
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Switch } from '@/components/ui/switch';
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from '@/components/ui/select';
import {
    Dialog,
    DialogContent,
    DialogHeader,
    DialogTitle,
    DialogDescription,
    DialogFooter,
} from '@/components/ui/dialog';
import { useToast } from '@/composables/useToast';
import { useUserStore } from '@/stores/user';
import { cn } from '@/lib/utils';
import ListErrorState from '@/components/ListErrorState.vue';
import StaleDataAlert from '@/components/StaleDataAlert.vue';
import { Mail, MessageSquare, Send, Save, Loader2, Eye, EyeOff, TestTube, RefreshCw } from 'lucide-vue-next';
import api from '@/lib/axios';
import { getErrorMessage } from '@/utils/errors';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';

const toast = useToast();
const userStore = useUserStore();
const systemNotifyScrollbarAlignment = useScrollbarContentAlignment();

// 判断是否为代理商
const isAgent = computed(() => userStore.user?.role === 'agent');

const loading = ref(false);
const isRefreshing = ref(false);
const loadError = ref('');
const saving = ref(false);
const testing = ref(false);
const activeTab = ref<'email' | 'sms'>('email');
const hasLoadedConfig = ref(false);

// 邮箱配置
const emailConfig = ref({
    email_smtp_host: '',
    email_smtp_port: '587',
    email_username: '',
    email_password: '',
    email_from_name: 'HexLM',
    email_enabled: 'false'
});
type EmailConfigKey = keyof typeof emailConfig.value;
const emailConfigKeys = Object.keys(emailConfig.value) as EmailConfigKey[];

// 短信配置
const smsConfig = ref({
    sms_provider: 'aliyun',
    sms_access_key: '',
    sms_secret_key: '',
    sms_sign_name: '',
    sms_template_id: '',
    sms_app_id: '',
    sms_region: 'ap-guangzhou',
    sms_endpoint: '',
    sms_template_var: '#code#',
    sms_enabled: 'false'
});
type SmsConfigKey = keyof typeof smsConfig.value;
const smsConfigKeys = Object.keys(smsConfig.value) as SmsConfigKey[];

interface SystemConfigEntry {
    value?: string;
}

type SystemConfigMap = Record<string, SystemConfigEntry | undefined>;

function applyConfigValues<T extends Record<string, string>>(
    target: T,
    keys: Array<keyof T>,
    configs: SystemConfigMap,
) {
    keys.forEach((key) => {
        const configValue = configs[String(key)]?.value;
        if (typeof configValue === 'string') {
            target[key] = configValue as T[keyof T];
        }
    });
}

// 密码可见性
const showEmailPassword = ref(false);
const showSmsSecretKey = ref(false);
const secretInputAttrs = {
    autocomplete: 'off',
    spellcheck: 'false',
    'data-lpignore': 'true',
    'data-1p-ignore': 'true'
} as const;
const secretInputClass = 'h-9 pr-10';

// 测试弹窗
const testDialog = ref(false);
const testType = ref<'email' | 'sms'>('email');
const testTarget = ref('');

// 短信服务商选项
const smsProviders = [
    { value: 'aliyun', label: '阿里云' },
    { value: 'tencent', label: '腾讯云' },
    { value: 'juhe', label: '聚合数据' }
];

const smsProviderHelp = computed(() => {
    switch (smsConfig.value.sms_provider) {
        case 'tencent':
            return '腾讯云：Access Key 填 SecretId，Secret Key 填 SecretKey，App ID 填 SmsSdkAppId，Region 默认 ap-guangzhou。';
        case 'juhe':
            return '聚合数据：Access Key 填接口 key，模板ID填 tpl_id，模板变量默认 #code#。Secret Key 与签名可留空。';
        default:
            return '阿里云：Access Key 填 AccessKeyId，Secret Key 填 AccessKeySecret，模板变量名需为 code。';
    }
});

// 加载配置
async function loadConfigs(refresh = false) {
    // 代理商不允许访问系统配置
    if (isAgent.value) {
        loading.value = false;
        isRefreshing.value = false;
        loadError.value = '';
        hasLoadedConfig.value = false;
        return;
    }

    if (refresh && hasLoadedConfig.value) {
        isRefreshing.value = true;
    } else {
        loading.value = true;
    }
    loadError.value = '';
    try {
        const res = await api.get('system/configs');
        const configs: SystemConfigMap = res.data || {};

        // 填充邮箱配置
        applyConfigValues(emailConfig.value, emailConfigKeys, configs);

        // 填充短信配置
        applyConfigValues(smsConfig.value, smsConfigKeys, configs);
        hasLoadedConfig.value = true;
        return true;
    } catch (error: unknown) {
        loadError.value = getErrorMessage(error, '加载配置失败，请稍后重试');
        toast.error(loadError.value);
        return false;
    } finally {
        loading.value = false;
        isRefreshing.value = false;
    }
}

async function refreshConfigs() {
    const loaded = await loadConfigs(true);
    if (loaded) {
        toast.success('通知配置已刷新');
    }
}

// 保存邮箱配置
async function saveEmailConfig() {
    saving.value = true;
    try {
        await api.put('system/configs/email', {
            configs: emailConfig.value
        });
        toast.success('邮箱配置已更新');
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '保存失败'));
    } finally {
        saving.value = false;
    }
}

// 保存短信配置
async function saveSmsConfig() {
    saving.value = true;
    try {
        await api.put('system/configs/sms', {
            configs: smsConfig.value
        });
        toast.success('短信配置已更新');
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '保存失败'));
    } finally {
        saving.value = false;
    }
}

// 打开测试弹窗
function openTestDialog(type: 'email' | 'sms') {
    testType.value = type;
    testTarget.value = '';
    testDialog.value = true;
}

// 发送测试
async function sendTest() {
    if (!testTarget.value.trim()) {
        toast.warning('请输入测试目标');
        return;
    }

    testing.value = true;
    try {
        if (testType.value === 'email') {
            await api.post('system/configs/test-email', {
                to: testTarget.value
            });
            toast.success('测试邮件已发送，请检查收件箱');
        } else {
            await api.post('system/configs/test-sms', {
                phone: testTarget.value
            });
            toast.success('测试短信已发送，请检查手机');
        }
        testDialog.value = false;
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '发送失败'));
    } finally {
        testing.value = false;
    }
}

// 邮箱是否已配置
const emailConfigured = computed(() => {
    return emailConfig.value.email_smtp_host &&
           emailConfig.value.email_username &&
           emailConfig.value.email_password;
});

// 短信是否已配置
const smsConfigured = computed(() => {
    if (smsConfig.value.sms_provider === 'juhe') {
        return smsConfig.value.sms_access_key &&
               smsConfig.value.sms_template_id;
    }
    if (smsConfig.value.sms_provider === 'tencent') {
        return smsConfig.value.sms_access_key &&
               smsConfig.value.sms_secret_key &&
               smsConfig.value.sms_sign_name &&
               smsConfig.value.sms_template_id &&
               smsConfig.value.sms_app_id;
    }
    return smsConfig.value.sms_access_key &&
           smsConfig.value.sms_secret_key &&
           smsConfig.value.sms_sign_name &&
           smsConfig.value.sms_template_id;
});

// 邮箱启用状态的布尔值（用于Switch组件）
const emailEnabledBool = computed({
    get: () => emailConfig.value.email_enabled === 'true',
    set: (val) => {
        emailConfig.value.email_enabled = val ? 'true' : 'false';
    }
});

// 短信启用状态的布尔值（用于Switch组件）
const smsEnabledBool = computed({
    get: () => smsConfig.value.sms_enabled === 'true',
    set: (val) => {
        smsConfig.value.sms_enabled = val ? 'true' : 'false';
    }
});

// 当前 Tab 是否已配置
const currentConfigured = computed(() => {
    if (activeTab.value === 'email') {
        return emailConfigured.value;
    }
    return smsConfigured.value;
});

// 保存当前 Tab 的配置
async function saveCurrentConfig() {
    if (activeTab.value === 'email') {
        await saveEmailConfig();
    } else {
        await saveSmsConfig();
    }
}

onMounted(() => {
    loadConfigs();
});
</script>

<template>
    <!-- Teleport 操作按钮到 MainLayout 底栏 -->
    <Teleport to="#page-footer-actions" defer>

        <!-- 右侧：操作按钮 -->
        <div class="flex items-center space-x-2 ml-auto">
            <Button
                variant="outline"
                size="sm"
                @click="refreshConfigs"
                :disabled="loading || isRefreshing || saving"
                class="h-9 text-xs"
            >
                <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': isRefreshing }" />
                重新加载
            </Button>
            <Button
                variant="outline"
                size="sm"
                @click="openTestDialog(activeTab)"
                :disabled="loading || (loadError && !hasLoadedConfig) || !currentConfigured"
                class="h-9 text-xs"
            >
                <TestTube class="w-3.5 h-3.5 mr-1.5" />
                发送测试
            </Button>
            <Button
                size="sm"
                @click="saveCurrentConfig"
                :disabled="loading || (loadError && !hasLoadedConfig) || saving"
                class="h-9 text-xs px-6 font-bold shadow-md bg-primary hover:bg-primary/90"
            >
                <Loader2 v-if="saving" class="w-4 h-4 mr-2 animate-spin" />
                <Save v-else class="w-3.5 h-3.5 mr-1.5" />
                保存配置
            </Button>
        </div>
    </Teleport>

    <!-- 代理商提示 -->
    <div v-if="isAgent" class="flex flex-col items-center justify-center h-64 text-muted-foreground">
        <Mail class="h-12 w-12 mb-4 opacity-50" />
        <p class="text-lg font-medium">代理商无权访问系统配置</p>
        <p class="text-sm mt-2">请联系管理员获取相关权限</p>
    </div>

    <div v-else :ref="systemNotifyScrollbarAlignment.setScrollContainer" data-testid="system-notify-page" class="flex-1 overflow-y-auto p-3 md:p-4 animate-in fade-in duration-300">
        <div :ref="systemNotifyScrollbarAlignment.setContentContainer" data-testid="system-notify-content" class="min-w-0 space-y-3 md:space-y-4">
        <ListErrorState
            v-if="loadError && !hasLoadedConfig"
            title="通知配置暂时不可用"
            :message="loadError"
            @retry="refreshConfigs"
        />

        <template v-else>
        <StaleDataAlert
            v-if="loadError"
            title="当前显示的是上次成功加载的通知配置"
            :message="loadError"
            @retry="refreshConfigs"
        />
        <!-- 邮箱配置 -->
        <Card v-show="activeTab === 'email'" class="app-content-panel shadow-none border-muted">
            <CardHeader class="pb-3">
                <div class="flex items-start justify-between gap-4">
                    <div>
                        <CardTitle class="flex items-center gap-2 text-lg">
                            <Mail class="w-5 h-5 text-primary" />
                            SMTP 邮箱配置
                        </CardTitle>
                        <CardDescription>
                            配置 SMTP 服务器用于发送验证码邮件
                        </CardDescription>
                    </div>
                    <div class="flex items-center space-x-1 rounded-lg border border-border/50 bg-background/70 p-1 shrink-0">
                        <button @click="activeTab = 'email'"
                            :class="cn('flex items-center gap-1.5 px-2.5 py-1 text-xs font-medium rounded-md transition-colors',
                                activeTab === 'email' ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:bg-muted')">
                            <Mail class="w-3.5 h-3.5" />
                            邮箱
                        </button>
                        <button @click="activeTab = 'sms'"
                            :class="cn('flex items-center gap-1.5 px-2.5 py-1 text-xs font-medium rounded-md transition-colors',
                                activeTab === 'sms' ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:bg-muted')">
                            <MessageSquare class="w-3.5 h-3.5" />
                            短信
                        </button>
                    </div>
                </div>
            </CardHeader>
            <CardContent class="space-y-4">
                <!-- 启用开关 -->
                <div class="relative flex items-center justify-between rounded-lg border border-border/50 bg-background/70 p-3">
                    <div>
                        <p class="font-medium text-sm">启用邮箱验证</p>
                        <p class="text-xs text-muted-foreground">开启后用户可使用邮箱验证码重置密码</p>
                    </div>
                    <Switch v-model="emailEnabledBool" />
                </div>

                <!-- SMTP 服务器 -->
                <div class="grid grid-cols-2 gap-3">
                    <div class="space-y-1.5">
                        <Label for="system-notify-email-smtp-host" class="text-xs font-bold opacity-70 uppercase">SMTP 服务器</Label>
                        <Input
                            id="system-notify-email-smtp-host"
                            v-model="emailConfig.email_smtp_host"
                            placeholder="smtp.example.com"
                            class="h-9"
                        />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="system-notify-email-smtp-port" class="text-xs font-bold opacity-70 uppercase">端口</Label>
                        <Input
                            id="system-notify-email-smtp-port"
                            v-model="emailConfig.email_smtp_port"
                            placeholder="587"
                            class="h-9"
                        />
                    </div>
                </div>

                <!-- 账号密码 -->
                <div class="grid grid-cols-2 gap-3">
                    <div class="space-y-1.5">
                        <Label for="system-notify-email-username" class="text-xs font-bold opacity-70 uppercase">发件邮箱</Label>
                        <Input
                            id="system-notify-email-username"
                            v-model="emailConfig.email_username"
                            placeholder="noreply@example.com"
                            autocomplete="off"
                            data-lpignore="true"
                            data-1p-ignore="true"
                            class="h-9"
                        />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="system-notify-email-password" class="text-xs font-bold opacity-70 uppercase">授权密码</Label>
                        <div class="relative">
                            <Input
                                id="system-notify-email-password"
                                v-model="emailConfig.email_password"
                                v-bind="secretInputAttrs"
                                :type="showEmailPassword ? 'text' : 'password'"
                                placeholder="SMTP 授权密码"
                                :class="secretInputClass"
                            />
                            <button
                                type="button"
                                class="absolute right-3 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground"
                                @click="showEmailPassword = !showEmailPassword"
                            >
                                <Eye v-if="showEmailPassword" class="w-4 h-4" />
                                <EyeOff v-else class="w-4 h-4" />
                            </button>
                        </div>
                    </div>
                </div>

                <!-- 发件人名称 -->
                <div class="space-y-1.5">
                    <Label for="system-notify-email-from-name" class="text-xs font-bold opacity-70 uppercase">发件人名称</Label>
                    <Input
                        id="system-notify-email-from-name"
                        v-model="emailConfig.email_from_name"
                        placeholder="HexLM"
                        class="h-9 max-w-xs"
                    />
                    <p class="text-[10px] text-muted-foreground">显示在邮件发件人栏的名称</p>
                </div>
            </CardContent>
        </Card>

        <!-- 短信配置 -->
        <Card v-show="activeTab === 'sms'" class="app-content-panel shadow-none border-muted">
            <CardHeader class="pb-3">
                <div class="flex items-start justify-between gap-4">
                    <div>
                        <CardTitle class="flex items-center gap-2 text-lg">
                            <MessageSquare class="w-5 h-5 text-primary" />
                            短信服务配置
                        </CardTitle>
                        <CardDescription>
                            配置短信服务商 API 用于发送验证码短信
                        </CardDescription>
                    </div>
                    <div class="flex items-center space-x-1 rounded-lg border border-border/50 bg-background/70 p-1 shrink-0">
                        <button @click="activeTab = 'email'"
                            :class="cn('flex items-center gap-1.5 px-2.5 py-1 text-xs font-medium rounded-md transition-colors',
                                activeTab === 'email' ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:bg-muted')">
                            <Mail class="w-3.5 h-3.5" />
                            邮箱
                        </button>
                        <button @click="activeTab = 'sms'"
                            :class="cn('flex items-center gap-1.5 px-2.5 py-1 text-xs font-medium rounded-md transition-colors',
                                activeTab === 'sms' ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:bg-muted')">
                            <MessageSquare class="w-3.5 h-3.5" />
                            短信
                        </button>
                    </div>
                </div>
            </CardHeader>
            <CardContent class="space-y-4">
                <!-- 启用开关 -->
                <div class="relative flex items-center justify-between rounded-lg border border-border/50 bg-background/70 p-3">
                    <div>
                        <p class="font-medium text-sm">启用短信验证</p>
                        <p class="text-xs text-muted-foreground">开启后用户可使用短信验证码重置密码</p>
                    </div>
                    <Switch v-model="smsEnabledBool" />
                </div>

                <!-- 服务商选择 -->
                <div class="space-y-1.5">
                    <Label id="system-notify-sms-provider-label" for="system-notify-sms-provider" class="text-xs font-bold opacity-70 uppercase">短信服务商</Label>
                    <Select id="system-notify-sms-provider" v-model="smsConfig.sms_provider">
                        <SelectTrigger id="system-notify-sms-provider-trigger" aria-labelledby="system-notify-sms-provider-label" class="w-full max-w-xs h-9">
                            <SelectValue placeholder="选择服务商" />
                        </SelectTrigger>
                        <SelectContent>
                            <SelectItem
                                v-for="provider in smsProviders"
                                :key="provider.value"
                                :value="provider.value"
                            >
                                <span>{{ provider.label }}</span>
                            </SelectItem>
                        </SelectContent>
                    </Select>
                </div>

                <!-- API 密钥 -->
                <div class="grid grid-cols-2 gap-3">
                    <div class="space-y-1.5">
                        <Label for="system-notify-sms-access-key" class="text-xs font-bold opacity-70 uppercase">Access Key</Label>
                        <Input
                            id="system-notify-sms-access-key"
                            v-model="smsConfig.sms_access_key"
                            :placeholder="smsConfig.sms_provider === 'tencent' ? 'SecretId' : (smsConfig.sms_provider === 'juhe' ? 'API Key' : 'AccessKeyId')"
                            class="h-9"
                        />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="system-notify-sms-secret-key" class="text-xs font-bold opacity-70 uppercase">Secret Key</Label>
                        <div class="relative">
                            <Input
                                id="system-notify-sms-secret-key"
                                v-model="smsConfig.sms_secret_key"
                                v-bind="secretInputAttrs"
                                :type="showSmsSecretKey ? 'text' : 'password'"
                                :placeholder="smsConfig.sms_provider === 'tencent' ? 'SecretKey' : (smsConfig.sms_provider === 'juhe' ? '聚合数据可留空' : 'AccessKeySecret')"
                                :class="secretInputClass"
                            />
                            <button
                                type="button"
                                class="absolute right-3 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground"
                                @click="showSmsSecretKey = !showSmsSecretKey"
                            >
                                <Eye v-if="showSmsSecretKey" class="w-4 h-4" />
                                <EyeOff v-else class="w-4 h-4" />
                            </button>
                        </div>
                    </div>
                </div>

                <!-- 签名和模板 -->
                <div class="grid grid-cols-2 gap-3">
                    <div class="space-y-1.5">
                        <Label for="system-notify-sms-sign-name" class="text-xs font-bold opacity-70 uppercase">短信签名</Label>
                        <Input
                            id="system-notify-sms-sign-name"
                            v-model="smsConfig.sms_sign_name"
                            placeholder="您的签名名称"
                            class="h-9"
                        />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="system-notify-sms-template-id" class="text-xs font-bold opacity-70 uppercase">模板ID</Label>
                        <Input
                            id="system-notify-sms-template-id"
                            v-model="smsConfig.sms_template_id"
                            :placeholder="smsConfig.sms_provider === 'juhe' ? 'tpl_id' : 'SMS_123456789'"
                            class="h-9"
                        />
                    </div>
                </div>

                <div v-if="smsConfig.sms_provider === 'tencent'" class="grid grid-cols-2 gap-3">
                    <div class="space-y-1.5">
                        <Label for="system-notify-sms-app-id" class="text-xs font-bold opacity-70 uppercase">短信应用 ID</Label>
                        <Input
                            id="system-notify-sms-app-id"
                            v-model="smsConfig.sms_app_id"
                            placeholder="1400000000"
                            class="h-9"
                        />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="system-notify-sms-region" class="text-xs font-bold opacity-70 uppercase">地域</Label>
                        <Input
                            id="system-notify-sms-region"
                            v-model="smsConfig.sms_region"
                            placeholder="ap-guangzhou"
                            class="h-9"
                        />
                    </div>
                </div>

                <div class="grid grid-cols-2 gap-3">
                    <div class="space-y-1.5">
                        <Label for="system-notify-sms-endpoint" class="text-xs font-bold opacity-70 uppercase">自定义 Endpoint</Label>
                        <Input
                            id="system-notify-sms-endpoint"
                            v-model="smsConfig.sms_endpoint"
                            :placeholder="smsConfig.sms_provider === 'juhe' ? 'https://v.juhe.cn/sms/send' : '默认供应商 endpoint'"
                            class="h-9"
                        />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="system-notify-sms-template-var" class="text-xs font-bold opacity-70 uppercase">模板变量</Label>
                        <Input
                            id="system-notify-sms-template-var"
                            v-model="smsConfig.sms_template_var"
                            :placeholder="smsConfig.sms_provider === 'juhe' ? '#code#' : 'code'"
                            class="h-9"
                        />
                    </div>
                </div>

                <!-- 提示信息 -->
                <div class="p-3 rounded-lg bg-amber-50 dark:bg-amber-950/20 border border-amber-200 dark:border-amber-800">
                    <p class="text-xs text-amber-800 dark:text-amber-200">
                        <strong>提示：</strong>{{ smsProviderHelp }}
                    </p>
                </div>
            </CardContent>
        </Card>
        </template>
        </div>
    </div>

    <!-- 测试发送弹窗 -->
    <Dialog v-model:open="testDialog">
        <DialogContent class="max-w-[520px]">
            <DialogHeader>
                <DialogTitle>
                    {{ testType === 'email' ? '发送测试邮件' : '发送测试短信' }}
                </DialogTitle>
                <DialogDescription>
                    {{ testType === 'email' ? '输入接收测试邮件的邮箱地址' : '输入接收测试短信的手机号码' }}
                </DialogDescription>
            </DialogHeader>
            <div class="py-4">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6">
                    <Label for="system-notify-test-target" class="text-xs font-bold opacity-70 uppercase">接收目标</Label>
                    <Input
                        id="system-notify-test-target"
                        v-model="testTarget"
                        :placeholder="testType === 'email' ? 'test@example.com' : '13800138000'"
                        class="mt-2 h-9"
                    />
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
                        {{ testType === 'email' ? '邮箱地址' : '手机号码' }}
                    </span>
                </div>
            </div>
            <DialogFooter>
                <Button variant="outline" @click="testDialog = false">取消</Button>
                <Button @click="sendTest" :disabled="testing">
                    <Loader2 v-if="testing" class="w-4 h-4 mr-2 animate-spin" />
                    <Send v-else class="w-4 h-4 mr-2" />
                    发送
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
