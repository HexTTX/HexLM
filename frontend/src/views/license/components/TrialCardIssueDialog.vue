<script setup lang="ts">
// TrialCardIssueDialog: issues one batch of free trial cards and shows their numbers this once.
import { computed, nextTick, reactive, ref, watch } from 'vue';
import { useClipboard } from '@vueuse/core';
import { AlertTriangle, Check, Copy, Download, KeyRound, Loader2, RefreshCw, TicketPlus } from 'lucide-vue-next';
import { Button } from '@/components/ui/button';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import HoverTooltip from '@/components/HoverTooltip.vue';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import { TIME_TIER_LABELS } from '@/types/endUser';
import {
    TRIAL_CUSTOM_TIME_TIER,
    TRIAL_TIME_TIERS,
    cardBatchGrantText,
    type CardBatch,
    type TrialCardAllowance,
} from '@/types/cardBatch';
import { getErrorMessage } from '@/utils/errors';

const MAX_CARDS = 1000;
const MAX_REMARK = 255;

const props = withDefaults(defineProps<{
    open: boolean;
    appId: string | null;
    // Base path of the card API: the owner's by default, the agent portal's there.
    apiBase?: string;
}>(), {
    apiBase: '/license/cards',
});

const emit = defineEmits<{
    'update:open': [value: boolean];
    issued: [batch: CardBatch];
}>();

const toast = useToast();
const { copy } = useClipboard();

const allowance = ref<TrialCardAllowance | null>(null);
const loadingAllowance = ref(false);
const allowanceFailed = ref(false);
const submitting = ref(false);
const fieldsRef = ref<HTMLElement | null>(null);
const result = ref<{ batch: CardBatch; codes: string[] } | null>(null);
const form = reactive({ tier: 'Days', minutes: '60', coins: '100', count: '1', remark: '' });
const inputClass = ['h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass];

const isCoin = computed(() => allowance.value?.grant_kind === 'coin');
const maxCount = computed(() => Math.min(MAX_CARDS, allowance.value?.remaining ?? 0));
// At the cap nothing can be issued, so the form locks instead of leaving the admin to work out why.
const capped = computed(() => allowance.value !== null && allowance.value.remaining < 1);

watch(() => props.open, open => {
    if (!open) return;
    Object.assign(form, { tier: 'Days', minutes: '60', coins: '100', count: '1', remark: '' });
    void loadAllowance();
}, { immediate: true });

// A failed read is shown in the dialog with a retry, not as a separate toast.
async function loadAllowance() {
    if (!props.appId) return;
    loadingAllowance.value = true;
    allowanceFailed.value = false;
    allowance.value = null;
    let loaded = false;
    try {
        const response = await api.get(`${props.apiBase}/allowance`, { params: { app_id: props.appId } });
        allowance.value = response.data;
        loaded = true;
    } catch {
        allowanceFailed.value = true;
    } finally {
        loadingAllowance.value = false;
    }
    if (loaded) await focusFirstField();
}

// The fields render only once the allowance is known, so the dialog's first focus lands on a footer
// button; hand it to the first field as soon as the fields appear.
async function focusFirstField() {
    await nextTick();
    if (!props.open || capped.value) return;
    fieldsRef.value?.querySelector<HTMLElement>('button:not([disabled]), input:not([disabled]), textarea:not([disabled])')?.focus();
}

function positiveInteger(text: string): number | null {
    const value = Number(text.trim());
    return Number.isInteger(value) && value > 0 ? value : null;
}

// Builds the item code the server reads, or returns the reason it cannot.
function itemCode(): { code: string } | { error: string } {
    if (isCoin.value) {
        const coins = positiveInteger(form.coins);
        return coins ? { code: `Coin-Cstm:${coins}` } : { error: '币数要是正整数' };
    }
    if (form.tier !== TRIAL_CUSTOM_TIME_TIER) return { code: form.tier };
    const minutes = positiveInteger(form.minutes);
    return minutes ? { code: `${TRIAL_CUSTOM_TIME_TIER}:${minutes}` } : { error: '分钟数要是正整数' };
}

async function submit() {
    if (!props.appId || !allowance.value || capped.value || submitting.value) return;
    const grant = itemCode();
    if ('error' in grant) {
        toast.warning(grant.error);
        return;
    }
    const count = positiveInteger(form.count);
    if (!count || count > maxCount.value) {
        toast.warning(maxCount.value > 0 ? `张数要在 1 到 ${maxCount.value} 之间` : '免费名额已到上限');
        return;
    }
    const remark = form.remark.trim();
    if (!remark) {
        toast.warning('请填写用途备注');
        return;
    }
    submitting.value = true;
    try {
        const response = await api.post(`${props.apiBase}/trial`, { app_id: props.appId, item_code: grant.code, count, remark });
        result.value = { batch: response.data.batch, codes: response.data.codes || [] };
        emit('update:open', false);
        emit('issued', response.data.batch);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '发放试用卡失败'));
    } finally {
        submitting.value = false;
    }
}

