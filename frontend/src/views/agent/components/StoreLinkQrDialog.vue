<script setup lang="ts">
// StoreLinkQrDialog: the QR code of one store link with the full address, to copy or save as an
// image for posters and chats. The code is drawn in the browser; the address never leaves it.
import { ref, watch } from 'vue';
import QRCode from 'qrcode';
import { Copy, Download, Loader2, QrCode } from 'lucide-vue-next';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { storeLinkAddress, storeLinkName, type StoreLinkView } from '@/types/storeLink';

const props = defineProps<{
    link: StoreLinkView | null;
}>();

const emit = defineEmits<{
    'update:open': [value: boolean];
    copy: [link: StoreLinkView];
}>();

const image = ref('');
const failed = ref(false);

// Drawn at twice the shown size so the saved image stays sharp when printed.
const QR_PIXELS = 480;

watch(() => props.link, async link => {
    image.value = '';
    failed.value = false;
    if (!link) return;
    try {
        const drawn = await QRCode.toDataURL(storeLinkAddress(link.url), { width: QR_PIXELS, margin: 2, errorCorrectionLevel: 'M' });
        if (props.link === link) image.value = drawn;
    } catch {
        if (props.link === link) failed.value = true;
    }
}, { immediate: true });

function download() {
    const link = props.link;
    if (!link || !image.value) return;
    const anchor = document.createElement('a');
    anchor.href = image.value;
    anchor.download = `hexlm-store-${link.store_id}.png`;
    document.body.appendChild(anchor);
    anchor.click();
    anchor.remove();
}
</script>

<template>
    <Dialog v-if="link" :open="true" @update:open="emit('update:open', $event)">
        <DialogContent data-testid="store-link-qr-dialog" class="max-w-[420px] sm:p-6">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle class="flex items-center gap-2">
                    <QrCode class="h-5 w-5" /> 链接二维码
                </DialogTitle>
                <DialogDescription data-testid="store-link-qr-owner">{{ storeLinkName(link) }}的专属链接，扫码进商城</DialogDescription>
            </DialogHeader>

            <div class="flex flex-col items-center gap-3">
                <!-- Scanners need dark modules on a light ground whatever the theme. -->
                <div class="flex h-60 w-60 items-center justify-center rounded-lg border bg-white p-2">
                    <img v-if="image" data-testid="store-link-qr-image" :src="image" alt="专属链接二维码" class="h-full w-full" />
                    <span v-else-if="failed" data-testid="store-link-qr-failed" class="px-4 text-center text-xs text-destructive">二维码画不出来，请复制链接</span>
                    <Loader2 v-else class="h-5 w-5 animate-spin text-muted-foreground" />
                </div>
                <p data-testid="store-link-qr-url" class="w-full select-all break-all rounded-md border border-border/60 bg-muted/20 px-3 py-2 font-mono text-xs text-foreground">
                    {{ storeLinkAddress(link.url) }}
                </p>
            </div>

            <DialogFooter class="gap-2 sm:border-t sm:pt-4">
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" data-testid="store-link-qr-download" :disabled="!image" @click="download">
                    <Download class="mr-1.5 h-3.5 w-3.5" /> 下载图片
                </Button>
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" data-testid="store-link-qr-copy" @click="emit('copy', link)">
                    <Copy class="mr-1.5 h-3.5 w-3.5" /> 复制链接
                </Button>
                <Button class="sm:h-8 sm:px-3 sm:py-0" data-testid="store-link-qr-close" @click="emit('update:open', false)">关闭</Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
