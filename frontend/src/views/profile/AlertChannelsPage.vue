<script setup lang="ts">
// AlertChannelsPage: the signed-in account's own alert channels, opened from the avatar menu. The
// channels belong to the account: nobody else sees them, and only the owner has this page.
import AlertChannels from './alert/AlertChannels.vue';
</script>

<template>
    <div class="flex min-w-0 flex-1 overflow-x-hidden overflow-y-auto p-3 md:overflow-x-visible md:p-4" data-testid="alert-channels-page">
        <section class="app-content-panel flex min-w-0 flex-1 rounded-lg border border-border/70 p-2 text-card-foreground shadow-sm" data-testid="alert-channels-content">
            <AlertChannels />
        </section>
    </div>
</template>
