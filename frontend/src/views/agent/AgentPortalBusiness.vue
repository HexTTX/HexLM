<script setup lang="ts">
// AgentPortalBusiness: an agent's business board (FD 35.6): only his own revenue break, the orders
// recorded for him and the wholesale he bought, a month at a time. His payouts and grade have pages
// of their own.
import RevenueBreakCard from '@/views/dashboard/components/RevenueBreakCard.vue';
</script>

<template>
    <div data-testid="agent-business-dashboard" class="flex flex-1 min-h-0 flex-col gap-3 overflow-y-auto p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <RevenueBreakCard endpoint="/agent/ledger/revenue" line-param="app_id" :custom-range="false" />
    </div>
</template>
