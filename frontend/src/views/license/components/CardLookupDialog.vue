<script setup lang="ts">
// CardLookupDialog: finds a card by the number someone reports, shows where it stands and, where the
// portal allows it, can revoke it. The number is sent in the request body, never in the address.
import { computed, ref, watch } from 'vue';
import { Ban, Layers, Loader2, RefreshCw, ScanSearch } from 'lucide-vue-next';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { cn } from '@/lib/utils';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import { endUserDisplayName } from '@/types/endUser';
import { CARD_STATE_LABELS, cardBatchGrantText, cardRevokeSummary, type CardLookup, type CardState } from '@/types/cardBatch';
import { getErrorMessage, getErrorStatus } from '@/utils/errors';
import { formatDateTime } from '@/utils/formatters';
import CardBatchSourceBadge from './CardBatchSourceBadge.vue';
import { OWNER_CARD_BATCH_PORTAL, type CardBatchPortal } from './cardBatchPortal';

const props = withDefaults(defineProps<{
    open: boolean;
    appId: string | null;
    portal?: CardBatchPortal;
}>(), {
    portal: () => OWNER_CARD_BATCH_PORTAL,
});

const emit = defineEmits<{
    'update:open': [value: boolean];
    'open-batch': [batchId: string];
    'open-user': [userId: string];
    changed: [];
}>();

const toast = useToast();

const code = ref('');
const searchedCode = ref('');
const lookup = ref<CardLookup | null>(null);
const notFound = ref(false);
const lookupFailed = ref(false);
const searching = ref(false);
const confirming = ref(false);
const revoking = ref(false);

const stateClasses: Record<CardState, string> = {
    unused: 'bg-primary/10 text-primary',
    redeemed: 'bg-success/10 text-success',
    expired: 'bg-muted text-muted-foreground',
    revoked: 'bg-destructive/10 text-destructive',
};

// Only a card still out there or already redeemed can be revoked; an expired unredeemed card is void.
const canRevoke = computed(() => props.portal.revoke && lookup.value !== null && (lookup.value.card.state === 'unused' || lookup.value.card.state === 'redeemed'));
const busy = computed(() => searching.value || revoking.value);

watch(() => props.open, open => {
    if (!open) return;
    code.value = '';
    searchedCode.value = '';
    clearResult();
});

// A result belongs to the number it was found by; editing the number drops it, so a revocation can
// never act on a card other than the one in the box.
watch(code, value => {
    if (value.trim() !== searchedCode.value) clearResult();
});

function clearResult() {
    lookup.value = null;
    notFound.value = false;
    lookupFailed.value = false;
    confirming.value = false;
}

async function search(target = code.value.trim()) {
    if (!target || !props.appId || busy.value) return;
    searching.value = true;
    clearResult();
    searchedCode.value = target;
    try {
        const response = await api.post(`${props.portal.apiBase}/lookup`, { app_id: props.appId, code: target });
        lookup.value = response.data;
    } catch (err: unknown) {
        if (getErrorStatus(err) === 404) {
            notFound.value = true;
        } else {
            lookupFailed.value = true;
        }
    } finally {
        searching.value = false;
    }
}

async function revoke() {
    if (!lookup.value || !props.appId || revoking.value) return;
    revoking.value = true;
    try {
        const response = await api.post('/license/cards/revoke-code', { app_id: props.appId, code: searchedCode.value });
        toast.success(cardRevokeSummary(response.data));
        emit('changed');
        revoking.value = false;
        await search(searchedCode.value);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '吊销失败，请稍后再试'));
    } finally {
        revoking.value = false;
        confirming.value = false;
    }
}
</script>

