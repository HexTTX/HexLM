<script setup lang="ts">
// EnterpriseDevicesTab: the machines registered under the organization, those waiting for the list
// first; machines go on and off the list here, and old ones are dropped.
import { onMounted, ref, watch } from 'vue';
import { ListMinus, ListPlus, Loader2, MonitorSmartphone, Trash2 } from 'lucide-vue-next';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import HoverTooltip from '@/components/HoverTooltip.vue';
import ListEmptyState from '@/components/ListEmptyState.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import { Badge } from '@/components/ui/badge';
import { Button, TooltipButton } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { useSafeTimers, type SafeTimeoutHandle } from '@/composables/useSafeTimers';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { END_USER_DEVICE_STATUS_CLASSES, END_USER_DEVICE_STATUS_LABELS } from '@/types/endUser';
import { sharedCredentialName, type Enterprise, type EnterpriseDevice, type EnterpriseDevices } from '@/types/enterprise';
import { lostSessionHint, sessionDeviceLabel } from '@/types/session';
import { getErrorMessage } from '@/utils/errors';
import { formatDateTime } from '@/utils/formatters';
import { OWNER_ENTERPRISE_PORTAL, type EnterprisePortal } from './enterprisePortal';

const props = withDefaults(defineProps<{
    enterprise: Enterprise;
    portal?: EnterprisePortal;
    active?: boolean;
}>(), {
    portal: () => OWNER_ENTERPRISE_PORTAL,
    active: true,
});

const emit = defineEmits<{
    changed: [];
    'count-change': [count: number | null];
}>();

const toast = useToast();
const { setSafeTimeout, clearSafeTimeout } = useSafeTimers();
const devices = ref<EnterpriseDevices | null>(null);
const showInitialLoading = ref(false);
const loadError = ref('');
let loadingTimer: SafeTimeoutHandle | null = null;
let stale = false;
const granting = ref('');
const ungrantTarget = ref<EnterpriseDevice | null>(null);
const dropTarget = ref<EnterpriseDevice | null>(null);
const processing = ref(false);

const devicePath = (device: EnterpriseDevice) => `${props.portal.base(props.enterprise.organization_id)}/devices/${encodeURIComponent(device.chain_id)}`;

async function load() {
    const orgId = props.enterprise.organization_id;
    stale = false;
    loadError.value = '';
    clearSafeTimeout(loadingTimer);
    if (devices.value === null) {
        loadingTimer = setSafeTimeout(() => {
            if (devices.value === null && !loadError.value) showInitialLoading.value = true;
        }, 150);
    }
    try {
        const response = await api.get(`${props.portal.base(orgId)}/devices`);
        if (orgId !== props.enterprise.organization_id) return;
        const loaded = response.data.items || [];
        devices.value = { summary: response.data.summary, items: loaded };
        emit('count-change', loaded.length);
    } catch (err: unknown) {
        if (orgId !== props.enterprise.organization_id) return;
        loadError.value = getErrorMessage(err, '设备名单暂时不可用，请稍后重试');
    } finally {
        clearSafeTimeout(loadingTimer);
        loadingTimer = null;
        showInitialLoading.value = false;
    }
}

onMounted(load);
watch(() => props.enterprise.organization_id, () => {
    if (props.active) void load();
    else stale = true;
});
watch(() => props.active, active => {
    if (active && stale) void load();
});

function changed() {
    void load();
    emit('changed');
}

// Month and day, and the time when asked; the year only shows when it is not this year's.
function monthDay(value: string, withTime = false): string {
    const text = formatDateTime(value, withTime ? 'datetime' : 'date');
    return text.startsWith(`${new Date().getFullYear()}-`) ? text.slice(5) : text;
}

function credentialOf(device: EnterpriseDevice): string {
    return sharedCredentialName({ end_user_id: device.end_user_id, mode: device.credential_mode, name: device.credential_name });
}

// The machine's second line: whose credential, when it registered, then where its session runs
// from. Phones keep the credential and the heartbeat.
function meta(device: EnterpriseDevice, short = false): string {
    const heartbeat = device.last_heartbeat_at ? `心跳 ${formatDateTime(device.last_heartbeat_at, 'relative')}` : '';
    if (short) return [credentialOf(device), heartbeat || `登记于 ${monthDay(device.registered_at)}`].join(' · ');
    return [credentialOf(device), `登记于 ${monthDay(device.registered_at, true)}`, device.ip, device.location, heartbeat].filter(Boolean).join(' · ');
}

function statusLabel(device: EnterpriseDevice): string {
    return device.listed ? END_USER_DEVICE_STATUS_LABELS[device.status] : '未上名单';
}

function statusClass(device: EnterpriseDevice): string {
    return device.listed ? END_USER_DEVICE_STATUS_CLASSES[device.status] : 'bg-warning/10 text-warning';
}

function statusHint(device: EnterpriseDevice): string {
    if (device.status !== 'lost' || !device.last_heartbeat_at || !device.session_expires_at) return '';
    return lostSessionHint({ last_heartbeat_at: device.last_heartbeat_at, expires_at: device.session_expires_at });
}

// The confirm dialogs name the machine alone; with its credential the line would wrap on phones.
function deviceTitle(device: EnterpriseDevice): string {
    return sessionDeviceLabel(device);
}

async function grant(device: EnterpriseDevice) {
    if (granting.value) return;
    granting.value = device.chain_id;
    try {
        await api.post(`${devicePath(device)}/grant`);
        toast.success('已加入名单');
        changed();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '加入名单失败'));
    } finally {
        granting.value = '';
    }
}

