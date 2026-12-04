<script setup lang="ts">
// StoreContactButton: the seller's contact from the store notice. A picture opens in a small
// dialog to scan; a link opens in a new window. The seller names the button, "联系客服" if not.
import { ref } from 'vue';
import { ExternalLink, MessageCircle } from 'lucide-vue-next';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { STORE_NOTICE_LABEL_DEFAULT, type StoreNoticeContact } from '@/types/storeNotice';
import { isStoreNoticeWebAddress } from '@/utils/storeNoticeHtml';

const props = defineProps<{
    contact: StoreNoticeContact;
}>();

const open = ref(false);
const label = () => props.contact.label.trim() || STORE_NOTICE_LABEL_DEFAULT;
</script>

<template>
    <a
        v-if="contact.mode === 'link'"
        data-testid="store-contact-link"
        :href="isStoreNoticeWebAddress(contact.value) ? contact.value : undefined"
        target="_blank"
        rel="noopener noreferrer"
        class="inline-flex h-8 shrink-0 items-center gap-1.5 rounded-lg border border-border/80 bg-background/70 px-3 text-xs font-medium text-foreground transition-colors hover:border-primary/40 hover:bg-primary/5 hover:text-primary"
    >
        <ExternalLink class="h-3.5 w-3.5 text-muted-foreground" /> {{ label() }}
    </a>
    <template v-else>
        <Button data-testid="store-contact-open" variant="outline" size="sm" class="h-8 shrink-0 rounded-lg border-border/80 bg-background/70 px-3 text-xs font-medium text-foreground hover:border-primary/40 hover:bg-primary/5 hover:text-primary" @click="open = true">
            <MessageCircle class="mr-1.5 h-3.5 w-3.5 text-muted-foreground" /> {{ label() }}
        </Button>
        <Dialog :open="open" @update:open="open = $event">
            <DialogContent data-testid="store-contact-dialog" class="max-w-[360px]">
                <DialogHeader>
                    <DialogTitle class="text-base">{{ label() }}</DialogTitle>
                    <DialogDescription class="text-xs">长按或扫码联系卖家，报上订单号更快</DialogDescription>
                </DialogHeader>
                <!-- Scanners need the picture on a light ground whatever the theme. -->
                <div class="flex justify-center rounded-lg border border-border bg-white p-2">
                    <img data-testid="store-contact-image" :src="contact.value" :alt="label()" class="max-h-[60vh] w-full object-contain" />
                </div>
            </DialogContent>
        </Dialog>
    </template>
</template>
