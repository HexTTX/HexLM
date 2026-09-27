<script setup lang="ts">
// CardLookupDialog: finds a card by the number someone reports, shows where it stands and can
// revoke it. The number is sent in the request body, never in the address.
import { computed, ref, watch } from 'vue';
import { Ban, Layers, Loader2, ScanSearch } from 'lucide-vue-next';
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
import { getErrorMessage } from '@/utils/errors';
import { formatDateTime } from '@/utils/formatters';
import CardBatchSourceBadge from './CardBatchSourceBadge.vue';

const props = defineProps<{
    open: boolean;
    appId: string | null;
}>();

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
const searching = ref(false);
const confirming = ref(false);
const revoking = ref(false);

const stateClasses: Record<CardState, string> = {
    unused: 'bg-primary/10 text-primary',
    redeemed: 'bg-success/10 text-success',
    expired: 'bg-muted text-muted-foreground',
    revoked: 'bg-destructive/10 text-destructive',
};

const canRevoke = computed(() => lookup.value && lookup.value.card.state !== 'revoked');
const busy = computed(() => searching.value || revoking.value);

watch(() => props.open, open => {
    if (!open) return;
    code.value = '';
    searchedCode.value = '';
    lookup.value = null;
    notFound.value = false;
    confirming.value = false;
});

async function search(target = code.value.trim()) {
    if (!target || !props.appId || busy.value) return;
    searching.value = true;
    confirming.value = false;
    notFound.value = false;
    try {
        const response = await api.post('/license/cards/lookup', { app_id: props.appId, code: target });
        lookup.value = response.data;
        searchedCode.value = target;
    } catch (err: unknown) {
        lookup.value = null;
        if ((err as { response?: { status?: number } }).response?.status === 404) {
            notFound.value = true;
        } else {
            toast.error(getErrorMessage(err, '查卡失败，请稍后再试'));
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

            <p v-if="notFound" data-testid="card-lookup-not-found" class="rounded-md border border-border/60 bg-muted/20 px-3 py-2 text-sm text-muted-foreground">
                这条软件线上没有这张卡，请核对卡号。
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
                    {{ lookup.card.state === 'redeemed' ? '这张卡已兑换，吊销会扣回它给的时长或币，最多扣到零。' : '吊销后这张卡当场作废，再拿去兑换会被拒绝。' }}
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
