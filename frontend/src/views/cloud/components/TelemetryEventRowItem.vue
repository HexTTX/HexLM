<script setup lang="ts">
// TelemetryEventRowItem: one reported event; personal identities link to their user profile,
// enterprise shared credentials only show their name.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import HoverTooltip from '@/components/HoverTooltip.vue';
import { Badge } from '@/components/ui/badge';
import { formatEventTime, telemetryExtraText, type TelemetryEvent } from '@/types/telemetry';

const props = defineProps<{
    event: TelemetryEvent;
}>();

const extraText = computed(() => telemetryExtraText(props.event.extra));
</script>

<template>
    <div data-testid="telemetry-event-row" class="min-w-0 px-3 py-2 text-sm md:px-4">
        <div class="flex min-w-0 items-center gap-2">
            <span data-testid="telemetry-event-time" class="shrink-0 font-mono text-xs text-muted-foreground">{{ formatEventTime(event.occurred_at) }}</span>
            <span data-testid="telemetry-event-type" class="truncate font-mono text-sm font-semibold text-foreground">{{ event.event_type }}</span>
            <Badge
                v-if="event.feat_code"
                data-testid="telemetry-event-feat"
                variant="outline"
                class="h-5 max-w-[9rem] shrink-0 border-primary/40 px-1.5 text-[10px] text-primary"
            ><span class="truncate">{{ event.feat_code }}</span></Badge>
        </div>
        <div class="mt-0.5 flex min-w-0 items-center gap-1 text-xs text-muted-foreground">
            <span v-if="event.shared" data-testid="telemetry-event-user" class="max-w-[12rem] shrink-0 truncate">{{ event.user_label }}</span>
            <RouterLink
                v-else
                data-testid="telemetry-event-user"
                :to="{ path: '/license/users', query: { user: event.end_user_id } }"
                class="max-w-[12rem] shrink-0 truncate text-primary hover:underline"
            >{{ event.user_label }}</RouterLink>
            <template v-if="extraText">
                <span class="shrink-0">·</span>
                <HoverTooltip :content="extraText" content-class="max-w-[28rem] break-all font-mono text-[11px]">
                    <span data-testid="telemetry-event-extra" class="min-w-0 truncate font-mono">{{ extraText }}</span>
                </HoverTooltip>
            </template>
        </div>
    </div>
</template>
