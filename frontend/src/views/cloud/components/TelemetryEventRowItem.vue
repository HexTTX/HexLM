<script setup lang="ts">
// TelemetryEventRowItem: one reported event; personal identities link to their user profile,
// enterprise shared credentials only show their name. Wide screens lay it out in the list's columns;
// phones keep two lines per event.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import HoverTooltip from '@/components/HoverTooltip.vue';
import { Badge } from '@/components/ui/badge';
import { formatEventTime, telemetryExtraText, type TelemetryEvent } from '@/types/telemetry';
import { TELEMETRY_EVENT_COLUMNS } from './cloudListGrids';

const props = defineProps<{
    event: TelemetryEvent;
}>();

const extraText = computed(() => telemetryExtraText(props.event.extra));
</script>

<template>
    <div data-testid="telemetry-event-row" class="min-w-0 px-3 py-2 text-sm transition-colors hover:bg-muted/30 md:px-4 lg:px-0 lg:py-0">
        <div :class="['flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5 lg:grid lg:items-stretch lg:gap-0', TELEMETRY_EVENT_COLUMNS]">
            <div data-testid="telemetry-event-time-cell" class="shrink-0 lg:flex lg:items-center lg:justify-center lg:p-3 lg:py-2">
                <span data-testid="telemetry-event-time" class="font-mono text-xs tabular-nums text-muted-foreground">{{ formatEventTime(event.occurred_at) }}</span>
            </div>
            <div data-testid="telemetry-event-type-cell" class="flex min-w-0 flex-1 items-center gap-2 lg:p-3 lg:py-2">
                <span data-testid="telemetry-event-type" class="truncate font-mono text-sm font-semibold text-foreground">{{ event.event_type }}</span>
                <!-- Phones have no columns, so the feature code stays beside the type there. -->
                <Badge
                    v-if="event.feat_code"
                    data-testid="telemetry-event-feat"
                    variant="outline"
                    class="h-5 max-w-[9rem] shrink-0 whitespace-nowrap border-primary/40 px-1.5 text-xs text-primary lg:hidden"
                ><span class="truncate">{{ event.feat_code }}</span></Badge>
            </div>
            <div data-testid="telemetry-event-feat-cell" class="hidden min-w-0 lg:flex lg:items-center lg:justify-center lg:p-3 lg:py-2">
                <Badge
                    v-if="event.feat_code"
                    data-testid="telemetry-event-feat-wide"
                    variant="outline"
                    class="h-5 max-w-full whitespace-nowrap border-primary/40 px-1.5 text-xs text-primary"
                ><span class="truncate">{{ event.feat_code }}</span></Badge>
                <span v-else class="text-xs text-muted-foreground/55">—</span>
            </div>
            <div data-testid="telemetry-event-user-cell" class="flex w-full min-w-0 items-center gap-1 text-xs text-muted-foreground lg:contents">
                <div class="min-w-0 shrink-0 lg:flex lg:items-center lg:p-3 lg:py-2">
                    <span v-if="event.shared" data-testid="telemetry-event-user" class="block max-w-[12rem] truncate lg:max-w-full">{{ event.user_label }}</span>
                    <RouterLink
                        v-else
                        data-testid="telemetry-event-user"
                        :to="{ path: '/license/users', query: { user: event.end_user_id } }"
                        class="block max-w-[12rem] truncate text-primary hover:underline lg:max-w-full"
                    >{{ event.user_label }}</RouterLink>
                </div>
                <div data-testid="telemetry-event-extra-cell" class="flex min-w-0 items-center gap-1 lg:p-3 lg:py-2">
                    <template v-if="extraText">
                        <span class="shrink-0 lg:hidden">·</span>
                        <HoverTooltip :content="extraText" content-class="max-w-[28rem] break-all font-mono text-[11px]">
                            <span data-testid="telemetry-event-extra" class="min-w-0 truncate font-mono">{{ extraText }}</span>
                        </HoverTooltip>
                    </template>
                    <span v-else class="hidden text-muted-foreground/55 lg:inline">—</span>
                </div>
            </div>
        </div>
    </div>
</template>
