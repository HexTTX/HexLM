<script setup lang="ts">
// EndUserStatusBadges: the rights state, a manual hold and a trial grant as small badges.
import { Badge } from '@/components/ui/badge';
import { cn } from '@/lib/utils';
import { END_USER_STATE_LABELS, type EndUserListItem, type EndUserState } from '@/types/endUser';

defineProps<{
    user: Pick<EndUserListItem, 'state' | 'held' | 'entitlement'>;
}>();

const stateClasses: Record<EndUserState, string> = {
    active: 'bg-success/10 text-success',
    expired: 'bg-muted text-muted-foreground',
    paused: 'bg-warning/10 text-warning',
};
</script>

<template>
    <div data-testid="end-user-status-badges" class="flex min-w-0 flex-wrap items-center gap-1">
        <Badge data-testid="end-user-state-badge" :class="cn('h-5 border-transparent text-[10px] shadow-none', stateClasses[user.state])">
            {{ END_USER_STATE_LABELS[user.state] }}
        </Badge>
        <Badge v-if="user.held" data-testid="end-user-held-badge" class="h-5 border-transparent bg-destructive/10 text-[10px] text-destructive shadow-none">
            人工冻结
        </Badge>
        <Badge v-if="user.entitlement.trial_grant" data-testid="end-user-trial-badge" variant="outline" class="h-5 border-primary/30 text-[10px] text-primary">
            试用
        </Badge>
    </div>
</template>
