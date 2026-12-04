<script setup lang="ts">
// WholesaleCreateDialog: opens a wholesale order for an active wholesaler with a
// discount, on a line authorized to him, from rows sold wholesale. The price comes from the row and
// his discount and is fixed on the order; nothing is minted until the offline payment is booked.
import { computed, reactive, ref, watch } from 'vue';
import { Loader2, PackagePlus } from 'lucide-vue-next';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Textarea } from '@/components/ui/textarea';
import api from '@/lib/axios';
import { dialogInputClass, dialogSelectTriggerClass, dialogTextareaClass } from '@/lib/dialogFormStyles';
import { cn } from '@/lib/utils';
import { ORDER_NOTE_MAX } from '@/types/order';
import { formatFen, parseCount } from '@/types/pricing';
import {
    WHOLESALE_CARDS_MAX, wholesaleItemKey, wholesaleItemWords, wholesaleTermsWords, type WholesaleBuyer, type WholesaleCreatePayload, type WholesaleItem,
} from '@/types/wholesale';
import { getErrorMessage } from '@/utils/errors';

const props = defineProps<{
    open: boolean;
    submitting: boolean;
}>();

const emit = defineEmits<{
    'update:open': [value: boolean];
    submit: [payload: WholesaleCreatePayload];
}>();

const form = reactive({ agentId: '', appId: '', item: '', packs: '', note: '' });
const buyers = ref<WholesaleBuyer[]>([]);
const buyersLoading = ref(false);
const buyersError = ref('');
const items = ref<WholesaleItem[]>([]);
const itemsLoading = ref(false);
const itemsError = ref('');

const inputClass = ['app-control-panel h-9 w-full min-w-0 rounded-md font-mono tabular-nums sm:h-8', dialogInputClass];
const selectClass = ['app-control-panel h-9 w-full sm:h-8', dialogSelectTriggerClass];

const buyer = computed(() => buyers.value.find(candidate => candidate.id === form.agentId) ?? null);
const lines = computed(() => buyer.value?.lines ?? []);
const pickedItem = computed(() => items.value.find(item => wholesaleItemKey(item) === form.item) ?? null);
// Read without the cap so a count past it says so, rather than reading as no number.
const packs = computed(() => parseCount(form.packs, Number.MAX_SAFE_INTEGER));
const cards = computed(() => (pickedItem.value && packs.value ? packs.value * pickedItem.value.pack_cards : 0));
const note = computed(() => form.note.trim());
const noteInvalid = computed(() => [...note.value].length > ORDER_NOTE_MAX);
// Why the count cannot be ordered, empty when it can.
const countProblem = computed(() => {
    if (!pickedItem.value || form.packs.trim() === '') return '';
    if (!packs.value) return '份数填正整数';
    if (cards.value > WHOLESALE_CARDS_MAX) return `一张批发单最多 ${WHOLESALE_CARDS_MAX} 张`;
    const minimum = buyer.value?.min_qty ?? null;
    if (minimum && cards.value < minimum) return `不到他的起订量 ${minimum} 张`;
    return '';
});
const canSubmit = computed(() => buyer.value !== null && form.appId !== '' && pickedItem.value !== null && cards.value > 0
    && countProblem.value === '' && !noteInvalid.value && !props.submitting);

let buyersRequest = 0;
async function loadBuyers() {
    const request = ++buyersRequest;
    buyersLoading.value = true;
    buyersError.value = '';
    try {
        const response = await api.get<{ items: WholesaleBuyer[] }>('/agents/wholesale/buyers');
        if (request !== buyersRequest) return;
        buyers.value = response.data.items ?? [];
        if (buyers.value.length === 1) form.agentId = buyers.value[0]!.id;
    } catch (err: unknown) {
        if (request === buyersRequest) buyersError.value = getErrorMessage(err, '游商名单暂时读不到，请稍后再试');
    } finally {
        if (request === buyersRequest) buyersLoading.value = false;
    }
}

