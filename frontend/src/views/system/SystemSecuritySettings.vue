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
import { computed, onMounted, ref } from 'vue';
import { Switch } from '@/components/ui/switch';
import { Label } from '@/components/ui/label';
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from '@/components/ui/select';
import api from '@/lib/axios';
import { usePermission } from '@/composables/usePermission';
import { useToast } from '@/composables/useToast';
import { getErrorMessage } from '@/utils/errors';

const toast = useToast();
const { can } = usePermission();
const canEditSecurity = computed(() => can('system:update'));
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

const loadSecuritySettings = async (): Promise<boolean> => {
    try {
        const res = await api.get('system/security');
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

const updateCaptchaSetting = async () => {
    if (!canEditSecurity.value) return;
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
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '保存失败'));
    }
};

onMounted(() => {
    void loadSecuritySettings();
});

defineExpose({
    updateCaptchaSetting,
});
</script>

<template>
    <div class="grid w-full gap-3 h-full xl:grid-cols-2" data-testid="system-security-settings">
        <!-- Captcha Settings -->
        <div class="rounded-lg border border-border/60 bg-muted/10 p-3 space-y-3">
            <div class="flex items-center justify-between gap-2">
                <div class="space-y-0.5">
                    <div class="text-xs font-semibold text-foreground">图形验证码</div>
                    <p class="text-[10px] text-muted-foreground leading-relaxed">控制管理后台登录页是否启用图形验证码校验</p>
                </div>
                <Switch v-model="captchaState.enabled" :disabled="!canEditSecurity" @update:model-value="updateCaptchaSetting" />
            </div>

            <div class="flex items-center justify-between gap-2 border-t border-border/40 pt-2.5">
                <Label id="captcha-complexity-label" for="captcha-complexity-select" class="text-[11px] text-muted-foreground">复杂度</Label>
                <Select id="captcha-complexity-select" v-model="captchaState.complexity" :disabled="!canEditSecurity" @update:model-value="updateCaptchaSetting">
                    <SelectTrigger id="captcha-complexity-trigger" aria-labelledby="captcha-complexity-label" class="app-control-panel w-28 h-7 text-[11px]">
                        <SelectValue placeholder="选择复杂度" />
                    </SelectTrigger>
                    <SelectContent class="w-28 min-w-0">
                        <SelectItem v-for="level in captchaLevels" :key="level.value" :value="level.value">
                            {{ level.label }}
                        </SelectItem>
                    </SelectContent>
                </Select>
            </div>
        </div>

        <!-- Failure Lock Settings -->
        <div class="rounded-lg border border-border/60 bg-muted/10 p-3 space-y-3">
            <div class="flex items-center justify-between gap-2" data-testid="captcha-failure-lock">
                <div class="space-y-0.5">
                    <div class="text-xs font-semibold text-foreground">失败锁定</div>
                    <p class="text-[10px] text-muted-foreground leading-relaxed">按 用户名+IP 与纯 IP 双层统计，超阈值锁定</p>
                </div>
                <Switch v-model="captchaState.lock_enabled" :disabled="!canEditSecurity" @update:model-value="updateCaptchaSetting" />
            </div>

            <div class="grid grid-cols-1 gap-2 border-t border-border/40 pt-2.5 sm:grid-cols-2">
                <div class="rounded border border-border/60 bg-muted/15 p-2 space-y-1.5">
                    <div class="text-[10px] font-medium text-muted-foreground">用户名 + IP</div>
                    <div class="flex gap-1">
                        <label class="flex-1 space-y-0.5">
                            <span class="text-[10px] text-muted-foreground">窗口</span>
                            <input v-model.number="captchaState.userip_window_seconds" type="number" min="1" :disabled="!canEditSecurity" class="security-number-input app-control-panel w-full rounded border bg-background px-1.5 py-1 font-mono text-[11px] tabular-nums text-foreground disabled:opacity-60" @change="updateCaptchaSetting" />
                        </label>
                        <label class="flex-1 space-y-0.5">
                            <span class="text-[10px] text-muted-foreground">失败</span>
                            <input v-model.number="captchaState.userip_max_fails" type="number" min="1" :disabled="!canEditSecurity" class="security-number-input app-control-panel w-full rounded border bg-background px-1.5 py-1 font-mono text-[11px] tabular-nums text-foreground disabled:opacity-60" @change="updateCaptchaSetting" />
                        </label>
                        <label class="flex-1 space-y-0.5">
                            <span class="text-[10px] text-muted-foreground">锁定</span>
                            <input v-model.number="captchaState.userip_lock_seconds" type="number" min="1" :disabled="!canEditSecurity" class="security-number-input app-control-panel w-full rounded border bg-background px-1.5 py-1 font-mono text-[11px] tabular-nums text-foreground disabled:opacity-60" @change="updateCaptchaSetting" />
                        </label>
                    </div>
                </div>
                <div class="rounded border border-border/60 bg-muted/15 p-2 space-y-1.5">
                    <div class="text-[10px] font-medium text-muted-foreground">纯 IP 兜底</div>
                    <div class="flex gap-1">
                        <label class="flex-1 space-y-0.5">
                            <span class="text-[10px] text-muted-foreground">窗口</span>
                            <input v-model.number="captchaState.ip_window_seconds" type="number" min="1" :disabled="!canEditSecurity" class="security-number-input app-control-panel w-full rounded border bg-background px-1.5 py-1 font-mono text-[11px] tabular-nums text-foreground disabled:opacity-60" @change="updateCaptchaSetting" />
                        </label>
                        <label class="flex-1 space-y-0.5">
                            <span class="text-[10px] text-muted-foreground">失败</span>
                            <input v-model.number="captchaState.ip_max_fails" type="number" min="1" :disabled="!canEditSecurity" class="security-number-input app-control-panel w-full rounded border bg-background px-1.5 py-1 font-mono text-[11px] tabular-nums text-foreground disabled:opacity-60" @change="updateCaptchaSetting" />
                        </label>
                        <label class="flex-1 space-y-0.5">
                            <span class="text-[10px] text-muted-foreground">锁定</span>
                            <input v-model.number="captchaState.ip_lock_seconds" type="number" min="1" :disabled="!canEditSecurity" class="security-number-input app-control-panel w-full rounded border bg-background px-1.5 py-1 font-mono text-[11px] tabular-nums text-foreground disabled:opacity-60" @change="updateCaptchaSetting" />
                        </label>
                    </div>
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
