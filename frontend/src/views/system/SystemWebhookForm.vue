<script setup lang="ts">
// SystemWebhookForm: one line's endpoint on the 网络钩子 tab: its https address, the events
// it subscribes to and whether it is on. The first save shows the signing secret once; later the
// secret can only be replaced. A test event goes out at once, signed for real, and is not kept.
import { computed, onMounted, reactive, ref } from 'vue';
import { useRouter } from 'vue-router';
import { ArrowLeft, BookOpen, KeyRound, Link2, ListChecks, Loader2, RotateCcw, Send } from 'lucide-vue-next';
import api from '@/lib/axios';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import EnterpriseSecretResult, { type EnterpriseSecret } from '@/views/license/components/EnterpriseSecretResult.vue';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useToast } from '@/composables/useToast';
import { cn } from '@/lib/utils';
import { getErrorMessage } from '@/utils/errors';
import {
    WEBHOOK_ENDPOINT_MAX,
    WEBHOOK_EVENTS,
    looksLikeHttpsEndpoint,
    type WebhookEventType,
    type WebhookLine,
    type WebhookLinesResponse,
    type WebhookSaveResponse,
    type WebhookTestResult,
} from '@/types/webhookEvent';
import { WEBHOOKS_TAB_PATH } from './settingsPaths';

const props = defineProps<{
    appId: string;
}>();

const router = useRouter();
const toast = useToast();
const scrollbarAlignment = useScrollbarContentAlignment();

const line = ref<WebhookLine | null>(null);
const loading = ref(true);
const loadError = ref('');
const saving = ref(false);
const draft = reactive({ endpoint: '', events: [] as WebhookEventType[], enabled: true });
const secret = ref<EnterpriseSecret | null>(null);
const rotating = ref(false);
const confirmRotate = ref(false);
const testEvent = ref<WebhookEventType>('SessionOpened');
const testing = ref(false);
const testResult = ref<WebhookTestResult | null>(null);

const configured = computed(() => Boolean(line.value?.config));
const endpointError = computed(() => {
    const value = draft.endpoint.trim();
    if (!value) return '';
    return looksLikeHttpsEndpoint(value) ? '' : '只收 https 地址';
});
const canSave = computed(() => looksLikeHttpsEndpoint(draft.endpoint) && draft.events.length > 0 && !saving.value);
const testWords = computed(() => {
    const result = testResult.value;
    if (!result) return '';
    if (result.error) return result.status_code ? `${result.error}（${result.elapsed_ms} 毫秒）` : result.error;
    return `对方回了 ${result.status_code}，用时 ${result.elapsed_ms} 毫秒`;
});

async function load() {
    loading.value = true;
    loadError.value = '';
    try {
        const { data } = await api.get<WebhookLinesResponse>('system/webhooks');
        const found = (data.lines ?? []).find(item => item.app_id === props.appId) ?? null;
        if (!found) {
            loadError.value = '这条软件线不存在，或不归你管';
            return;
        }
        line.value = found;
        if (found.config) {
            draft.endpoint = found.config.endpoint_url;
            draft.events = [...found.config.events];
            draft.enabled = found.config.enabled;
            testEvent.value = found.config.events[0] ?? 'SessionOpened';
        }
    } catch (error: unknown) {
        loadError.value = getErrorMessage(error, '读取网络钩子失败');
    } finally {
        loading.value = false;
    }
}

onMounted(load);

function toggleEvent(event: WebhookEventType, checked: boolean) {
    const next = new Set(draft.events);
    if (checked) next.add(event);
    else next.delete(event);
    draft.events = WEBHOOK_EVENTS.map(option => option.value).filter(value => next.has(value));
}

function showSecret(value: string) {
    secret.value = {
        title: '验签密钥',
        name: line.value?.name ?? '',
        label: '验签密钥（仅显示一次）',
        rows: [{ label: '验签密钥', value }],
    };
}