let itemsRequest = 0;
async function loadItems() {
    const request = ++itemsRequest;
    items.value = [];
    itemsError.value = '';
    if (!form.agentId || !form.appId) return;
    itemsLoading.value = true;
    try {
        const response = await api.get<{ items: WholesaleItem[] }>('/agents/wholesale/items', { params: { agent_id: form.agentId, app_id: form.appId } });
        if (request === itemsRequest) items.value = response.data.items ?? [];
    } catch (err: unknown) {
        if (request === itemsRequest) itemsError.value = getErrorMessage(err, '价目暂时读不到，请稍后再试');
    } finally {
        if (request === itemsRequest) itemsLoading.value = false;
    }
}

watch(() => props.open, open => {
    if (!open) return;
    Object.assign(form, { agentId: '', appId: '', item: '', packs: '', note: '' });
    buyers.value = [];
    items.value = [];
    void loadBuyers();
}, { immediate: true });

// Another wholesaler has other lines; another line has other rows.
watch(() => form.agentId, () => {
    form.appId = lines.value.length === 1 ? lines.value[0]!.app_id : '';
    form.item = '';
    void loadItems();
});
watch(() => form.appId, () => {
    form.item = '';
    void loadItems();
});

function focusFirst(event: Event) {
    event.preventDefault();
    document.querySelector<HTMLElement>('[data-testid="wholesale-create-agent"]')?.focus();
}

function submit() {
    const item = pickedItem.value;
    if (!canSubmit.value || !item || !packs.value) return;
    emit('submit', {
        agent_id: form.agentId,
        app_id: form.appId,
        item_type: item.item_type,
        item_code: item.item_code,
        edition: item.edition ?? '',
        packs: packs.value,
        note: note.value,
    });
}
</script>