async function confirmUngrant() {
    const target = ungrantTarget.value;
    if (!target || processing.value) return;
    processing.value = true;
    try {
        await api.post(`${devicePath(target)}/ungrant`);
        ungrantTarget.value = null;
        toast.success('已移出名单');
        changed();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '移出名单失败'));
    } finally {
        processing.value = false;
    }
}

async function confirmDrop() {
    const target = dropTarget.value;
    if (!target || processing.value) return;
    processing.value = true;
    try {
        await api.delete(devicePath(target));
        dropTarget.value = null;
        toast.success('已删除这台设备');
        changed();
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '删除设备失败'));
    } finally {
        processing.value = false;
    }
}
</script>

<template>
    <div data-testid="enterprise-devices" class="space-y-3">
        <Card class="overflow-hidden shadow-none border-border/60 bg-muted/15">
            <div class="flex items-center justify-between gap-2 border-b border-border/50 px-4 py-2 text-xs">
                <span class="font-semibold text-muted-foreground">设备名单</span>
            </div>
            <CardContent class="p-0">
                <div v-if="loadError" class="p-3">
                    <ListErrorState title="设备名单暂时不可用" :message="loadError" @retry="load" />
                </div>
                <div v-else-if="!devices" class="p-3">
                    <ListLoadingState v-if="showInitialLoading" />
                </div>
                <ListEmptyState v-else-if="devices.items.length === 0" data-testid="enterprise-devices-empty" :icon="MonitorSmartphone" message="还没有机器登记过" compact>
                    <p class="text-xs text-muted-foreground">
                        <span class="sm:hidden">登录一次就会出现，等你加入名单</span>
                        <span class="hidden sm:inline">员工用共用凭据在一台机器上登录一次，这台机器就会出现在这里，等你加入名单</span>
                    </p>
                </ListEmptyState>
                <div v-else class="divide-y divide-border/50">
                    <div v-for="device in devices.items" :key="device.chain_id" data-testid="enterprise-device" class="flex items-center justify-between gap-3 px-4 py-2.5 text-sm">
                        <div class="min-w-0 flex-1">
                            <!-- Phones keep the status next to the name, leaving the row's right side to the buttons. -->
                            <div class="flex min-w-0 items-center gap-2">
                                <p data-testid="enterprise-device-name" class="truncate font-medium text-foreground">{{ sessionDeviceLabel(device) }}</p>
                                <Badge data-testid="enterprise-device-status-short" :class="['h-5 shrink-0 border-transparent text-[10px] shadow-none sm:hidden', statusClass(device)]">{{ statusLabel(device) }}</Badge>
                            </div>
                            <p class="mt-0.5 truncate text-xs tabular-nums text-muted-foreground">
                                <span data-testid="enterprise-device-meta-short" class="sm:hidden">{{ meta(device, true) }}</span>
                                <span data-testid="enterprise-device-meta" class="hidden sm:inline">{{ meta(device) }}</span>
                            </p>
                        </div>
                        <div class="flex shrink-0 items-center gap-2">
                            <HoverTooltip :content="statusHint(device)">
                                <Badge data-testid="enterprise-device-status" :class="['hidden h-5 border-transparent text-[10px] shadow-none sm:inline-flex', statusClass(device)]">{{ statusLabel(device) }}</Badge>
                            </HoverTooltip>
                            <template v-if="device.listed">
                                <Button data-testid="enterprise-device-ungrant" variant="outline" size="sm" class="h-8 px-2.5 text-xs sm:h-7" @click="ungrantTarget = device">
                                    <ListMinus class="hidden w-3.5 h-3.5 mr-1 sm:inline" /> 移出名单
                                </Button>
                            </template>
                            <template v-else>
                                <Button data-testid="enterprise-device-grant" size="sm" class="h-8 px-2.5 text-xs sm:h-7" :disabled="Boolean(granting)" @click="grant(device)">
                                    <Loader2 v-if="granting === device.chain_id" class="w-3.5 h-3.5 mr-1 animate-spin" />
                                    <ListPlus v-else class="hidden w-3.5 h-3.5 mr-1 sm:inline" /> 加入名单
                                </Button>
                            </template>
                            <TooltipButton
                                data-testid="enterprise-device-drop"
                                label="删除设备"
                                variant="ghost"
                                size="icon"
                                class="h-8 w-8 text-muted-foreground hover:text-destructive"
                                @click="dropTarget = device"
                            >
                                <Trash2 class="w-4 h-4" />
                            </TooltipButton>
                        </div>
                    </div>
                </div>
            </CardContent>
        </Card>
    </div>

    <ActionConfirmDialog
        v-if="ungrantTarget"
        :open="true"
        title="移出名单"
        :description="deviceTitle(ungrantTarget)"
        notice="移出后这台机器当场断开，再登录会被拒（不在名单）；登记还在，随时可以再加回来。"
        notice-short="当场断开，随时可以再加回来"
        confirm-text="移出"
        confirm-variant="destructive"
        :icon="ListMinus"
        icon-class="text-destructive"
        :is-processing="processing"
        data-test-id="enterprise-device-ungrant"
        @update:open="value => { if (!value && !processing) ungrantTarget = null; }"
        @confirm="confirmUngrant"
    />

    <ActionConfirmDialog
        v-if="dropTarget"
        :open="true"
        title="删除设备"
        :description="deviceTitle(dropTarget)"
        notice="收回这台机器的登记与名单资格，在线的当场断开；它要重新登录才会再出现，出现后还要再加入名单。"
        notice-short="收回登记与名单，在线的当场断开"
        confirm-text="删除"
        confirm-variant="destructive"
        :icon="Trash2"
        icon-class="text-destructive"
        :is-processing="processing"
        data-test-id="enterprise-device-drop"
        @update:open="value => { if (!value && !processing) dropTarget = null; }"
        @confirm="confirmDrop"
    />
</template>
