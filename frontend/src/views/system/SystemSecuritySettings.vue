/******************************************************************************
 *  File: frontend/src/views/system/SystemSecuritySettings.vue
 *  Description: Vue component SystemSecuritySettings for SystemSecuritySettings, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-04
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { Button } from '@/components/ui/button';
import { Textarea } from '@/components/ui/textarea';
import { Switch } from '@/components/ui/switch';
import { Label } from '@/components/ui/label';
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from '@/components/ui/select';
import {
    Clock,
    KeyRound,
    Loader2,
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
    const jwtActing = ref<'rotate' | 'invalidate' | ''>('');
const appKeyActing = ref<'dry-run' | 'execute' | ''>('');
const appKeyConfirmText = ref('');
const appKeyReencryptResult = ref<AppKeyReencryptionResult | null>(null);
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
    registration_ip_daily_limit: 0,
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
            captchaState.value.registration_ip_daily_limit = res.data.captcha.registration_ip_daily_limit ?? 0;
        }
        return true;
    } catch (err) {
        console.error('加载安全配置失败', err);
        return false;
    }
};

const updateCaptchaSetting = async () => {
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
            registration_ip_daily_limit: captchaState.value.registration_ip_daily_limit,
        });
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '保存失败'));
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
    updateCaptchaSetting,
    doJWTAction,
    runAppKeyReencryption,
});
</script>

<template>
    <div class="grid gap-3 h-full xl:grid-cols-2" data-testid="system-security-settings">

        <!-- ===== Left: Captcha Settings ===== -->
        <div class="rounded-lg border border-border/60 bg-muted/10 p-3 space-y-3">

            <!-- Captcha enabled + version badge -->
            <div class="flex items-center justify-between gap-2">
                <div class="text-xs font-bold text-muted-foreground uppercase tracking-wider">图形验证码</div>
                <div class="flex items-center gap-2">
                    <span class="inline-flex items-center rounded-md bg-primary/10 px-2 py-0.5 text-[11px] font-bold tracking-wide text-primary">v{{ jwtState.version }}</span>
                    <Switch v-model="captchaState.enabled" @update:model-value="updateCaptchaSetting" />
                </div>
            </div>

            <div class="flex items-center justify-between gap-2">
                <Label id="captcha-complexity-label" for="captcha-complexity-select" class="text-[11px] text-muted-foreground">复杂度</Label>
                <Select id="captcha-complexity-select" v-model="captchaState.complexity" @update:model-value="updateCaptchaSetting">
                    <SelectTrigger id="captcha-complexity-trigger" aria-labelledby="captcha-complexity-label" class="w-28 h-7 text-[11px]">
                        <SelectValue placeholder="选择复杂度" />
                    </SelectTrigger>
                    <SelectContent class="w-28 min-w-0">
                        <SelectItem v-for="level in captchaLevels" :key="level.value" :value="level.value">
                            {{ level.label }}
                        </SelectItem>
                    </SelectContent>
                </Select>
            </div>

            <div class="flex items-center justify-between gap-2 border-t border-border/40 pt-2.5" data-testid="registration-ip-daily-limit">
                <div class="space-y-0.5">
                    <Label for="registration-ip-daily-limit" class="text-xs font-bold text-muted-foreground uppercase tracking-wider">每 IP 每日成功注册上限</Label>
                    <p class="text-[10px] text-muted-foreground leading-relaxed">0 表示不限制，仅统计注册成功的请求</p>
                </div>
                <input
                    id="registration-ip-daily-limit"
                    v-model.number="captchaState.registration_ip_daily_limit"
                    type="number"
                    min="0"
                    step="1"
                    class="security-number-input w-16 shrink-0 rounded border bg-background px-1.5 py-1 text-[11px] text-foreground"
                    @change="updateCaptchaSetting"
                />
            </div>

            <!-- Failure lock -->
            <div class="flex items-center justify-between gap-2 border-t border-border/40 pt-2.5" data-testid="captcha-failure-lock">
                <div class="space-y-0.5">
                    <div class="text-xs font-bold text-muted-foreground uppercase tracking-wider">失败锁定</div>
                    <p class="text-[10px] text-muted-foreground leading-relaxed">按 用户名+IP 与纯 IP 双层统计，超阈值锁定</p>
                </div>
                <Switch v-model="captchaState.lock_enabled" />
            </div>

            <!-- Lock params -->
            <div class="grid grid-cols-2 gap-2">
                <div class="rounded border bg-background/40 p-2 space-y-1.5">
                    <div class="text-[10px] font-bold text-muted-foreground uppercase tracking-wider">用户名 + IP</div>
                    <div class="flex gap-1">
                        <label class="flex-1 space-y-0.5">
                            <span class="text-[10px] text-muted-foreground">窗口</span>
                            <input v-model.number="captchaState.userip_window_seconds" type="number" min="1" class="security-number-input w-full rounded border bg-background px-1.5 py-1 text-[11px] text-foreground" />
                        </label>
                        <label class="flex-1 space-y-0.5">
                            <span class="text-[10px] text-muted-foreground">失败</span>
                            <input v-model.number="captchaState.userip_max_fails" type="number" min="1" class="security-number-input w-full rounded border bg-background px-1.5 py-1 text-[11px] text-foreground" />
                        </label>
                        <label class="flex-1 space-y-0.5">
                            <span class="text-[10px] text-muted-foreground">锁定</span>
                            <input v-model.number="captchaState.userip_lock_seconds" type="number" min="1" class="security-number-input w-full rounded border bg-background px-1.5 py-1 text-[11px] text-foreground" />
                        </label>
                    </div>
                </div>
                <div class="rounded border bg-background/40 p-2 space-y-1.5">
                    <div class="text-[10px] font-bold text-muted-foreground uppercase tracking-wider">纯 IP 兜底</div>
                    <div class="flex gap-1">
                        <label class="flex-1 space-y-0.5">
                            <span class="text-[10px] text-muted-foreground">窗口</span>
                            <input v-model.number="captchaState.ip_window_seconds" type="number" min="1" class="security-number-input w-full rounded border bg-background px-1.5 py-1 text-[11px] text-foreground" />
                        </label>
                        <label class="flex-1 space-y-0.5">
                            <span class="text-[10px] text-muted-foreground">失败</span>
                            <input v-model.number="captchaState.ip_max_fails" type="number" min="1" class="security-number-input w-full rounded border bg-background px-1.5 py-1 text-[11px] text-foreground" />
                        </label>
                        <label class="flex-1 space-y-0.5">
                            <span class="text-[10px] text-muted-foreground">锁定</span>
                            <input v-model.number="captchaState.ip_lock_seconds" type="number" min="1" class="security-number-input w-full rounded border bg-background px-1.5 py-1 text-[11px] text-foreground" />
                        </label>
                    </div>
                </div>
            </div>
        </div>

        <!-- ===== Right: JWT + App Key Reencryption ===== -->
        <div class="flex flex-col gap-3 min-h-0">

            <!-- JWT stats -->
            <div class="grid grid-cols-2 gap-2">
                <div class="grid grid-rows-2 gap-[3px] min-h-0">
                    <div class="rounded-lg border border-border/50 bg-background/70 px-2.5 py-[5px] flex items-center justify-between gap-2">
                        <div class="flex items-center gap-1.5 text-[10px] text-muted-foreground">
                            <Clock class="w-3 h-3" />
                            Access Token
                        </div>
                        <div class="text-xs font-bold whitespace-nowrap">{{ jwtState.access_token_expire }} 秒</div>
                    </div>
                    <div class="rounded-lg border border-border/50 bg-background/70 px-2.5 py-[5px] flex items-center justify-between gap-2">
                        <div class="flex items-center gap-1.5 text-[10px] text-muted-foreground">
                            <Clock class="w-3 h-3" />
                            Refresh Token
                        </div>
                        <div class="text-xs font-bold whitespace-nowrap">{{ jwtState.refresh_token_expire }} 秒</div>
                    </div>
                </div>
                <div class="rounded-lg border border-border/50 bg-background/70 p-2 flex flex-col justify-between gap-1.5">
                    <div class="flex items-center gap-1.5 text-[10px] text-muted-foreground">
                        <KeyRound class="w-3 h-3" />
                        密钥预览
                    </div>
                    <div class="font-mono text-[10px] break-all leading-3">{{ jwtState.secret_preview }}</div>
                    <div class="flex gap-1.5">
                        <Button size="sm" class="h-5 text-[10px] px-2 flex-1" @click="doJWTAction('rotate')" :disabled="jwtActing !== ''">
                            <Loader2 v-if="jwtActing === 'rotate'" class="w-3 h-3 mr-1 animate-spin" />
                            轮换
                        </Button>
                        <Button size="sm" variant="destructive" class="h-5 text-[10px] px-2 flex-1" @click="doJWTAction('invalidate')" :disabled="jwtActing !== ''">
                            <Loader2 v-if="jwtActing === 'invalidate'" class="w-3 h-3 mr-1 animate-spin" />
                            失效
                        </Button>
                    </div>
                </div>
            </div>

            <!-- App key reencryption -->
            <div class="flex-1 rounded-lg border border-border/60 bg-muted/10 p-3 space-y-2.5">

                <div class="flex items-center justify-between gap-2">
                    <p class="text-[11px] text-muted-foreground leading-relaxed">重新封装应用通信密钥、签名密钥和动态模式私钥密文</p>
                    <div class="flex gap-1.5 shrink-0">
                        <Button size="sm" variant="outline" class="h-7 text-[11px] px-2.5" @click="runAppKeyReencryption(true)" :disabled="appKeyActing !== ''">
                            <Loader2 v-if="appKeyActing === 'dry-run'" class="w-3 h-3 mr-1 animate-spin" />
                            Dry-run
                        </Button>
                        <Button size="sm" variant="destructive" class="h-7 text-[11px] px-2.5" @click="runAppKeyReencryption(false)" :disabled="appKeyActing !== '' || appKeyConfirmText.trim() !== 'REENCRYPT'">
                            <Loader2 v-if="appKeyActing === 'execute'" class="w-3 h-3 mr-1 animate-spin" />
                            执行
                        </Button>
                    </div>
                </div>

                <div class="grid grid-cols-1 gap-2.5">
                    <div class="grid grid-cols-2 lg:grid-cols-4 gap-2">
                        <div class="rounded border bg-background/40 px-2 py-1.5">
                            <div class="text-[10px] text-muted-foreground">应用</div>
                            <div class="text-xs font-semibold mt-0.5">{{ appKeyReencryptResult?.checked_apps ?? 0 }}/{{ appKeyReencryptResult?.total_apps ?? 0 }}</div>
                        </div>
                        <div class="rounded border bg-background/40 px-2 py-1.5">
                            <div class="text-[10px] text-muted-foreground">字段</div>
                            <div class="text-xs font-semibold mt-0.5">{{ appKeyReencryptResult?.checked_fields ?? 0 }}/{{ appKeyReencryptResult?.total_fields ?? 0 }}</div>
                        </div>
                        <div class="rounded border bg-background/40 px-2 py-1.5">
                            <div class="text-[10px] text-muted-foreground">已写回</div>
                            <div class="text-xs font-semibold mt-0.5">{{ appKeyReencryptResult?.reencrypted_fields ?? 0 }}</div>
                        </div>
                        <div class="rounded border bg-background/40 px-2 py-1.5">
                            <div class="text-[10px] text-muted-foreground">失败</div>
                            <div class="text-xs font-semibold mt-0.5">{{ appKeyReencryptResult?.failed_fields ?? 0 }}</div>
                        </div>
                    </div>

                    <div class="flex items-center gap-2">
                        <Label for="app-key-reencrypt-confirm" class="sr-only">输入 REENCRYPT 确认</Label>
                        <input
                            id="app-key-reencrypt-confirm"
                            v-model="appKeyConfirmText"
                            type="text"
                            autocomplete="off"
                            class="flex-1 rounded border bg-background px-2 py-1.5 text-[11px] text-foreground placeholder:text-muted-foreground"
                            placeholder="输入 REENCRYPT 确认"
                        />
                    </div>
                </div>

                <div v-if="appKeyReencryptResult?.failures.length" class="space-y-1.5">
                    <Label for="app-key-reencrypt-failures" class="text-[11px] font-medium text-destructive">失败明细</Label>
                    <Textarea
                        id="app-key-reencrypt-failures"
                        readonly
                        class="min-h-[56px] font-mono text-[11px]"
                        :model-value="appKeyReencryptResult.failures.map(item => `${item.app_id} ${item.field}: ${item.error}`).join('\n')"
                    />
                </div>
            </div>
        </div>
    </div>
</template>

<style scoped>
.security-number-input {
    appearance: textfield;
    -moz-appearance: textfield;
}

.security-number-input::-webkit-inner-spin-button,
.security-number-input::-webkit-outer-spin-button {
    margin: 0;
    -webkit-appearance: none;
}
</style>