<template>
    <Dialog v-if="open" :open="true" @update:open="value => { if (!submitting) emit('update:open', value); }">
        <DialogContent data-testid="wholesale-create-dialog" :show-close="false" class="max-w-[600px] sm:gap-2 sm:p-6" @open-auto-focus="focusFirst">
            <DialogHeaderRow test-id="wholesale-create" :icon="PackagePlus" title="开批发单" description="线下收款，登记收款后铸卡" />
            <div data-testid="wholesale-create-body" class="space-y-3 sm:border-y sm:border-border/60 sm:py-2">
                <div class="grid gap-3 sm:grid-cols-2">
                    <div class="space-y-1.5">
                        <Label id="wholesale-create-agent-label" class="block text-xs font-medium text-muted-foreground">游商</Label>
                        <Select v-model="form.agentId" :disabled="buyers.length === 0">
                            <SelectTrigger data-testid="wholesale-create-agent" aria-labelledby="wholesale-create-agent-label" :class="selectClass">
                                <SelectValue :placeholder="buyersLoading ? '正在读取名单' : '选择批发型游商'" />
                            </SelectTrigger>
                            <SelectContent>
                                <SelectItem v-for="candidate in buyers" :key="candidate.id" :value="candidate.id">
                                    {{ candidate.name }}<span class="ml-1.5 text-muted-foreground">{{ wholesaleTermsWords(candidate.discount_bps, candidate.min_qty) }}</span>
                                </SelectItem>
                            </SelectContent>
                        </Select>
                        <p v-if="buyersError" data-testid="wholesale-create-agents-error" class="truncate text-[11px] text-destructive">{{ buyersError }}</p>
                        <p v-else-if="!buyersLoading && buyers.length === 0" data-testid="wholesale-create-agents-none" class="truncate text-[11px] text-muted-foreground">
                            <span class="max-sm:hidden">还没有能批发的游商，先在游商管理里设批发型与折扣</span>
                            <span class="sm:hidden">先在游商管理里设批发型与折扣</span>
                        </p>
                    </div>
                    <div class="space-y-1.5">
                        <Label id="wholesale-create-app-label" class="block text-xs font-medium text-muted-foreground">软件线</Label>
                        <Select v-model="form.appId" :disabled="lines.length === 0">
                            <SelectTrigger data-testid="wholesale-create-app" aria-labelledby="wholesale-create-app-label" :class="selectClass">
                                <SelectValue placeholder="选择软件线" />
                            </SelectTrigger>
                            <SelectContent>
                                <SelectItem v-for="line in lines" :key="line.app_id" :value="line.app_id">{{ line.name }}</SelectItem>
                            </SelectContent>
                        </Select>
                        <p v-if="buyer && lines.length === 0" data-testid="wholesale-create-lines-none" class="truncate text-[11px] text-muted-foreground">先在游商管理里给他授权软件线</p>
                    </div>
                </div>

                <div class="space-y-1.5">
                    <Label id="wholesale-create-item-label" class="block text-xs font-medium text-muted-foreground">商品</Label>
                    <Select v-model="form.item" :disabled="items.length === 0">
                        <SelectTrigger data-testid="wholesale-create-item" aria-labelledby="wholesale-create-item-label" :class="selectClass">
                            <SelectValue :placeholder="itemsLoading ? '正在读取价目' : '选择批发的商品'" />
                        </SelectTrigger>
                        <SelectContent>
                            <SelectItem v-for="item in items" :key="wholesaleItemKey(item)" :value="wholesaleItemKey(item)">{{ wholesaleItemWords(item) }}</SelectItem>
                        </SelectContent>
                    </Select>
                    <p v-if="itemsError" data-testid="wholesale-create-items-error" class="truncate text-[11px] text-destructive">{{ itemsError }}</p>
                    <p v-else-if="!itemsLoading && form.appId && items.length === 0" data-testid="wholesale-create-items-none" class="truncate text-[11px] text-muted-foreground">
                        <span class="max-sm:hidden">这条线还没有勾批发的价目，先到商品定价勾上</span>
                        <span class="sm:hidden">这条线还没有批发价目</span>
                    </p>
                </div>

                <div class="space-y-1.5">
                    <Label for="wholesale-create-packs" class="block text-xs font-medium text-muted-foreground">{{ pickedItem && pickedItem.pack_cards > 1 ? `份数（一份 ${pickedItem.pack_cards} 张）` : '张数' }}</Label>
                    <Input id="wholesale-create-packs" v-model="form.packs" data-testid="wholesale-create-packs" inputmode="numeric" autocomplete="off" :class="inputClass" />
                    <p
                        v-if="pickedItem && packs"
                        data-testid="wholesale-create-total"
                        :class="['font-mono text-[11px] tabular-nums', countProblem ? 'text-warning' : 'text-muted-foreground']"
                    >
                        {{ countProblem || `共 ${cards} 张 · ${formatFen(pickedItem.unit_minor * packs)}` }}
                    </p>
                    <p v-else-if="countProblem" data-testid="wholesale-create-total" class="text-[11px] text-warning">{{ countProblem }}</p>
                </div>

                <div class="space-y-1.5">
                    <div class="flex items-center justify-between">
                        <Label for="wholesale-create-note" class="text-xs font-medium text-muted-foreground">备注</Label>
                        <span :class="['font-mono text-[11px] tabular-nums', noteInvalid ? 'text-destructive' : 'text-muted-foreground']">{{ [...note].length }} / {{ ORDER_NOTE_MAX }}</span>
                    </div>
                    <Textarea
                        id="wholesale-create-note"
                        v-model="form.note"
                        data-testid="wholesale-create-note"
                        rows="2"
                        placeholder="选填，只给后台看"
                        :class="cn('app-control-panel', dialogTextareaClass, 'min-h-[60px] resize-none text-sm')"
                    />
                </div>
            </div>
            <DialogFooter data-testid="wholesale-create-footer">
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="emit('update:open', false)">取消</Button>
                <Button data-testid="wholesale-create-submit" class="sm:h-8 sm:px-3 sm:py-0" :disabled="!canSubmit" @click="submit">
                    <Loader2 v-if="submitting" class="w-4 h-4 mr-2 animate-spin" />
                    开单
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
