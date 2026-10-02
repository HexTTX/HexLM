<script setup lang="ts">
// StoreQrImage: a payment QR code drawn in the browser from what the channel handed over.
import { ref, watch } from 'vue';
import QRCode from 'qrcode';
import { Loader2 } from 'lucide-vue-next';

const props = defineProps<{
    content: string;
}>();

const image = ref('');
const failed = ref(false);

watch(() => props.content, async content => {
    image.value = '';
    failed.value = false;
    try {
        const drawn = await QRCode.toDataURL(content, { width: 440, margin: 2, errorCorrectionLevel: 'M' });
        if (props.content === content) image.value = drawn;
    } catch {
        if (props.content === content) failed.value = true;
    }
}, { immediate: true });
</script>

<template>
    <!-- Scanners need dark modules on a light ground whatever the scheme. -->
    <div class="flex h-56 w-56 items-center justify-center rounded-lg border bg-white p-2">
        <img v-if="image" data-testid="store-qr-image" :src="image" alt="付款二维码" class="h-full w-full" />
        <span v-else-if="failed" data-testid="store-qr-failed" class="px-4 text-center text-xs text-destructive">二维码画不出来，请刷新页面</span>
        <Loader2 v-else class="h-5 w-5 animate-spin text-muted-foreground" />
    </div>
</template>