<template>
    <Dialog v-if="open" :open="true" @update:open="value => { if (!busy) emit('update:open', value); }">
        <DialogContent data-testid="card-lookup-dialog" class="max-w-[560px] sm:p-6">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle class="flex items-center">
                    <ScanSearch class="w-5 h-5 mr-2 text-primary" />
                    按卡号查
                </DialogTitle>
                <DialogDescription class="hidden sm:block">输入完整卡号，大小写与连字符都可以不管。后台只存卡号的哈希，只能按完整卡号查。</DialogDescription>
            </DialogHeader>

            <form class="flex items-end gap-2" @submit.prevent="search()">
                <div class="min-w-0 flex-1 space-y-1.5">
                    <Label for="card-lookup-code" class="block text-xs font-bold opacity-70">卡号</Label>
                    <Input
                        id="card-lookup-code"
                        v-model="code"
                        data-testid="card-lookup-code"
                        autocomplete="off"
                        placeholder="XXXXX-XXXXX-XXXXX-XXXXX"
                        :class="['h-9 w-full min-w-0 rounded-md font-mono', dialogInputClass]"
                    />
                </div>
                <Button type="submit" data-testid="card-lookup-submit" class="h-9" :disabled="busy || !code.trim()">
                    <Loader2 v-if="searching" class="w-4 h-4 mr-1.5 animate-spin" />
                    查询
                </Button>
            </form>

            <div v-if="lookupFailed" data-testid="card-lookup-failed" class="flex items-center justify-between gap-3 rounded-md border border-border/60 bg-muted/20 px-3 py-2 text-sm text-muted-foreground">
                查卡暂时不可用
                <Button data-testid="card-lookup-retry" variant="outline" size="sm" class="h-8 shrink-0" :disabled="busy" @click="search(searchedCode)">
                    <RefreshCw class="w-3.5 h-3.5 mr-1.5" /> 重新查询
                </Button>
            </div>

            <p v-if="notFound" data-testid="card-lookup-not-found" class="rounded-md border border-border/60 bg-muted/20 px-3 py-2 text-sm text-muted-foreground">
                {{ portal.lookupNotFound }}
            </p>

            <div v-if="lookup" data-testid="card-lookup-result" class="space-y-3 rounded-lg border border-border/60 p-3 text-sm">
                <div class="flex min-w-0 flex-wrap items-center gap-2">
                    <Badge data-testid="card-lookup-state" :class="cn('h-5 border-transparent text-[10px] shadow-none', stateClasses[lookup.card.state])">
                        {{ CARD_STATE_LABELS[lookup.card.state] }}
                    </Badge>
                    <CardBatchSourceBadge :source="lookup.batch.source" />
                    <span class="truncate font-medium text-foreground">订单 {{ lookup.batch.order_no }} 的第 {{ lookup.card.index }} 张</span>
                </div>
                <dl class="grid grid-cols-[72px_minmax(0,1fr)] gap-x-3 gap-y-1.5 text-xs">
                    <dt class="text-muted-foreground">内容</dt>
                    <dd class="text-foreground">{{ cardBatchGrantText(lookup.batch) }}</dd>
                    <dt class="text-muted-foreground">兑换期限</dt>
                    <dd class="text-foreground">{{ formatDateTime(lookup.card.expires_at) }}</dd>
                    <template v-if="lookup.card.redeemed_at">
                        <dt class="text-muted-foreground">兑换人</dt>
                        <dd class="min-w-0">
                            <button
                                v-if="lookup.card.redeemed_by"
                                type="button"
                                data-testid="card-lookup-redeemer"
                                class="truncate text-primary hover:underline"
                                @click="emit('open-user', lookup.card.redeemed_by.id)"
                            >
                                {{ endUserDisplayName(lookup.card.redeemed_by) }}
                            </button>
                            <span v-else class="text-muted-foreground">已注销</span>
                            <span class="ml-1 text-muted-foreground">{{ formatDateTime(lookup.card.redeemed_at) }}</span>
                        </dd>
                    </template>
                    <template v-if="lookup.card.revoked_at">
                        <dt class="text-muted-foreground">吊销时间</dt>
                        <dd class="text-foreground">{{ formatDateTime(lookup.card.revoked_at) }}</dd>
                    </template>
                </dl>
                <p v-if="confirming" data-testid="card-lookup-revoke-notice" class="rounded-md bg-destructive/10 px-3 py-2 text-xs text-destructive">
                    <span class="sm:hidden">{{ lookup.card.state === 'redeemed' ? '已兑换：吊销会扣回时长或币，扣到零为止。' : '吊销后当场作废，不能再兑换。' }}</span>
                    <span class="hidden sm:inline">{{ lookup.card.state === 'redeemed' ? '这张卡已兑换，吊销会扣回它给的时长或币，最多扣到零。' : '吊销后这张卡当场作废，再拿去兑换会被拒绝。' }}</span>
                </p>
            </div>

            <DialogFooter v-if="lookup" class="gap-2 sm:border-t sm:pt-4">
                <Button variant="outline" data-testid="card-lookup-open-batch" :disabled="busy" @click="emit('open-batch', lookup.batch.id)">
                    <Layers class="w-4 h-4 mr-1.5" /> 查看批次
                </Button>
                <template v-if="canRevoke">
                    <Button v-if="!confirming" variant="destructive" data-testid="card-lookup-revoke" :disabled="busy" @click="confirming = true">
                        <Ban class="w-4 h-4 mr-1.5" /> 吊销这张卡
                    </Button>
                    <template v-else>
                        <Button variant="outline" :disabled="busy" @click="confirming = false">取消</Button>
                        <Button variant="destructive" data-testid="card-lookup-revoke-confirm" :disabled="busy" @click="revoke">
                            <Loader2 v-if="revoking" class="w-4 h-4 mr-1.5 animate-spin" />
                            确认吊销
                        </Button>
                    </template>
                </template>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
