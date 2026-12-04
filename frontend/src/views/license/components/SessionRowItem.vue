<script setup lang="ts">
// SessionRowItem: one terminal session in the session monitor, as a table row on wide screens and
// a card on narrow ones; the row opens the identity's profile.
import { computed } from 'vue';
import { Unplug } from 'lucide-vue-next';
import HoverTooltip from '@/components/HoverTooltip.vue';
import IdenticonAvatar from '@/components/IdenticonAvatar.vue';
import { Badge } from '@/components/ui/badge';
import { TooltipButton } from '@/components/ui/button';
import { END_USER_MODE_LABELS, endUserDisplayName } from '@/types/endUser';
import {
    lostSessionHint,
    SESSION_STATUS_CLASSES,
    SESSION_STATUS_LABELS,
    sessionDeviceLabel,
    sessionVersionLabel,
    type AdminSession,
} from '@/types/session';
import { formatDateTime } from '@/utils/formatters';
import { SESSION_LIST_COLUMNS } from './sessionListGrid';

const props = defineProps<{
    session: AdminSession;
    layout: 'table' | 'card';
}>();

const emit = defineEmits<{
    open: [session: AdminSession];
    disconnect: [session: AdminSession];
}>();

const userName = computed(() => endUserDisplayName(props.session.user));
const modeLabel = computed(() => END_USER_MODE_LABELS[props.session.user.mode] ?? '');
const place = computed(() => [props.session.location, props.session.carrier].filter(Boolean).join(' '));
const heartbeat = computed(() => formatDateTime(props.session.last_heartbeat_at, 'relative'));
// The card's last line: where the device connects from and when it last beat.
const cardMeta = computed(() => [[props.session.ip || '—', place.value].filter(Boolean).join(' '), `心跳 ${heartbeat.value}`].join(' · '));
const statusHint = computed(() => props.session.status === 'lost' ? lostSessionHint(props.session) : '');

// Sign-in time as month-day and time; the year only matters for sessions that would not exist.
const signedIn = computed(() => {
    const value = formatDateTime(props.session.created_at);
    return value.length > 5 ? value.slice(5) : value;
});
</script>

<template>
    <div
        data-testid="session-row"
        :data-session-id="session.id"
        role="button"
        tabindex="0"
        class="cursor-pointer text-sm transition-colors hover:bg-muted/30 focus-visible:bg-muted/40 focus-visible:outline-none"
        :class="layout === 'table'
            ? ['grid items-stretch', SESSION_LIST_COLUMNS]
            : 'space-y-1 px-3 py-2.5'"
        @click="emit('open', session)"
        @keydown.enter="emit('open', session)"
    >
        <template v-if="layout === 'table'">
            <div class="flex min-w-0 items-center gap-2.5 px-3 py-2">
                <IdenticonAvatar :seed="session.user.id" size="sm" :label="`${userName}头像`" class="shrink-0" />
                <div class="min-w-0">
                    <p data-testid="session-user" class="truncate font-medium text-foreground">{{ userName }}</p>
                    <p class="truncate text-xs text-muted-foreground">{{ modeLabel }}</p>
                </div>
            </div>
            <div class="flex min-w-0 flex-col justify-center px-3 py-2">
                <p data-testid="session-device" class="truncate" :class="session.device_info ? 'text-foreground' : 'text-muted-foreground/70'">{{ sessionDeviceLabel(session) }}</p>
                <p data-testid="session-version" class="truncate text-xs text-muted-foreground">版本 <span class="font-mono tabular-nums">{{ sessionVersionLabel(session) }}</span></p>
            </div>
            <div class="flex min-w-0 flex-col justify-center px-3 py-2">
                <p data-testid="session-ip" class="truncate font-mono text-xs tabular-nums" :class="session.ip ? 'text-foreground' : 'text-muted-foreground/55'">{{ session.ip || '—' }}</p>
                <p data-testid="session-place" class="min-h-4 truncate text-xs" :class="place ? 'text-muted-foreground' : 'text-muted-foreground/55'">{{ place || '—' }}</p>
            </div>
            <div class="flex items-center justify-center px-3 py-2">
                <span data-testid="session-signed-in" class="truncate font-mono text-xs tabular-nums text-muted-foreground">{{ signedIn }}</span>
            </div>
            <div class="flex items-center justify-center px-3 py-2">
                <span data-testid="session-heartbeat" class="truncate text-xs tabular-nums text-muted-foreground">{{ heartbeat }}</span>
            </div>
            <div class="flex items-center justify-center px-3 py-2">
                <HoverTooltip :content="statusHint">
                    <Badge data-testid="session-status" :class="['h-5 border-transparent text-xs shadow-none', SESSION_STATUS_CLASSES[session.status]]">{{ SESSION_STATUS_LABELS[session.status] }}</Badge>
                </HoverTooltip>
            </div>
            <div class="flex items-center justify-center px-3 py-2" @click.stop @keydown.enter.stop>
                <TooltipButton
                    data-testid="session-disconnect"
                    label="断开这台设备"
                    variant="ghost"
                    size="icon"
                    class="h-8 w-8 text-destructive hover:bg-destructive/10 hover:text-destructive"
                    @click="emit('disconnect', session)"
                >
                    <Unplug class="h-4 w-4" />
                </TooltipButton>
            </div>
        </template>

        <template v-else>
            <div class="flex min-w-0 items-center gap-2">
                <span data-testid="session-user" class="min-w-0 truncate font-medium text-foreground">{{ userName }}</span>
                <HoverTooltip :content="statusHint">
                    <Badge data-testid="session-status" :class="['h-5 shrink-0 border-transparent text-xs shadow-none', SESSION_STATUS_CLASSES[session.status]]">{{ SESSION_STATUS_LABELS[session.status] }}</Badge>
                </HoverTooltip>
                <div class="ml-auto shrink-0" @click.stop @keydown.enter.stop>
                    <TooltipButton
                        data-testid="session-disconnect"
                        label="断开这台设备"
                        variant="ghost"
                        size="icon"
                        class="h-10 w-10 text-destructive hover:bg-destructive/10 hover:text-destructive sm:h-8 sm:w-8"
                        @click="emit('disconnect', session)"
                    >
                        <Unplug class="h-4 w-4" />
                    </TooltipButton>
                </div>
            </div>
            <p data-testid="session-device" class="truncate text-xs text-foreground/80">
                {{ sessionDeviceLabel(session) }} · 版本 <span class="font-mono tabular-nums">{{ sessionVersionLabel(session) }}</span>
            </p>
            <p data-testid="session-meta" class="truncate text-xs text-muted-foreground">{{ cardMeta }}</p>
        </template>
    </div>
</template>
