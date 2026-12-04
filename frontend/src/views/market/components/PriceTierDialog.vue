<script setup lang="ts">
// PriceTierDialog: the features each TIME tier of a time line bundles. They follow the
// subscription: a tier's features count only while its time runs and the user is not frozen.
// Saving writes all seven tiers at once; a tier left empty bundles nothing.
import { computed, nextTick, reactive, ref, watch } from 'vue';
import { Layers, Loader2, Plus, RefreshCw, X } from 'lucide-vue-next';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import { TIER_FEATURES_MAX, TIME_TIERS, TIME_TIER_NAMES, featCodeValid, type TierFeaturesResponse } from '@/types/pricing';
import { getErrorMessage } from '@/utils/errors';

const props = defineProps<{
    open: boolean;
    appId: string | null;
}>();

const emit = defineEmits<{
    'update:open': [value: boolean];
    saved: [];
}>();

const toast = useToast();
const loading = ref(false);
const failed = ref(false);
const saving = ref(false);
const tiers = reactive<Record<string, string[]>>({});
const drafts = reactive<Record<string, string>>({});
const errors = reactive<Record<string, string>>({});
const lineCodes = ref<string[]>([]);
const maxPerTier = ref(TIER_FEATURES_MAX);
// The tier whose input was focused last; its row offers the line's other codes.
const activeTier = ref('');

const ready = computed(() => !loading.value && !failed.value);
const suggestions = computed(() => {
    const chosen = new Set(tiers[activeTier.value] ?? []);
    return lineCodes.value.filter(code => !chosen.has(code));
});

function reset() {
    for (const tier of TIME_TIERS) {
        tiers[tier] = [];
        drafts[tier] = '';
        errors[tier] = '';
    }
    activeTier.value = '';
}

watch(() => props.open, open => {
    if (!open) return;
    reset();
    void load();
}, { immediate: true });

// A failed read is shown in the dialog with a retry, not as a separate toast.
async function load() {
    if (!props.appId) return;
    loading.value = true;
    failed.value = false;
    let loaded = false;
    try {
        const response = await api.get('/market/tier-features', { params: { app_id: props.appId } });
        const data = response.data as Partial<TierFeaturesResponse>;
        for (const tier of TIME_TIERS) tiers[tier] = [...(data.tiers?.[tier] ?? [])];
        lineCodes.value = [...(data.feat_codes ?? [])];
        maxPerTier.value = data.max_codes_per_tier || TIER_FEATURES_MAX;
        loaded = true;
    } catch {
        failed.value = true;
    } finally {
        loading.value = false;
    }
    if (loaded) await focusFirstField();
}

// The rows render only once the tiers are read, so the first focus lands on a footer button;
// hand it to the first tier's input as soon as the rows appear.
async function focusFirstField() {
    await nextTick();
    if (!props.open) return;
    document.getElementById(`tier-features-input-${TIME_TIERS[0]}`)?.focus();
}

function preventFooterFocus(event: Event) {
    if (!ready.value) return;
    event.preventDefault();
    void focusFirstField();
}

function addCode(tier: string, raw: string) {
    const code = raw.trim();
    if (!code) return;
    const list = tiers[tier] ?? [];
    if (!featCodeValid(code)) {
        errors[tier] = '小写字母开头，最多 32 位';
        return;
    }
    errors[tier] = '';
    drafts[tier] = '';
    if (list.includes(code)) return;
    if (list.length >= maxPerTier.value) {
        errors[tier] = `每档最多 ${maxPerTier.value} 个`;
        return;
    }
    tiers[tier] = [...list, code];
}

function pickCode(code: string) {
    const tier = activeTier.value;
    if (!tier) return;
    addCode(tier, code);
    document.getElementById(`tier-features-input-${tier}`)?.focus();
}

function removeCode(tier: string, code: string) {
    tiers[tier] = (tiers[tier] ?? []).filter(item => item !== code);
    errors[tier] = '';
}

async function save() {
    if (!props.appId || !ready.value || saving.value) return;
    saving.value = true;
    try {
        await api.put('/market/tier-features', {
            app_id: props.appId,
            tiers: Object.fromEntries(TIME_TIERS.map(tier => [tier, [...(tiers[tier] ?? [])]])),
        });
        toast.success('已保存档位功能');
        emit('saved');
        emit('update:open', false);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '保存失败，请稍后重试'));
    } finally {
        saving.value = false;
    }
}
</script>

