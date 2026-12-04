<script setup lang="ts">
// AgentEditDialog: opens or edits an agent: his profile, account, kind and upline, rate
// ladder and, for a wholesaler, wholesale terms, then the lines and grants he is given. The server
// checks it all again; a refusal keeps the dialog open.
import { computed, reactive, ref, watch } from 'vue';
import { Check, Loader2, Package, Plus, Trash2, UserPlus } from 'lucide-vue-next';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import SegmentedSlider, { type SegmentedSliderOption } from '@/components/SegmentedSlider.vue';
import { Button, TooltipButton } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { dialogInputClass, dialogSelectTriggerClass } from '@/lib/dialogFormStyles';
import { useAppStore } from '@/stores/app';
import {
    AGENT_GRANT_OPTIONS, AGENT_LADDER_MAX_STEPS, AGENT_NAME_MAX, AGENT_STATUS_FILTERS, agentUplineOptions, bpsText, checkLadderDraft,
    ladderToDraft, parseWholesaleDiscount, parseWholesaleMinQty, type Agent, type AgentGrant, type AgentKind, type AgentLadderDraft,
    type AgentListResponse, type AgentSavePayload, type AgentStatus,
} from '@/types/agent';
import { getErrorMessage } from '@/utils/errors';
import { accountPasswordMaxLength, validateAccountPassword } from '@/utils/passwordPolicy';

const props = defineProps<{
    open: boolean;
    // The agent to edit, or null to open a new one.
    agent: Agent | null;
    submitting: boolean;
}>();

const emit = defineEmits<{
    'update:open': [value: boolean];
    submit: [payload: AgentSavePayload];
}>();

const toast = useToast();
const appStore = useAppStore();

const KIND_OPTIONS: SegmentedSliderOption<AgentKind>[] = [
    { value: 'Promoter', label: '推广型' },
    { value: 'Wholesaler', label: '批发型' },
];
const STATUS_OPTIONS = AGENT_STATUS_FILTERS.filter(option => option.value !== 'all') as Array<{ value: AgentStatus; label: string }>;
// The select needs a value for "directly under the owner".
const OWNER = '__owner__';

const form = reactive({
    name: '',
    contact: '',
    phone: '',
    email: '',
    username: '',
    password: '',
    status: 'active' as AgentStatus,
    kind: 'Promoter' as AgentKind,
    parent: OWNER,
    discount: '',
    minQty: '',
    apps: [] as string[],
    grants: [] as AgentGrant[],
});
const ladder = ref<AgentLadderDraft[]>([]);
// Warnings wait until a row is being filled in or a save was tried.
const attempted = ref(false);
const family = ref<Agent[]>([]);
const familyError = ref('');

