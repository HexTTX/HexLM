<script setup lang="ts">
// EndUserRowItem: one identity in the profile list; the whole row opens the detail dialog.
import { computed } from 'vue';
import { CalendarClock, Coins } from 'lucide-vue-next';
import { Badge } from '@/components/ui/badge';
import IdenticonAvatar from '@/components/IdenticonAvatar.vue';
import { formatDateTime } from '@/utils/formatters';
import { END_USER_MODE_LABELS, TIME_TIER_LABELS, endUserDisplayName, type EndUserListItem } from '@/types/endUser';
import type { EndUserAction } from './EndUserActions.vue';
import EndUserActionMenu from './EndUserActionMenu.vue';
import EndUserStatusBadges from './EndUserStatusBadges.vue';
import { OWNER_END_USER_PORTAL, type EndUserPortal } from './endUserPortal';
import { END_USER_LIST_COLUMNS } from './endUserListGrid';

const props = withDefaults(defineProps<{
    user: EndUserListItem;
    portal?: EndUserPortal;
}>(), {
    portal: () => OWNER_END_USER_PORTAL,
});

const emit = defineEmits<{
    open: [user: EndUserListItem];
    action: [action: EndUserAction, user: EndUserListItem];
}>();

const displayName = computed(() => endUserDisplayName(props.user));

// A second line that tells identities with the same display name apart.
const subline = computed(() => {
    const user = props.user;
    if (user.user_name && (user.email_masked || user.phone_masked)) return user.email_masked || user.phone_masked;
    return `ID ${user.id.slice(0, 8)}`;
});

const timeText = computed(() => {
    const entitlement = props.user.entitlement;
    if (entitlement.permanent) return '永久';
    if (!entitlement.expires_at) return '未开通时长';
    return `到期 ${formatDateTime(entitlement.expires_at, 'date')}`;
});

const tierText = computed(() => {
    const tier = props.user.entitlement.active_tier;
    return tier && !props.user.entitlement.permanent ? TIME_TIER_LABELS[tier] || tier : '';
});

const lastSeenText = computed(() => props.user.last_seen_at ? formatDateTime(props.user.last_seen_at) : '从未认证');
</script>

<template>
    <div
        data-testid="end-user-row"
        role="button"
        tabindex="0"
        class="cursor-pointer px-3 py-2.5 transition-colors hover:bg-muted/30 focus-visible:bg-muted/40 focus-visible:outline-none lg:px-0 lg:py-0"
        @click="emit('open', user)"
        @keydown.enter="emit('open', user)"
    >
        <div
            data-testid="end-user-row-grid"
            :class="['grid grid-cols-[32px_minmax(0,1fr)_auto] items-center gap-x-3 gap-y-1 text-sm lg:items-stretch lg:gap-0', END_USER_LIST_COLUMNS]"
        >
            <div data-testid="end-user-identity-cell" class="contents lg:flex lg:min-w-0 lg:items-center lg:gap-2 lg:p-3 lg:py-2">
                <IdenticonAvatar :seed="user.id" size="sm" :label="`${displayName}头像`" class="row-span-2 self-start lg:row-span-1 lg:self-center" />
                <div class="min-w-0">
                    <div class="flex min-w-0 items-center gap-2">
                        <p data-testid="end-user-name" class="truncate font-semibold text-foreground">{{ displayName }}</p>
                        <!-- Phones have no columns, so the level stays beside the name there. -->
                        <Badge v-if="user.level > 0" variant="outline" class="h-5 shrink-0 border-primary/30 px-1.5 text-xs font-normal text-primary lg:hidden">等级 {{ user.level }}</Badge>
                    </div>
                    <p data-testid="end-user-subline" class="hidden truncate text-xs text-muted-foreground lg:block">{{ subline }}</p>
                    <div data-testid="end-user-mobile-summary" class="mt-0.5 flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground lg:hidden">
                        <span>{{ END_USER_MODE_LABELS[user.mode] }}</span>
                        <span class="text-muted-foreground/40">·</span>
                        <span class="truncate">{{ timeText }}</span>
                        <span v-if="user.entitlement.coin_balance > 0" class="flex items-center gap-0.5"><Coins class="h-3 w-3" />{{ user.entitlement.coin_balance }}</span>
                    </div>
                </div>
            </div>

            <div data-testid="end-user-level-cell" class="hidden lg:flex lg:items-center lg:justify-center lg:p-3 lg:py-2">
                <Badge v-if="user.level > 0" variant="outline" class="h-5 border-primary/30 px-1.5 text-xs font-normal text-primary">等级 {{ user.level }}</Badge>
                <span v-else class="text-xs text-muted-foreground/60">—</span>
            </div>

            <div data-testid="end-user-mode-cell" class="hidden lg:flex lg:items-center lg:justify-center lg:p-3 lg:py-2">
                <Badge variant="outline" class="h-5 border-border/70 text-xs font-normal text-muted-foreground">{{ END_USER_MODE_LABELS[user.mode] }}</Badge>
            </div>

            <div data-testid="end-user-rights-cell" class="hidden min-w-0 lg:flex lg:flex-col lg:justify-center lg:p-3 lg:py-2">
                <p class="flex min-w-0 items-center gap-1 text-sm text-foreground">
                    <CalendarClock class="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
                    <span class="truncate">{{ timeText }}</span>
                    <span v-if="tierText" class="shrink-0 text-xs text-muted-foreground">{{ tierText }}</span>
                </p>
                <p v-if="user.entitlement.coin_balance > 0" data-testid="end-user-coins" class="mt-0.5 flex items-center gap-1 text-xs text-muted-foreground">
                    <Coins class="h-3.5 w-3.5 shrink-0" />{{ user.entitlement.coin_balance }} 币
                </p>
            </div>

            <div data-testid="end-user-status-cell" class="col-start-2 row-start-2 min-w-0 lg:col-auto lg:row-auto lg:flex lg:items-center lg:justify-center lg:p-3 lg:py-2">
                <EndUserStatusBadges :user="user" class="lg:justify-center" />
            </div>

            <div data-testid="end-user-last-seen-cell" class="hidden min-w-0 lg:flex lg:items-center lg:p-3 lg:py-2">
                <p class="truncate text-xs text-muted-foreground">{{ lastSeenText }}</p>
            </div>

            <div data-testid="end-user-actions-cell" class="col-start-3 row-span-2 row-start-1 flex items-start justify-end lg:col-auto lg:row-auto lg:items-center lg:p-3 lg:py-2" @click.stop @keydown.enter.stop>
                <EndUserActionMenu :user="user" :portal="portal" @detail="emit('open', $event)" @action="(action, target) => emit('action', action, target)" />
            </div>
        </div>
    </div>
</template>
