<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Textarea } from '@/components/ui/textarea';
import { Switch } from '@/components/ui/switch';
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from '@/components/ui/select';
import {
    ChevronDown,
    ChevronUp,
    Clock,
    KeyRound,
    Loader2,
    ShieldCheck,
} from 'lucide-vue-next';
import api from '@/lib/axios';
import { useToast } from '@/composables/useToast';
import { getErrorMessage } from '@/utils/errors';

interface AppKeyReencryptionFailure {
    app_id: string;
    name: string;
    field: string;
    error: string;
}

interface AppKeyReencryptionResult {
    dry_run: boolean;
    total_apps: number;
    checked_apps: number;
    reencrypted_apps: number;
    skipped_apps: number;
    total_fields: number;
    checked_fields: number;
    reencrypted_fields: number;
    failed_fields: number;
    failures: AppKeyReencryptionFailure[];
}

const toast = useToast();
const jwtCollapsed = ref(false);
const jwtActing = ref<'rotate' | 'invalidate' | ''>('');
const appKeyActing = ref<'dry-run' | 'execute' | ''>('');
const appKeyConfirmText = ref('');
const appKeyReencryptResult = ref<AppKeyReencryptionResult | null>(null);
const savingSecurity = ref(false);
const jwtState = ref({
    version: 1,
    secret_preview: '',
    access_token_expire: 0,
    refresh_token_expire: 0,
});
const captchaState = ref({
    enabled: true,
    complexity: 'medium' as 'low' | 'medium' | 'high',
    lock_enabled: true,
    userip_window_seconds: 300,
    userip_max_fails: 5,
    userip_lock_seconds: 900,
    ip_window_seconds: 300,
    ip_max_fails: 20,
    ip_lock_seconds: 900,
});
const captchaLevels = [
    { value: 'low', label: '低复杂度' },
    { value: 'medium', label: '中复杂度' },
    { value: 'high', label: '高复杂度' },
] as const;

const loadJWTState = async (): Promise<boolean> => {
    try {
        const res = await api.get('system/security');
        Object.assign(jwtState.value, res.data.jwt);
        if (res.data.captcha) {
            captchaState.value.enabled = !!res.data.captcha.enabled;
            captchaState.value.complexity = res.data.captcha.complexity ?? 'medium';
            captchaState.value.lock_enabled = !!res.data.captcha.lock_enabled;
            captchaState.value.userip_window_seconds = res.data.captcha.userip_window_seconds ?? 300;
            captchaState.value.userip_max_fails = res.data.captcha.userip_max_fails ?? 5;
            captchaState.value.userip_lock_seconds = res.data.captcha.userip_lock_seconds ?? 900;
            captchaState.value.ip_window_seconds = res.data.captcha.ip_window_seconds ?? 300;
            captchaState.value.ip_max_fails = res.data.captcha.ip_max_fails ?? 20;
            captchaState.value.ip_lock_seconds = res.data.captcha.ip_lock_seconds ?? 900;
        }
        return true;
    } catch (err) {
        console.error('加载安全配置失败', err);
        return false;
    }
};

const saveCaptchaSettings = async () => {
    if (savingSecurity.value) return;
    savingSecurity.value = true;
    try {
        await api.put('system/security', {
            captcha_enabled: captchaState.value.enabled,
            captcha_complexity: captchaState.value.complexity,
            captcha_lock_enabled: captchaState.value.lock_enabled,
            captcha_lock_userip_window_seconds: captchaState.value.userip_window_seconds,
            captcha_lock_userip_max_fails: captchaState.value.userip_max_fails,
            captcha_lock_userip_lock_seconds: captchaState.value.userip_lock_seconds,
            captcha_lock_ip_window_seconds: captchaState.value.ip_window_seconds,
            captcha_lock_ip_max_fails: captchaState.value.ip_max_fails,
            captcha_lock_ip_lock_seconds: captchaState.value.ip_lock_seconds,
        });
        toast.success('安全配置已保存');
        await loadJWTState();
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '保存失败'));
    } finally {
        savingSecurity.value = false;
    }
};

const doJWTAction = async (action: 'rotate' | 'invalidate') => {
    if (jwtActing.value) return;
    jwtActing.value = action;
    try {
        await api.post('system/security/jwt', { action });
        toast.success(action === 'rotate' ? 'JWT 已轮换' : '现有令牌已失效');
        await loadJWTState();
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '操作失败'));
    } finally {
        jwtActing.value = '';
    }
};