async function save() {
    if (!canSave.value || !line.value) return;
    saving.value = true;
    try {
        const { data } = await api.put<WebhookSaveResponse>(`system/webhooks/${encodeURIComponent(props.appId)}`, {
            endpoint_url: draft.endpoint.trim(), events: draft.events, enabled: draft.enabled,
        });
        line.value.config = data.config;
        toast.success('已保存');
        if (data.signing_secret) showSecret(data.signing_secret);
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '保存失败'));
    } finally {
        saving.value = false;
    }
}

async function rotate() {
    if (rotating.value) return;
    rotating.value = true;
    try {
        const { data } = await api.post<{ signing_secret: string }>(`system/webhooks/${encodeURIComponent(props.appId)}/secret`);
        confirmRotate.value = false;
        showSecret(data.signing_secret);
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '重置密钥失败'));
    } finally {
        rotating.value = false;
    }
}

async function sendTest() {
    if (testing.value || !configured.value) return;
    testing.value = true;
    testResult.value = null;
    try {
        const { data } = await api.post<WebhookTestResult>(`system/webhooks/${encodeURIComponent(props.appId)}/test`, { event_type: testEvent.value });
        testResult.value = data;
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '发送测试失败'));
    } finally {
        testing.value = false;
    }
}
</script>

<template>
    <div class="flex min-w-0 flex-1 flex-col">
        <div :ref="scrollbarAlignment.setScrollContainer" data-testid="system-webhook-form-page" class="flex-1 overflow-y-auto p-3 md:p-4 animate-in fade-in duration-300">
            <div :ref="scrollbarAlignment.setContentContainer" class="space-y-3 md:space-y-4">
                <ListLoadingState v-if="loading" />
                <ListErrorState v-else-if="loadError" title="网络钩子暂时不可用" :message="loadError" @retry="load" />
                <template v-else-if="line">
                    <Card class="app-content-panel shadow-none border-muted">
                        <CardContent class="p-4">
                            <div class="mb-4 flex items-center gap-2">
                                <Link2 class="h-4 w-4 text-primary" />
                                <span class="font-bold">接收地址</span>
                                <span data-testid="system-webhook-form-line" class="min-w-0 truncate text-xs text-muted-foreground">{{ line.name }}</span>
                            </div>
                            <div class="grid gap-4 md:grid-cols-[minmax(0,1fr)_auto]">
                                <div class="min-w-0 space-y-1.5">
                                    <div class="flex h-5 items-center justify-between gap-2">
                                        <Label for="system-webhook-form-endpoint" class="text-xs">https 地址<span class="ml-0.5 text-destructive">*</span></Label>
                                        <span v-if="endpointError" data-testid="system-webhook-form-endpoint-error" class="text-xs text-destructive">{{ endpointError }}</span>
                                    </div>
                                    <Input
                                        id="system-webhook-form-endpoint"
                                        v-model="draft.endpoint"
                                        data-testid="system-webhook-form-endpoint"
                                        :maxlength="WEBHOOK_ENDPOINT_MAX"
                                        inputmode="url"
                                        autocomplete="off"
                                        spellcheck="false"
                                        placeholder="https://你的系统/hexlm/events"
                                        class="app-control-panel h-9 font-mono text-xs"
                                    />
                                </div>
                                <fieldset data-testid="system-webhook-form-status" class="space-y-1.5">
                                    <legend class="flex h-5 items-center text-xs">运行状态</legend>
                                    <div class="flex h-9 items-center gap-4">
                                        <label for="system-webhook-form-enabled" class="flex cursor-pointer items-center gap-2">
                                            <input id="system-webhook-form-enabled" v-model="draft.enabled" type="radio" :value="true" class="accent-primary" />
                                            <span class="text-sm">启用</span>
                                        </label>
                                        <label for="system-webhook-form-disabled" class="flex cursor-pointer items-center gap-2">
                                            <input id="system-webhook-form-disabled" v-model="draft.enabled" type="radio" :value="false" class="accent-primary" />
                                            <span class="text-sm">停用</span>
                                        </label>
                                    </div>
                                </fieldset>
                            </div>
                            <p class="mt-2 text-[11px] text-muted-foreground">
                                <span class="sm:hidden">不能指向内网、本机或链路本地地址</span>
                                <span class="hidden sm:inline">服务端会解析这个地址，指向内网、本机或链路本地的都不收；停用后新事件不入队，已入队的照常投完</span>
                            </p>
                        </CardContent>
                    </Card>

                    <Card class="app-content-panel shadow-none border-muted">
                        <CardContent class="p-4">
                            <div class="mb-4 flex items-center gap-2">
                                <ListChecks class="h-4 w-4 text-primary" />
                                <span class="font-bold">订阅事件</span>
                                <span class="text-xs text-muted-foreground">至少一种</span>
                            </div>
                            <div data-testid="system-webhook-form-events" class="grid gap-2 sm:grid-cols-2 xl:grid-cols-3">
                                <label
                                    v-for="option in WEBHOOK_EVENTS"
                                    :key="option.value"
                                    :data-testid="`system-webhook-form-event-${option.value}`"
                                    :class="cn(
                                        'flex min-w-0 cursor-pointer items-center gap-2.5 rounded-md border px-3 py-2',
                                        draft.events.includes(option.value) ? 'border-primary/40 bg-primary/5' : 'border-border/70 hover:border-primary/30',
                                    )"
                                >
                                    <input
                                        type="checkbox"
                                        class="h-3.5 w-3.5 shrink-0 accent-primary"
                                        :checked="draft.events.includes(option.value)"
                                        @change="toggleEvent(option.value, ($event.target as HTMLInputElement).checked)"
                                    >
                                    <span class="min-w-0">
                                        <span class="block truncate text-sm text-foreground">{{ option.label }}</span>
                                        <span class="block truncate text-[11px] text-muted-foreground">{{ option.hint }}</span>
                                    </span>
                                </label>
                            </div>
                        </CardContent>
                    </Card>

                    <div v-if="configured" class="grid gap-3 md:gap-4 lg:grid-cols-2">
                        <Card class="app-content-panel shadow-none border-muted">
                            <CardContent class="p-4">
                                <div class="mb-3 flex items-center gap-2">
                                    <KeyRound class="h-4 w-4 text-primary" />
                                    <span class="font-bold">验签密钥</span>
                                </div>
                                <div class="flex items-center justify-between gap-3">
                                    <p data-testid="system-webhook-form-secret" class="min-w-0 truncate text-sm text-muted-foreground">已设置，只在配置时显示过一次</p>
                                    <Button data-testid="system-webhook-form-rotate" variant="outline" size="sm" class="h-8 shrink-0 px-3 text-xs" @click="confirmRotate = true">
                                        <RotateCcw class="h-3.5 w-3.5 mr-1.5" /> 重置密钥
                                    </Button>
                                </div>
                            </CardContent>
                        </Card>
                        <Card class="app-content-panel shadow-none border-muted">
                            <CardContent class="p-4">
                                <div class="mb-3 flex items-center gap-2">
                                    <Send class="h-4 w-4 text-primary" />
                                    <span class="font-bold">发送测试</span>
                                </div>
                                <div class="flex items-center gap-2">
                                    <Label id="system-webhook-form-test-label" class="sr-only">测试事件</Label>
                                    <Select v-model="testEvent">
                                        <SelectTrigger data-testid="system-webhook-form-test-event" class="app-control-panel h-8 min-w-0 flex-1 text-xs" aria-labelledby="system-webhook-form-test-label">
                                            <SelectValue />
                                        </SelectTrigger>
                                        <SelectContent>
                                            <SelectItem v-for="option in WEBHOOK_EVENTS" :key="option.value" :value="option.value">{{ option.label }}</SelectItem>
                                        </SelectContent>
                                    </Select>
                                    <Button data-testid="system-webhook-form-test" size="sm" class="h-8 shrink-0 px-3 text-xs" :disabled="testing" @click="sendTest">
                                        <Loader2 v-if="testing" class="h-3.5 w-3.5 mr-1.5 animate-spin" />
                                        发送测试
                                    </Button>
                                </div>
                                <p
                                    v-if="testResult"
                                    data-testid="system-webhook-form-test-result"
                                    :class="cn('mt-2 truncate text-xs', testResult.error ? 'text-destructive' : 'text-success')"
                                >{{ testWords }}</p>
                                <p v-else class="mt-2 truncate text-[11px] text-muted-foreground">样例数据，事件编号以 test- 开头，不进投递记录</p>
                            </CardContent>
                        </Card>
                    </div>

                    <Card class="shadow-none border-warning/30 bg-warning/5">
                        <CardContent class="p-4">
                            <div class="flex items-start gap-3">
                                <BookOpen class="mt-0.5 h-4 w-4 shrink-0 text-warning" />
                                <div class="min-w-0">
                                    <h4 class="mb-1 text-sm font-bold">接收方要做的三件事</h4>
                                    <ul data-testid="system-webhook-form-duties" class="space-y-1 text-xs text-muted-foreground">
                                        <li><span class="sm:hidden">* 用密钥算 HMAC，比对 EventSign</span><span class="hidden sm:inline">* 先用验签密钥对收到的原始字节算 HMAC-SHA256，跟请求头 EventSign 比，对不上就丢掉</span></li>
                                        <li><span class="sm:hidden">* 看 SentAt，太旧的拒掉</span><span class="hidden sm:inline">* 再看 SentAt，超出自己容忍窗口的拒掉，防旧推送重放</span></li>
                                        <li><span class="sm:hidden">* 按 EventID 去重，再回 2xx</span><span class="hidden sm:inline">* 最后按 EventID 去重，同一事件可能到达不止一次；三件做完再回 2xx</span></li>
                                    </ul>
                                </div>
                            </div>
                        </CardContent>
                    </Card>
                </template>
            </div>
        </div>

        <Teleport to="#page-footer-actions" defer>
            <div data-testid="system-webhook-form-footer" class="flex w-full items-center justify-between gap-2">
                <Button variant="ghost" size="sm" class="h-9 px-3 text-xs font-bold text-muted-foreground transition-colors hover:bg-primary/5 hover:text-primary" @click="router.push(WEBHOOKS_TAB_PATH)">
                    <ArrowLeft class="w-3.5 h-3.5 mr-1.5" />返回列表
                </Button>
                <Button
                    data-testid="system-webhook-form-save"
                    size="sm"
                    :disabled="!canSave || !line"
                    class="h-9 px-6 text-xs font-bold"
                    @click="save"
                >
                    <Loader2 v-if="saving" class="w-3.5 h-3.5 mr-1.5 animate-spin" />
                    {{ configured ? '保存' : '保存并生成密钥' }}
                </Button>
            </div>
        </Teleport>

        <ActionConfirmDialog
            v-if="confirmRotate"
            :open="true"
            title="重置验签密钥"
            :description="line?.name ?? ''"
            notice="旧密钥马上作废，还没投出去的事件按新密钥重签；接收方切换期间要同时认新旧两把。"
            notice-short="旧密钥马上作废，接收方要换成新的"
            confirm-text="重置"
            confirm-variant="destructive"
            :is-processing="rotating"
            data-test-id="system-webhook-rotate-confirm"
            @update:open="open => { if (!open && !rotating) confirmRotate = false; }"
            @confirm="rotate"
        />
        <EnterpriseSecretResult :result="secret" @close="secret = null" />
    </div>
</template>