const inputClass = ['app-control-panel h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass];
const selectClass = ['app-control-panel h-9 w-full sm:h-8', dialogSelectTriggerClass];
const isNew = computed(() => props.agent === null);

// Uplines come from all of the owner's agents, not the filtered list behind the dialog.
const uplines = computed(() => agentUplineOptions(family.value, props.agent?.id ?? null));
// Until the agents load, his current upline is still shown.
const uplineChoices = computed(() => {
    const current = props.agent?.parent_agent_id;
    if (!current || uplines.value.some(option => option.id === current)) return uplines.value;
    return [{ id: current, name: props.agent?.parent_name || '当前上级', full: false }, ...uplines.value];
});

const ladderCheck = computed(() => checkLadderDraft(ladder.value));
const tierWarning = (row: AgentLadderDraft, index: number) =>
    (attempted.value || row.rate !== '' || (index > 0 && (row.threshold !== '' || row.keep !== ''))) ? ladderCheck.value.errors[index] : '';
const discount = computed(() => parseWholesaleDiscount(form.discount));
const minQty = computed(() => parseWholesaleMinQty(form.minQty));

let familyRequest = 0;
async function loadFamily() {
    const request = ++familyRequest;
    familyError.value = '';
    try {
        const response = await api.get<AgentListResponse>('/agents');
        if (request === familyRequest) family.value = response.data.items ?? [];
    } catch (err: unknown) {
        if (request === familyRequest) familyError.value = getErrorMessage(err, '上级名单暂时读不到');
    }
}

watch(() => props.open, open => {
    if (!open) return;
    const agent = props.agent;
    Object.assign(form, {
        name: agent?.name ?? '',
        contact: agent?.contact ?? '',
        phone: agent?.phone ?? '',
        email: agent?.email ?? '',
        username: agent?.username ?? '',
        password: '',
        status: agent?.status ?? 'active',
        kind: agent?.kind ?? 'Promoter',
        parent: agent?.parent_agent_id ?? OWNER,
        discount: agent?.wholesale_discount_bps != null ? bpsText(agent.wholesale_discount_bps) : '',
        minQty: agent?.wholesale_min_qty != null ? String(agent.wholesale_min_qty) : '',
        apps: [...(agent?.authorized_apps ?? [])],
        grants: [...(agent?.granted_cfg ?? [])],
    });
    ladder.value = ladderToDraft(agent?.rate_ladder ?? []);
    attempted.value = false;
    family.value = [];
    void loadFamily();
}, { immediate: true });

function addTier() {
    if (ladder.value.length >= AGENT_LADDER_MAX_STEPS) return;
    ladder.value.push({ threshold: ladder.value.length === 0 ? '0' : '', rate: '', keep: '' });
}

// The first row always starts at zero: deleting it makes the next row the first.
function removeTier(index: number) {
    ladder.value.splice(index, 1);
    const first = ladder.value[0];
    if (first) Object.assign(first, { threshold: '0', keep: '' });
}

function toggleApp(appId: string) {
    form.apps = form.apps.includes(appId) ? form.apps.filter(id => id !== appId) : [...form.apps, appId];
}

function setGrant(grant: AgentGrant, enabled: boolean) {
    const others = form.grants.filter(item => item !== grant);
    form.grants = enabled ? [...others, grant] : others;
}

// The first thing that keeps the form from saving, or empty.
function problem(): string {
    if (!form.name.trim()) return '请填游商名称';
    if ([...form.name.trim()].length > AGENT_NAME_MAX) return `名称最多 ${AGENT_NAME_MAX} 字`;
    if (!form.username.trim()) return '请填登录账号';
    const password = form.password.trim();
    if (isNew.value && !password) return '请填登录口令';
    if (password) {
        const error = validateAccountPassword(password);
        if (error) return error;
    }
    if (!ladderCheck.value.ladder) return '费率阶梯有不合规的一档，看看标出的那一行';
    if (form.kind === 'Wholesaler' && (!discount.value.valid || !minQty.value.valid)) return '批发条款不合规，看看标出的那一项';
    return '';
}

function submit() {
    attempted.value = true;
    const reason = problem();
    if (reason) {
        toast.warning(reason);
        return;
    }
    const wholesaler = form.kind === 'Wholesaler';
    emit('submit', {
        name: form.name.trim(),
        contact: form.contact.trim(),
        phone: form.phone.trim(),
        email: form.email.trim(),
        username: form.username.trim(),
        password: form.password.trim(),
        status: form.status,
        kind: form.kind,
        parent_agent_id: form.parent === OWNER ? '' : form.parent,
        terms: {
            rate_ladder: ladderCheck.value.ladder ?? [],
            wholesale_discount_bps: wholesaler ? discount.value.bps : null,
            wholesale_min_qty: wholesaler ? minQty.value.qty : null,
        },
        authorized_apps: [...form.apps],
        granted_cfg: AGENT_GRANT_OPTIONS.map(option => option.value).filter(grant => form.grants.includes(grant)),
    });
}

function focusFirst(event: Event) {
    event.preventDefault();
    document.querySelector<HTMLElement>('#agent-edit-name')?.focus();
}
</script>

<template>
    <Dialog v-if="open" :open="true" @update:open="value => { if (!submitting) emit('update:open', value); }">
        <DialogContent
            data-testid="agent-edit-dialog"
            :show-close="false"
            class="max-w-[640px] max-sm:grid-rows-[auto_minmax(0,1fr)_auto] max-sm:gap-3 max-sm:overflow-hidden max-sm:p-3 sm:gap-2 sm:p-6"
            @open-auto-focus="focusFirst"
        >
            <DialogHeaderRow test-id="agent-edit" :icon="UserPlus" :title="isNew ? '新建游商' : '编辑游商'" description="账号、上级、费率阶梯与批发条款" />
            <div data-testid="agent-edit-body" class="min-h-0 divide-y divide-border/60 overflow-y-auto pr-1 sm:max-h-[calc(100vh-12rem)] sm:border-y sm:border-border/60">
                <section data-testid="agent-edit-profile" class="grid grid-cols-2 gap-x-3 gap-y-2 pb-2 sm:grid-cols-4 sm:pt-2">
                    <div class="col-span-2 space-y-1.5 sm:col-span-1">
                        <Label for="agent-edit-name" class="block text-xs font-medium text-muted-foreground">名称</Label>
                        <Input id="agent-edit-name" v-model="form.name" data-testid="agent-edit-name" autocomplete="off" placeholder="游商名称" :class="inputClass" />
                    </div>
                    <div class="col-span-2 space-y-1.5 sm:col-span-1">
                        <Label for="agent-edit-contact" class="block text-xs font-medium text-muted-foreground">联系人</Label>
                        <Input id="agent-edit-contact" v-model="form.contact" autocomplete="off" placeholder="选填" :class="inputClass" />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="agent-edit-phone" class="block text-xs font-medium text-muted-foreground">电话</Label>
                        <Input id="agent-edit-phone" v-model="form.phone" autocomplete="off" placeholder="选填" :class="inputClass" />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="agent-edit-email" class="block text-xs font-medium text-muted-foreground">邮箱</Label>
                        <Input id="agent-edit-email" v-model="form.email" autocomplete="off" placeholder="选填" :class="inputClass" />
                    </div>
                </section>

                <section data-testid="agent-edit-account" class="grid grid-cols-2 gap-x-3 gap-y-2 py-2 sm:grid-cols-3">
                    <div class="space-y-1.5">
                        <Label for="agent-edit-username" class="block text-xs font-medium text-muted-foreground">登录账号</Label>
                        <Input id="agent-edit-username" v-model="form.username" data-testid="agent-edit-username" autocomplete="off" spellcheck="false" :class="inputClass" />
                    </div>
                    <div class="space-y-1.5">
                        <Label for="agent-edit-password" class="block text-xs font-medium text-muted-foreground">口令</Label>
                        <Input
                            id="agent-edit-password"
                            v-model="form.password"
                            data-testid="agent-edit-password"
                            type="password"
                            autocomplete="new-password"
                            :maxlength="accountPasswordMaxLength"
                            :placeholder="isNew ? '' : '留空不改'"
                            :class="inputClass"
                        />
                    </div>
                    <div class="col-span-2 space-y-1.5 sm:col-span-1">
                        <Label id="agent-edit-status-label" class="block text-xs font-medium text-muted-foreground">状态</Label>
                        <Select v-model="form.status">
                            <SelectTrigger data-testid="agent-edit-status" aria-labelledby="agent-edit-status-label" :class="selectClass"><SelectValue /></SelectTrigger>
                            <SelectContent>
                                <SelectItem v-for="option in STATUS_OPTIONS" :key="option.value" :value="option.value">{{ option.label }}</SelectItem>
                            </SelectContent>
                        </Select>
                    </div>
                </section>

                <section data-testid="agent-edit-placement" class="grid gap-x-3 gap-y-2 py-2 sm:grid-cols-2">
                    <div class="space-y-1.5">
                        <span id="agent-edit-kind-label" class="block text-xs font-medium text-muted-foreground">型号</span>
                        <SegmentedSlider v-model="form.kind" :options="KIND_OPTIONS" aria-labelledby="agent-edit-kind-label" data-test-id="agent-edit-kind" class="sm:h-8" />
                    </div>
                    <div class="space-y-1.5">
                        <Label id="agent-edit-parent-label" class="block text-xs font-medium text-muted-foreground">上级</Label>
                        <Select v-model="form.parent">
                            <SelectTrigger data-testid="agent-edit-parent" aria-labelledby="agent-edit-parent-label" :class="selectClass"><SelectValue /></SelectTrigger>
                            <SelectContent>
                                <SelectItem :value="OWNER">直属会长</SelectItem>
                                <SelectItem v-for="option in uplineChoices" :key="option.id" :value="option.id" :disabled="option.full && option.id !== agent?.parent_agent_id">
                                    {{ option.name }}<span v-if="option.full && option.id !== agent?.parent_agent_id" class="ml-1.5 text-muted-foreground">已到三级</span>
                                </SelectItem>
                            </SelectContent>
                        </Select>
                        <p v-if="familyError" data-testid="agent-edit-parent-error" class="truncate text-[11px] text-destructive">{{ familyError }}</p>
                    </div>
                </section>

                <section data-testid="agent-edit-ladder" class="space-y-2 py-2">
                    <div class="flex items-center justify-between gap-2">
                        <span class="text-xs font-medium text-muted-foreground">费率阶梯</span>
                        <Button
                            data-testid="agent-edit-add-tier"
                            variant="outline"
                            size="sm"
                            class="h-7 px-2 text-xs"
                            :disabled="ladder.length >= AGENT_LADDER_MAX_STEPS"
                            @click="addTier"
                        >
                            <Plus class="mr-1 h-3.5 w-3.5" /> 加一档
                        </Button>
                    </div>
                    <p v-if="ladder.length === 0" data-testid="agent-edit-ladder-empty" class="text-[11px] text-muted-foreground">未设阶梯，费率为零</p>
                    <div v-else role="table" aria-label="费率阶梯" class="space-y-1.5">
                        <div role="row" class="grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)_minmax(0,1fr)_2rem] gap-2 text-[11px] text-muted-foreground">
                            <span role="columnheader">门槛（元）</span>
                            <span role="columnheader">费率（%）</span>
                            <span role="columnheader">保级线（元）</span>
                            <span role="columnheader" class="sr-only">删除</span>
                        </div>
                        <div v-for="(row, index) in ladder" :key="index" data-testid="agent-edit-tier" role="row" class="space-y-1">
                            <div class="grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)_minmax(0,1fr)_2rem] items-center gap-2">
                                <span v-if="index === 0" role="cell" data-testid="agent-edit-tier-threshold" class="px-3.5 font-mono text-sm tabular-nums text-muted-foreground">0</span>
                                <Input
                                    v-else
                                    v-model="row.threshold"
                                    role="cell"
                                    data-testid="agent-edit-tier-threshold"
                                    inputmode="decimal"
                                    :aria-label="`第 ${index + 1} 档门槛`"
                                    :class="[...inputClass, 'font-mono tabular-nums']"
                                />
                                <Input
                                    v-model="row.rate"
                                    role="cell"
                                    data-testid="agent-edit-tier-rate"
                                    inputmode="decimal"
                                    :aria-label="`第 ${index + 1} 档费率`"
                                    :class="[...inputClass, 'font-mono tabular-nums']"
                                />
                                <span v-if="index === 0" role="cell" class="px-3.5 text-sm text-muted-foreground/55">—</span>
                                <Input
                                    v-else
                                    v-model="row.keep"
                                    role="cell"
                                    data-testid="agent-edit-tier-keep"
                                    inputmode="decimal"
                                    :aria-label="`第 ${index + 1} 档保级线`"
                                    :class="[...inputClass, 'font-mono tabular-nums']"
                                />
                                <TooltipButton
                                    data-testid="agent-edit-remove-tier"
                                    label="删掉这一档"
                                    variant="ghost"
                                    size="icon"
                                    class="h-8 w-8 text-muted-foreground hover:text-destructive"
                                    @click="removeTier(index)"
                                >
                                    <Trash2 class="h-3.5 w-3.5" />
                                </TooltipButton>
                            </div>
                            <p v-if="tierWarning(row, index)" data-testid="agent-edit-tier-error" class="text-[11px] text-warning">{{ tierWarning(row, index) }}</p>
                        </div>
                    </div>
                </section>

                <section v-if="form.kind === 'Wholesaler'" data-testid="agent-edit-wholesale" class="space-y-2 py-2">
                    <span class="block text-xs font-medium text-muted-foreground">批发条款</span>
                    <div class="grid grid-cols-2 gap-3">
                        <div class="space-y-1.5">
                            <Label for="agent-edit-discount" class="block text-[11px] text-muted-foreground">批发折扣（%）</Label>
                            <Input id="agent-edit-discount" v-model="form.discount" data-testid="agent-edit-discount" inputmode="decimal" placeholder="付几成，80 即八折" :class="[...inputClass, 'font-mono tabular-nums']" />
                            <p v-if="!discount.valid" class="text-[11px] text-warning">填 1 到 100</p>
                        </div>
                        <div class="space-y-1.5">
                            <Label for="agent-edit-min-qty" class="block text-[11px] text-muted-foreground">起订量（张）</Label>
                            <Input id="agent-edit-min-qty" v-model="form.minQty" data-testid="agent-edit-min-qty" inputmode="numeric" placeholder="不填不限" :class="[...inputClass, 'font-mono tabular-nums']" />
                            <p v-if="!minQty.valid" class="text-[11px] text-warning">至少 1 张</p>
                        </div>
                    </div>
                    <p class="text-[11px] text-muted-foreground">不填折扣就开不了批发单</p>
                </section>

                <section data-testid="agent-edit-apps" class="space-y-2 py-2">
                    <div class="flex items-center justify-between gap-2">
                        <span id="agent-edit-apps-label" class="flex items-center text-xs font-medium text-muted-foreground"><Package class="mr-1.5 h-3.5 w-3.5" /> 授权应用</span>
                        <span class="font-mono text-[11px] tabular-nums text-muted-foreground">已选 {{ form.apps.length }} 个</span>
                    </div>
                    <fieldset aria-labelledby="agent-edit-apps-label" class="grid max-h-[148px] gap-2 overflow-y-auto border-0 p-0 sm:grid-cols-2">
                        <p v-if="appStore.apps.length === 0" class="rounded-md border border-dashed border-border/60 px-3 py-2 text-center text-xs text-muted-foreground">还没有软件线</p>
                        <button
                            v-for="app in appStore.apps"
                            :key="app.app_id"
                            type="button"
                            data-testid="agent-edit-app"
                            :aria-pressed="form.apps.includes(app.app_id)"
                            class="flex h-9 items-center gap-2 rounded-md border px-3 text-left transition-colors sm:h-8"
                            :class="form.apps.includes(app.app_id) ? 'border-primary/40 bg-primary/10 text-foreground' : 'border-border/50 bg-background/70 hover:border-primary/30'"
                            @click="toggleApp(app.app_id)"
                        >
                            <span
                                class="grid h-4 w-4 shrink-0 place-content-center rounded-sm border"
                                :class="form.apps.includes(app.app_id) ? 'border-primary bg-primary text-primary-foreground' : 'border-border/70 bg-background'"
                            >
                                <Check v-if="form.apps.includes(app.app_id)" class="h-3 w-3" />
                            </span>
                            <span class="min-w-0 truncate text-sm">{{ app.name }}</span>
                        </button>
                    </fieldset>
                </section>

                <section data-testid="agent-edit-grants-panel" class="space-y-2 pt-2 sm:pb-2">
                    <div class="flex items-center justify-between gap-2">
                        <span id="agent-edit-grants-label" class="text-xs font-medium text-muted-foreground">委托权限</span>
                        <span class="text-[11px] text-muted-foreground">开了游商可以代做</span>
                    </div>
                    <div data-testid="agent-edit-grants" role="group" aria-labelledby="agent-edit-grants-label" class="grid grid-cols-2 gap-2 sm:grid-cols-4">
                        <label
                            v-for="grant in AGENT_GRANT_OPTIONS"
                            :key="grant.value"
                            :data-testid="`agent-grant-row-${grant.value}`"
                            class="flex h-9 min-w-0 cursor-pointer items-center justify-between gap-2 rounded-md border border-border/50 bg-background/70 px-3 sm:h-8"
                        >
                            <span class="min-w-0 truncate text-sm">{{ grant.label }}</span>
                            <Switch
                                :data-testid="`agent-grant-${grant.value}`"
                                :model-value="form.grants.includes(grant.value)"
                                @update:model-value="setGrant(grant.value, $event)"
                            />
                        </label>
                    </div>
                </section>
            </div>
            <DialogFooter data-testid="agent-edit-footer" class="max-sm:flex-row max-sm:gap-3">
                <Button variant="outline" class="max-sm:flex-1 sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="emit('update:open', false)">取消</Button>
                <Button data-testid="agent-edit-submit" class="max-sm:flex-1 sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="submit">
                    <Loader2 v-if="submitting" class="mr-2 h-4 w-4 animate-spin" />
                    保存
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