<template>
    <Dialog v-if="open" :open="true" @update:open="value => { if (!saving) emit('update:open', value); }">
        <DialogContent data-testid="price-tier-dialog" :show-close="false" class="max-w-[640px] sm:gap-2 sm:p-6" @open-auto-focus="preventFooterFocus">
            <DialogHeaderRow test-id="price-tier" :icon="Layers" title="档位功能" description="随订阅到期收回，改完即生效" />

            <div data-testid="price-tier-body" class="divide-y divide-border/60 sm:border-y sm:border-border/60">
                <div v-if="loading" class="flex h-32 items-center justify-center text-sm text-muted-foreground">
                    <Loader2 class="w-4 h-4 mr-2 animate-spin" />
                    正在读取档位功能
                </div>
                <div v-else-if="failed" data-testid="price-tier-failed" class="flex h-32 flex-col items-center justify-center gap-3 text-sm text-muted-foreground">
                    档位功能暂时读不到
                    <Button data-testid="price-tier-retry" variant="outline" size="sm" @click="load">
                        <RefreshCw class="w-3.5 h-3.5 mr-1.5" /> 重新读取
                    </Button>
                </div>
                <template v-else>
                    <div
                        v-for="tier in TIME_TIERS"
                        :key="tier"
                        data-testid="price-tier-row"
                        :data-tier="tier"
                        class="py-2"
                    >
                        <div class="grid grid-cols-[2.5rem_minmax(0,1fr)] items-start gap-3">
                            <span data-testid="price-tier-name" class="flex h-9 items-center text-sm font-medium text-foreground sm:h-8">{{ TIME_TIER_NAMES[tier] }}</span>
                            <div class="flex min-w-0 flex-wrap items-center gap-1.5">
                                <span
                                    v-for="code in tiers[tier]"
                                    :key="code"
                                    data-testid="price-tier-chip"
                                    class="inline-flex h-6 max-w-full items-center gap-1 rounded-md border border-primary/40 bg-primary/10 pl-2 pr-1 font-mono text-[11px] text-primary"
                                >
                                    <span class="truncate">{{ code }}</span>
                                    <button type="button" :aria-label="`去掉 ${code}`" class="rounded p-0.5 hover:bg-primary/20" @click="removeCode(tier, code)">
                                        <X class="h-3 w-3" />
                                    </button>
                                </span>
                                <Input
                                    :id="`tier-features-input-${tier}`"
                                    v-model="drafts[tier]"
                                    :data-testid="`price-tier-input-${tier}`"
                                    :aria-label="`${TIME_TIER_NAMES[tier]}的功能码`"
                                    autocomplete="off"
                                    spellcheck="false"
                                    maxlength="32"
                                    placeholder="回车添加"
                                    :class="['app-control-panel h-9 w-28 min-w-0 rounded-md font-mono text-xs sm:h-8', dialogInputClass]"
                                    @focus="activeTier = tier"
                                    @keydown.enter.prevent="addCode(tier, drafts[tier] ?? '')"
                                />
                            </div>
                        </div>
                        <p v-if="errors[tier]" data-testid="price-tier-error" class="mt-1 truncate pl-[3.25rem] text-[11px] text-warning">{{ errors[tier] }}</p>
                        <div v-if="activeTier === tier && suggestions.length" data-testid="price-tier-suggestions" class="mt-1.5 flex flex-wrap gap-1.5 pl-[3.25rem]">
                            <button
                                v-for="code in suggestions"
                                :key="code"
                                type="button"
                                data-testid="price-tier-suggestion"
                                class="inline-flex h-6 items-center gap-1 rounded-md border border-dashed border-border/70 px-2 font-mono text-[11px] text-muted-foreground transition-colors hover:border-primary/30 hover:text-foreground"
                                @click="pickCode(code)"
                            >
                                <Plus class="h-3 w-3" />{{ code }}
                            </button>
                        </div>
                    </div>
                </template>
            </div>

            <DialogFooter>
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="saving" @click="emit('update:open', false)">取消</Button>
                <Button data-testid="price-tier-submit" class="sm:h-8 sm:px-3 sm:py-0" :disabled="saving || !ready" @click="save">
                    <Loader2 v-if="saving" class="w-4 h-4 mr-2 animate-spin" />
                    保存
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