const runAppKeyReencryption = async (dryRun: boolean) => {
    if (appKeyActing.value) return;
    if (!dryRun && appKeyConfirmText.value.trim() !== 'REENCRYPT') {
        toast.error('请输入 REENCRYPT 后再执行');
        return;
    }

    appKeyActing.value = dryRun ? 'dry-run' : 'execute';
    try {
        const res = await api.post<AppKeyReencryptionResult>('system/security/app-keys/reencrypt', {
            dry_run: dryRun,
            confirm: !dryRun,
        });
        appKeyReencryptResult.value = res.data;
        if (dryRun) {
            toast.success(res.data.failed_fields === 0 ? '应用密钥 dry-run 通过' : '应用密钥 dry-run 存在失败字段');
        } else {
            toast.success(res.data.failed_fields === 0 ? '应用密钥已重加密' : '应用密钥重加密完成但存在失败字段');
        }
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '应用密钥重加密失败'));
    } finally {
        appKeyActing.value = '';
    }
};

onMounted(() => {
    void loadJWTState();
});

defineExpose({
    saveCaptchaSettings,
    doJWTAction,
    runAppKeyReencryption,
});
</script>

<template>
    <div class="w-full space-y-4" data-testid="system-security-settings">
        <Card class="shadow-none border-muted overflow-hidden">
            <CardContent class="p-0">
                <div class="p-4 cursor-pointer hover:bg-background/70 transition-colors" @click="jwtCollapsed = !jwtCollapsed">
                    <div class="flex items-center justify-between gap-3">
                        <div>
                            <h3 class="font-bold flex items-center">
                                <ShieldCheck class="w-4 h-4 mr-2 text-primary" /> 安全配置
                            </h3>
                            <p class="text-xs text-muted-foreground mt-1">管理后台登录验证码配置，并保留 JWT 状态与安全操作</p>
                        </div>
                        <div class="flex items-center space-x-3 text-xs text-muted-foreground">
                            <Badge variant="secondary">v{{ jwtState.version }}</Badge>
                            <component
                                :is="jwtCollapsed ? ChevronDown : ChevronUp"
                                class="w-4 h-4 text-muted-foreground transition-transform duration-300"
                            />
                        </div>
                    </div>
                </div>

                <div v-show="!jwtCollapsed" class="p-4 pt-0 space-y-4">
                    <div class="rounded-lg border border-border/50 bg-background/70 p-4 space-y-4">
                        <div class="flex flex-col gap-3 md:flex-row md:items-center md:justify-between">
                            <div>
                                <div class="text-sm font-medium">图形验证码</div>
                                <p class="text-xs text-muted-foreground mt-1">控制后台登录是否展示验证码，以及验证码复杂度档位。</p>
                            </div>
                            <div class="flex items-center gap-3">
                                <span class="text-sm text-muted-foreground">启用</span>
                                <Switch v-model="captchaState.enabled" @click.stop />
                            </div>
                        </div>

                        <div class="flex flex-col gap-3 md:flex-row md:items-center md:justify-between">
                            <div class="space-y-1">
                                <div class="text-sm font-medium">验证码复杂度</div>
                                <p class="text-xs text-muted-foreground">低 / 中 / 高 三档会影响字符长度与干扰程度。</p>
                            </div>
                            <div class="flex items-center gap-3">
                                <Select v-model="captchaState.complexity">
                                    <SelectTrigger class="w-40" @click.stop>
                                        <SelectValue placeholder="选择复杂度" />
                                    </SelectTrigger>
                                    <SelectContent>
                                        <SelectItem v-for="level in captchaLevels" :key="level.value" :value="level.value">
                                            {{ level.label }}
                                        </SelectItem>
                                    </SelectContent>
                                </Select>
                            </div>
                        </div>

                        <div class="flex flex-col gap-3 md:flex-row md:items-center md:justify-between border-t pt-4">
                            <div>
                                <div class="text-sm font-medium">验证码失败锁定</div>
                                <p class="text-xs text-muted-foreground mt-1">按 用户名+IP 与纯 IP 双层统计错误次数，达到阈值后临时锁定登录。</p>
                            </div>
                            <div class="flex items-center gap-3">
                                <span class="text-sm text-muted-foreground">启用</span>
                                <Switch v-model="captchaState.lock_enabled" @click.stop />
                            </div>
                        </div>

                        <div class="grid grid-cols-1 lg:grid-cols-2 gap-4">
                            <div class="rounded-lg border bg-background/40 p-4 space-y-3">
                                <div class="text-sm font-medium">用户名 + IP</div>
                                <div class="grid grid-cols-3 gap-3">
                                    <label class="space-y-1 text-xs text-muted-foreground">
                                        <span>窗口秒数</span>
                                        <input v-model.number="captchaState.userip_window_seconds" type="number" min="1" class="w-full rounded-md border bg-background px-3 py-2 text-sm text-foreground" @click.stop />
                                    </label>
                                    <label class="space-y-1 text-xs text-muted-foreground">
                                        <span>最大失败</span>
                                        <input v-model.number="captchaState.userip_max_fails" type="number" min="1" class="w-full rounded-md border bg-background px-3 py-2 text-sm text-foreground" @click.stop />
                                    </label>
                                    <label class="space-y-1 text-xs text-muted-foreground">
                                        <span>锁定秒数</span>
                                        <input v-model.number="captchaState.userip_lock_seconds" type="number" min="1" class="w-full rounded-md border bg-background px-3 py-2 text-sm text-foreground" @click.stop />
                                    </label>
                                </div>
                            </div>

                            <div class="rounded-lg border bg-background/40 p-4 space-y-3">
                                <div class="text-sm font-medium">纯 IP 兜底</div>
                                <div class="grid grid-cols-3 gap-3">
                                    <label class="space-y-1 text-xs text-muted-foreground">
                                        <span>窗口秒数</span>
                                        <input v-model.number="captchaState.ip_window_seconds" type="number" min="1" class="w-full rounded-md border bg-background px-3 py-2 text-sm text-foreground" @click.stop />
                                    </label>
                                    <label class="space-y-1 text-xs text-muted-foreground">
                                        <span>最大失败</span>
                                        <input v-model.number="captchaState.ip_max_fails" type="number" min="1" class="w-full rounded-md border bg-background px-3 py-2 text-sm text-foreground" @click.stop />
                                    </label>
                                    <label class="space-y-1 text-xs text-muted-foreground">
                                        <span>锁定秒数</span>
                                        <input v-model.number="captchaState.ip_lock_seconds" type="number" min="1" class="w-full rounded-md border bg-background px-3 py-2 text-sm text-foreground" @click.stop />
                                    </label>
                                </div>
                            </div>
                        </div>

                        <div class="flex justify-end">
                            <Button size="sm" @click.stop="saveCaptchaSettings" :disabled="savingSecurity">
                                <Loader2 v-if="savingSecurity" class="w-4 h-4 mr-2 animate-spin" />
                                保存配置
                            </Button>
                        </div>
                    </div>

                    <div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-3">
                        <div class="min-h-[88px] rounded-lg border border-border/50 bg-background/70 px-3 py-2.5">
                            <div class="flex items-center gap-2 text-xs text-muted-foreground">
                                <Clock class="w-3.5 h-3.5" />
                                Access Token
                            </div>
                            <div class="text-base font-bold mt-1.5">{{ jwtState.access_token_expire }} 秒</div>
                        </div>

                        <div class="min-h-[88px] rounded-lg border border-border/50 bg-background/70 px-3 py-2.5">
                            <div class="flex items-center gap-2 text-xs text-muted-foreground">
                                <Clock class="w-3.5 h-3.5" />
                                Refresh Token
                            </div>
                            <div class="text-base font-bold mt-1.5">{{ jwtState.refresh_token_expire }} 秒</div>
                        </div>

                        <div class="flex min-h-[88px] flex-col rounded-lg border border-border/50 bg-background/70 px-3 py-2.5">
                            <div>
                                <div class="flex items-center gap-2 text-xs text-muted-foreground">
                                    <KeyRound class="w-3.5 h-3.5" />
                                    密钥预览
                                </div>
                                <div class="font-mono text-xs mt-1.5 break-all leading-5">{{ jwtState.secret_preview }}</div>
                            </div>

                            <div class="mt-auto flex justify-end gap-2 pt-2">
                                <Button size="sm" @click.stop="doJWTAction('rotate')" :disabled="jwtActing !== ''">
                                    <Loader2 v-if="jwtActing === 'rotate'" class="w-4 h-4 mr-2 animate-spin" />
                                    轮换 JWT
                                </Button>
                                <Button size="sm" variant="destructive" @click.stop="doJWTAction('invalidate')" :disabled="jwtActing !== ''">
                                    <Loader2 v-if="jwtActing === 'invalidate'" class="w-4 h-4 mr-2 animate-spin" />
                                    现有令牌全部失效
                                </Button>
                            </div>
                        </div>
                    </div>

                    <div class="rounded-lg border border-border/50 bg-background/70 p-4 space-y-4">
                        <div class="flex flex-col gap-3 lg:flex-row lg:items-start lg:justify-between">
                            <div class="space-y-1">
                                <div class="text-sm font-medium">应用密钥重加密</div>
                                <p class="text-xs text-muted-foreground">重新封装应用通信密钥、签名密钥和动态模式私钥密文。</p>
                            </div>
                            <div class="flex flex-col gap-2 sm:flex-row sm:items-center">
                                <Button size="sm" variant="outline" @click.stop="runAppKeyReencryption(true)" :disabled="appKeyActing !== ''">
                                    <Loader2 v-if="appKeyActing === 'dry-run'" class="w-4 h-4 mr-2 animate-spin" />
                                    Dry-run
                                </Button>
                                <Button
                                    size="sm"
                                    variant="destructive"
                                    @click.stop="runAppKeyReencryption(false)"
                                    :disabled="appKeyActing !== '' || appKeyConfirmText.trim() !== 'REENCRYPT'"
                                >
                                    <Loader2 v-if="appKeyActing === 'execute'" class="w-4 h-4 mr-2 animate-spin" />
                                    执行重加密
                                </Button>
                            </div>
                        </div>

                        <div class="grid grid-cols-1 lg:grid-cols-[minmax(0,1fr)_240px] gap-3">
                            <div class="grid grid-cols-2 md:grid-cols-4 gap-3">
                                <div class="rounded-md border bg-background/40 px-3 py-2">
                                    <div class="text-xs text-muted-foreground">应用</div>
                                    <div class="text-base font-semibold mt-1">{{ appKeyReencryptResult?.checked_apps ?? 0 }}/{{ appKeyReencryptResult?.total_apps ?? 0 }}</div>
                                </div>
                                <div class="rounded-md border bg-background/40 px-3 py-2">
                                    <div class="text-xs text-muted-foreground">字段</div>
                                    <div class="text-base font-semibold mt-1">{{ appKeyReencryptResult?.checked_fields ?? 0 }}/{{ appKeyReencryptResult?.total_fields ?? 0 }}</div>
                                </div>
                                <div class="rounded-md border bg-background/40 px-3 py-2">
                                    <div class="text-xs text-muted-foreground">已写回</div>
                                    <div class="text-base font-semibold mt-1">{{ appKeyReencryptResult?.reencrypted_fields ?? 0 }}</div>
                                </div>
                                <div class="rounded-md border bg-background/40 px-3 py-2">
                                    <div class="text-xs text-muted-foreground">失败</div>
                                    <div class="text-base font-semibold mt-1">{{ appKeyReencryptResult?.failed_fields ?? 0 }}</div>
                                </div>
                            </div>

                            <label class="space-y-1 text-xs text-muted-foreground">
                                <span>确认执行</span>
                                <input
                                    v-model="appKeyConfirmText"
                                    type="text"
                                    autocomplete="off"
                                    class="w-full rounded-md border bg-background px-3 py-2 text-sm text-foreground"
                                    placeholder="REENCRYPT"
                                    @click.stop
                                />
                            </label>
                        </div>

                        <div v-if="appKeyReencryptResult?.failures.length" class="space-y-2">
                            <div class="text-xs font-medium text-destructive">失败明细</div>
                            <Textarea
                                readonly
                                class="min-h-[96px] font-mono text-xs"
                                :model-value="appKeyReencryptResult.failures.map(item => `${item.app_id} ${item.field}: ${item.error}`).join('\n')"
                            />
                        </div>
                    </div>
                </div>
            </CardContent>
        </Card>
    </div>
</template>
