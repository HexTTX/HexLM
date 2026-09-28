<script setup lang="ts">
// CardRevokeActions: the confirm dialogs behind revoking a whole batch or a single card.
import { computed, ref } from 'vue';
import { Ban } from 'lucide-vue-next';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import { cardRevokeSummary, type CardBatch, type CardBatchCard, type CardRevokeResult } from '@/types/cardBatch';
import { getErrorMessage } from '@/utils/errors';

const RECLAIM_NOTICE = '没兑换的当场作废，再拿去兑换会被拒绝；已兑换的扣回这张卡给的时长或币，最多扣到零。';

// Each notice has a phone wording that fits one or two short lines and keeps what gets taken back.
const cardNotice = computed(() => cardTarget.value?.card.state === 'redeemed'
    ? { full: '这张卡已兑换，吊销会扣回它给的时长或币，最多扣到零。', short: '已兑换：吊销会扣回时长或币，扣到零为止。' }
    : { full: '这张卡还没兑换，吊销后当场作废，再拿去兑换会被拒绝。', short: '吊销后当场作废，不能再兑换。' });

const emit = defineEmits<{
    revoked: [result: CardRevokeResult];
}>();

const toast = useToast();

const batchTarget = ref<CardBatch | null>(null);
const cardTarget = ref<{ batch: CardBatch; card: CardBatchCard } | null>(null);
const confirmText = ref('');
const processing = ref(false);

const batchBlocked = computed(() => !batchTarget.value || confirmText.value.trim() !== batchTarget.value.order_no);
const batchPath = (batch: CardBatch) => `/license/cards/${encodeURIComponent(batch.id)}`;

function revokeBatch(batch: CardBatch) {
    if (processing.value) return;
    confirmText.value = '';
    batchTarget.value = batch;
}

function revokeCard(batch: CardBatch, card: CardBatchCard) {
    if (processing.value) return;
    cardTarget.value = { batch, card };
}

// Drops an open confirm when the view it came from goes away, such as the batch dialog closing on
// browser back. A request in flight finishes on its own.
function dismiss() {
    if (processing.value) return;
    batchTarget.value = null;
    cardTarget.value = null;
    confirmText.value = '';
}

defineExpose({ revokeBatch, revokeCard, dismiss });

async function submit(request: () => Promise<{ data: CardRevokeResult }>, close: () => void) {
    processing.value = true;
    try {
        const response = await request();
        toast.success(cardRevokeSummary(response.data));
        close();
        emit('revoked', response.data);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '吊销失败，请稍后再试'));
    } finally {
        processing.value = false;
    }
}

function confirmBatch() {
    const batch = batchTarget.value;
    if (!batch || batchBlocked.value || processing.value) return;
    void submit(
        () => api.post(`${batchPath(batch)}/revoke`, { confirm: batch.order_no }),
        () => { batchTarget.value = null; },
    );
}

function confirmCard() {
    const target = cardTarget.value;
    if (!target || processing.value) return;
    void submit(
        () => api.post(`${batchPath(target.batch)}/cards/${encodeURIComponent(target.card.id)}/revoke`),
        () => { cardTarget.value = null; },
    );
}
</script>

<template>
    <ActionConfirmDialog
        v-if="batchTarget"
        :open="true"
        title="吊销整批"
        :description="`订单 ${batchTarget.order_no}`"
        :notice="`这一批还没吊销的 ${batchTarget.counts.total - batchTarget.counts.revoked} 张全部吊销。${RECLAIM_NOTICE}`"
        :notice-short="`剩下 ${batchTarget.counts.total - batchTarget.counts.revoked} 张全部吊销：未兑作废，已兑扣回时长或币。`"
        confirm-text="吊销整批"
        confirm-variant="destructive"
        :icon="Ban"
        icon-class="text-destructive"
        :is-processing="processing"
        :confirm-disabled="batchBlocked"
        data-test-id="card-batch-revoke"
        @update:open="open => { if (!open && !processing) batchTarget = null; }"
        @confirm="confirmBatch"
    >
        <template #body>
            <div class="space-y-1.5">
                <Label for="card-batch-revoke-confirm" class="block text-xs font-bold opacity-70">输入订单号确认吊销</Label>
                <p class="select-all break-all font-mono text-xs text-muted-foreground">{{ batchTarget.order_no }}</p>
                <Input
                    id="card-batch-revoke-confirm"
                    v-model="confirmText"
                    data-testid="card-batch-revoke-confirm"
                    autocomplete="off"
                    :class="['h-9 w-full min-w-0 rounded-md font-mono', dialogInputClass]"
                />
            </div>
        </template>
    </ActionConfirmDialog>

    <ActionConfirmDialog
        v-if="cardTarget"
        :open="true"
        title="吊销这张卡"
        :description="`订单 ${cardTarget.batch.order_no} 的第 ${cardTarget.card.index} 张`"
        :notice="cardNotice.full"
        :notice-short="cardNotice.short"
        confirm-text="吊销"
        confirm-variant="destructive"
        :icon="Ban"
        icon-class="text-destructive"
        :is-processing="processing"
        data-test-id="card-revoke"
        @update:open="open => { if (!open && !processing) cardTarget = null; }"
        @confirm="confirmCard"
    />
</template>
