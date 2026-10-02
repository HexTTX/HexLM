<script setup lang="ts">
// PayBackLapsed: where a mobile payment comes back once its ticket no longer counts; the server
// sends valid tickets straight on to the order page.
import { onMounted } from 'vue';
import { AlertTriangle } from 'lucide-vue-next';
import StoreShell from './components/StoreShell.vue';

onMounted(() => {
    document.title = '订单';
});
</script>

<template>
    <StoreShell>
        <div data-testid="pay-back-lapsed" class="flex flex-col items-center gap-3 py-16 text-center">
            <AlertTriangle class="h-8 w-8 text-warning" />
            <p class="text-sm text-muted-foreground">
                <span class="hidden sm:inline">这条链接已失效，请回到下单的浏览器查看订单</span>
                <span class="sm:hidden">链接已失效，请回下单的浏览器看订单</span>
            </p>
        </div>
    </StoreShell>
</template>