function copyAll() {
    copy((result.value?.codes || []).join('\n'));
    toast.success('已复制全部卡号');
}

function downloadCodes() {
    const current = result.value;
    if (!current) return;
    const blob = new Blob([current.codes.join('\r\n') + '\r\n'], { type: 'text/plain;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = `hexlm-trial-${current.batch.order_no}.txt`;
    document.body.appendChild(link);
    link.click();
    link.remove();
    URL.revokeObjectURL(url);
}
</script>

<template>
    <Dialog v-if="open" :open="true" @update:open="value => { if (!submitting) emit('update:open', value); }">
        <DialogContent data-testid="trial-card-issue-dialog" :show-close="false" class="max-w-[560px] sm:gap-2 sm:p-6">
            <DialogHeaderRow test-id="trial-card-issue" :icon="TicketPlus" title="发试用卡" description="送老用户时长也在这发，备注写明原因" />

            <div data-testid="trial-card-issue-body" class="sm:border-y sm:border-border/60 sm:py-2">
                <div v-if="loadingAllowance" class="flex h-32 items-center justify-center text-sm text-muted-foreground">
                    <Loader2 class="w-4 h-4 mr-2 animate-spin" />
                    正在读取额度
                </div>
                <div v-else-if="allowanceFailed || !allowance" data-testid="trial-card-allowance-failed" class="flex h-32 flex-col items-center justify-center gap-3 text-sm text-muted-foreground">
                    试用卡额度暂时读不到
                    <Button data-testid="trial-card-allowance-retry" variant="outline" size="sm" @click="loadAllowance">
                        <RefreshCw class="w-3.5 h-3.5 mr-1.5" /> 重新读取
                    </Button>
                </div>

                <div v-else ref="fieldsRef" class="space-y-3">
                    <p data-testid="trial-card-allowance" class="rounded-md border border-border/60 bg-muted/20 px-3 py-2 text-xs text-muted-foreground">
                        <span class="sm:hidden">
                            在外 <span class="font-semibold text-foreground">{{ allowance.live }}/{{ allowance.cap }}</span>，还能发
                            <span class="font-semibold text-foreground">{{ allowance.remaining }}</span> 张，{{ allowance.redeem_ttl_days }} 天内兑换
                        </span>
                        <span class="hidden sm:inline">
                            <HoverTooltip :content="`试用卡 ${allowance.cards} · 注册福利 ${allowance.gifts}`">
                                <span data-testid="trial-card-allowance-live">免费在外 <span class="font-semibold text-foreground">{{ allowance.live }} / {{ allowance.cap }}</span></span>
                            </HoverTooltip>，还能发
                            <span class="font-semibold text-foreground">{{ allowance.remaining }}</span> 张；兑换期限 {{ allowance.redeem_ttl_days }} 天，过期作废。
                        </span>
                    </p>
                    <p v-if="capped" data-testid="trial-card-capped" class="flex items-start gap-2 rounded-md border border-warning/40 bg-warning/10 px-3 py-2 text-xs font-medium text-warning">
                        <AlertTriangle class="mt-0.5 h-3.5 w-3.5 shrink-0" />
                        <span class="hidden sm:inline">免费名额已到上限，等已发的卡兑换或过期、注册福利用完后再发。</span>
                        <span class="sm:hidden">免费名额已满，等卡兑换或福利用完</span>
                    </p>

                    <div class="grid gap-3 sm:grid-cols-2">
                        <div v-if="!isCoin" class="space-y-1.5">
                            <Label id="trial-card-tier-label" class="block text-xs font-bold opacity-70">每张给</Label>
                            <Select v-model="form.tier" :disabled="capped">
                                <SelectTrigger data-testid="trial-card-tier" :class="[...inputClass, 'sm:py-0']" aria-labelledby="trial-card-tier-label">
                                    <SelectValue />
                                </SelectTrigger>
                                <SelectContent>
                                    <SelectItem v-for="tier in TRIAL_TIME_TIERS" :key="tier" :value="tier">{{ TIME_TIER_LABELS[tier] }}</SelectItem>
                                    <SelectItem :value="TRIAL_CUSTOM_TIME_TIER">自定分钟</SelectItem>
                                </SelectContent>
                            </Select>
                        </div>
                        <div v-if="!isCoin && form.tier === TRIAL_CUSTOM_TIME_TIER" class="space-y-1.5">
                            <Label for="trial-card-minutes" class="block text-xs font-bold opacity-70">分钟数</Label>
                            <Input id="trial-card-minutes" v-model="form.minutes" data-testid="trial-card-minutes" inputmode="numeric" :disabled="capped" :class="inputClass" />
                        </div>
                        <div v-if="isCoin" class="space-y-1.5">
                            <Label for="trial-card-coins" class="block text-xs font-bold opacity-70">每张给币</Label>
                            <Input id="trial-card-coins" v-model="form.coins" data-testid="trial-card-coins" inputmode="numeric" :disabled="capped" :class="inputClass" />
                        </div>
                        <div class="space-y-1.5">
                            <Label for="trial-card-count" class="block text-xs font-bold opacity-70">张数</Label>
                            <Input id="trial-card-count" v-model="form.count" data-testid="trial-card-count" inputmode="numeric" :placeholder="capped ? '' : `1 到 ${maxCount}`" :disabled="capped" :class="inputClass" />
                        </div>
                    </div>

                    <div class="space-y-1.5">
                        <div class="flex items-center justify-between gap-2">
                            <Label for="trial-card-remark" class="block text-xs font-bold opacity-70">用途备注</Label>
                            <span class="text-[10px] text-muted-foreground">{{ form.remark.trim().length }} / {{ MAX_REMARK }}</span>
                        </div>
                        <Input
                            id="trial-card-remark"
                            v-model="form.remark"
                            data-testid="trial-card-remark"
                            :maxlength="MAX_REMARK"
                            :disabled="capped"
                            placeholder="比如：补偿某某停服两天、活动赠送"
                            :class="inputClass"
                        />
                    </div>
                </div>
            </div>

            <DialogFooter>
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="emit('update:open', false)">取消</Button>
                <Button data-testid="trial-card-submit" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting || !allowance || capped" @click="submit">
                    <Loader2 v-if="submitting" class="w-4 h-4 mr-2 animate-spin" />
                    发放
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>

    <Dialog v-else-if="result" :open="true" @update:open="value => { if (!value) result = null; }">
        <DialogContent data-testid="trial-card-result" :dismissible="false" class="max-w-[560px] sm:p-6">
            <DialogHeader class="sm:border-b sm:pb-4">
                <DialogTitle class="flex items-center text-success">
                    <Check class="w-5 h-5 mr-2" />
                    已发出 {{ result.codes.length }} 张试用卡
                </DialogTitle>
                <DialogDescription>订单 {{ result.batch.order_no }} · 每张 {{ cardBatchGrantText(result.batch) }}</DialogDescription>
            </DialogHeader>
            <div class="space-y-2 rounded-lg border border-warning/40 bg-warning/10 p-4">
                <div class="flex items-center text-xs font-bold text-warning">
                    <KeyRound class="w-3.5 h-3.5 mr-1.5" />
                    卡号只显示这一次，关掉之后后台再也看不到
                </div>
                <ol data-testid="trial-card-codes" class="max-h-56 space-y-1 overflow-y-auto font-mono text-sm text-foreground">
                    <li v-for="code in result.codes" :key="code" class="select-all">{{ code }}</li>
                </ol>
            </div>
            <DialogFooter class="gap-2 sm:border-t sm:pt-4">
                <Button variant="outline" data-testid="trial-card-download" @click="downloadCodes">
                    <Download class="w-4 h-4 mr-1.5" /> 下载 TXT
                </Button>
                <Button variant="outline" data-testid="trial-card-copy" @click="copyAll">
                    <Copy class="w-4 h-4 mr-1.5" /> 复制全部
                </Button>
                <Button @click="result = null">我已保存，关闭</Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
