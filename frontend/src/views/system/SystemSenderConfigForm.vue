<script setup lang="ts">
// SystemSenderConfigForm: adds or edits one sending service inside the 发信通道 tab, like the 收款配置
// forms. The provider is picked once; its own fields then sit in two columns.
import { computed, onMounted, reactive, ref } from 'vue';
import { useRouter } from 'vue-router';
import api from '@/lib/axios';
import { Card, CardContent } from '@/components/ui/card';
import { Button, TooltipButton } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment';
import { useToast } from '@/composables/useToast';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import { cn } from '@/lib/utils';
import { getErrorMessage } from '@/utils/errors';
import {
    SENDER_PROVIDERS, SENDER_PROVIDER_CHANNEL, SENDER_PROVIDER_LABELS,
    type SenderConfigView, type SenderProvider,
} from '@/types/senderConfig';
import { SENDER_TAB_PATH } from './settingsPaths';
import { senderProviderHints, senderProviderStyles } from './senderDisplay';
import SenderTestDialog from './SenderTestDialog.vue';
import { ArrowLeft, Eye, EyeOff, KeyRound, LayoutGrid, Loader2, Save, Send } from 'lucide-vue-next';

const props = defineProps<{ configId?: string }>();

interface Draft {
    name: string;
    enabled: boolean;
    sender_name: string;
    endpoint: string;
    port: string;
    account: string;
    access_key: string;
    secret: string;
    template_id: string;
    app_id: string;
    region: string;
    template_var: string;
}

type FieldKey = Exclude<keyof Draft, 'name' | 'enabled'>;

interface FieldSpec {
    key: FieldKey;
    label: string;
    placeholder: string;
    required?: boolean;
}

// Each provider's own fields, in form order. access_key and secret are write-only.
const PROVIDER_FIELDS: Record<SenderProvider, FieldSpec[]> = {
    smtp: [
        { key: 'account', label: '发件邮箱', placeholder: 'noreply@example.com', required: true },
        { key: 'secret', label: '授权密码', placeholder: '邮箱的 SMTP 授权码', required: true },
        { key: 'endpoint', label: 'SMTP 服务器', placeholder: 'smtp.example.com', required: true },
        { key: 'port', label: '端口', placeholder: '465 或 587', required: true },
        { key: 'sender_name', label: '发件人名称', placeholder: '显示在发件人栏，如 HexLM' },
    ],
    aliyun: [
        { key: 'access_key', label: 'AccessKey ID', placeholder: 'LTAI...', required: true },
        { key: 'secret', label: 'AccessKey Secret', placeholder: 'AccessKey Secret', required: true },
        { key: 'sender_name', label: '短信签名', placeholder: '已审核通过的签名', required: true },
        { key: 'template_id', label: '模板ID', placeholder: 'SMS_123456789', required: true },
    ],
    tencent: [
        { key: 'access_key', label: 'SecretId', placeholder: 'AKID...', required: true },
        { key: 'secret', label: 'SecretKey', placeholder: 'SecretKey', required: true },
        { key: 'app_id', label: '短信应用 ID', placeholder: '1400000000', required: true },
        { key: 'sender_name', label: '短信签名', placeholder: '已审核通过的签名', required: true },
        { key: 'template_id', label: '模板ID', placeholder: '1234567', required: true },
        { key: 'region', label: '地域', placeholder: 'ap-guangzhou' },
        { key: 'endpoint', label: '自定义 Endpoint', placeholder: '留空使用默认地址' },
    ],
    juhe: [
        { key: 'access_key', label: '接口 Key', placeholder: '聚合数据的 AppKey', required: true },
        { key: 'template_id', label: '模板ID', placeholder: 'tpl_id', required: true },
        { key: 'template_var', label: '模板变量', placeholder: '#code#' },
        { key: 'endpoint', label: '自定义 Endpoint', placeholder: 'https://v.juhe.cn/sms/send' },
    ],
};

const WRITE_ONLY: FieldKey[] = ['access_key', 'secret'];

const router = useRouter();
const toast = useToast();
const scrollbarAlignment = useScrollbarContentAlignment();

const isEdit = computed(() => props.configId !== undefined);
const current = ref<SenderConfigView | null>(null);
const provider = ref<SenderProvider | ''>('');
const draft = reactive<Draft>({
    name: '', enabled: true, sender_name: '', endpoint: '', port: '', account: '', access_key: '', secret: '',
    template_id: '', app_id: '', region: '', template_var: '',
});
const loading = ref(false);
const loadError = ref('');
const saving = ref(false);
const shown = reactive<Record<string, boolean>>({});
const testing = ref<SenderConfigView | null>(null);

const fields = computed(() => (provider.value ? PROVIDER_FIELDS[provider.value] : []));

const storedSet = (key: FieldKey) => {
    if (key === 'secret') return Boolean(current.value?.secret_set);
    if (key === 'access_key') return Boolean(current.value?.access_key_set);
    return false;
};

const placeholderOf = (field: FieldSpec) => {
    if (!WRITE_ONLY.includes(field.key) || !storedSet(field.key)) return field.placeholder;
    const hint = field.key === 'access_key' && current.value?.access_key_hint ? `（${current.value.access_key_hint}）` : '';
    return `已设置${hint}，留空则不修改`;
};

const missing = computed(() => fields.value
    .filter(field => field.required && !draft[field.key].trim() && !(WRITE_ONLY.includes(field.key) && storedSet(field.key)))
    .map(field => field.label));
const canSave = computed(() => Boolean(provider.value) && draft.name.trim() !== '' && missing.value.length === 0);

const pickProvider = (value: SenderProvider) => {
    if (isEdit.value) return;
    provider.value = value;
    if (!draft.name.trim()) draft.name = SENDER_PROVIDER_LABELS[value];
    if (value === 'smtp' && !draft.port) draft.port = '465';
};

const load = async () => {
    if (!isEdit.value) return;
    loading.value = true;
    loadError.value = '';
    try {
        const res = await api.get<SenderConfigView>(`system/sender-configs/${props.configId}`);
        applyView(res.data);
    } catch (error: unknown) {
        loadError.value = getErrorMessage(error, '读取发信通道失败');
    } finally {
        loading.value = false;
    }
};

const applyView = (view: SenderConfigView) => {
    current.value = view;
    provider.value = view.provider;
    Object.assign(draft, {
        name: view.name, enabled: view.enabled, sender_name: view.sender_name, endpoint: view.endpoint,
        port: view.port, account: view.account, access_key: '', secret: '', template_id: view.template_id,
        app_id: view.app_id, region: view.region, template_var: view.template_var,
    });
};

onMounted(load);

const save = async () => {
    if (!provider.value) { toast.warning('请先选择服务商'); return; }
    if (!canSave.value) { toast.warning(missing.value.length ? `请填写：${missing.value.join('、')}` : '请填写配置名称'); return; }
    const own = new Set<FieldKey>(fields.value.map(field => field.key));
    const body: Record<string, unknown> = {
        channel: SENDER_PROVIDER_CHANNEL[provider.value], provider: provider.value, name: draft.name.trim(), enabled: draft.enabled,
    };
    for (const key of own) {
        const value = draft[key].trim();
        // Leaving a write-only field empty keeps the stored value.
        if (WRITE_ONLY.includes(key) && !value) continue;
        body[key] = value;
    }
    saving.value = true;
    try {
        if (isEdit.value) {
            const res = await api.put<SenderConfigView>(`system/sender-configs/${props.configId}`, body);
            applyView(res.data);
            toast.success('保存成功');
        } else {
            await api.post<SenderConfigView>('system/sender-configs', body);
            toast.success('创建成功');
        }
        router.push(SENDER_TAB_PATH);
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, isEdit.value ? '保存失败' : '创建失败'));
    } finally {
        saving.value = false;
    }
};
</script>

<template>
    <div class="flex min-w-0 flex-1 flex-col">
        <div :ref="scrollbarAlignment.setScrollContainer" :data-testid="isEdit ? 'system-sender-edit-page' : 'system-sender-add-page'" class="flex-1 overflow-y-auto p-3 md:p-4 animate-in fade-in duration-300">
            <div :ref="scrollbarAlignment.setContentContainer" class="space-y-3 md:space-y-4">
                <ListLoadingState v-if="loading" />
                <ListErrorState v-else-if="loadError" title="发信通道暂时不可用" :message="loadError" @retry="load" />
                <template v-else>
                    <!-- Provider -->
                    <Card class="app-content-panel shadow-none border-muted">
                        <CardContent class="p-4">
                            <div class="mb-4 flex items-center space-x-2">
                                <LayoutGrid class="h-4 w-4 text-primary" />
                                <span class="font-bold">{{ isEdit ? '服务商' : '选择服务商' }}</span>
                            </div>
                            <!-- Phones stack each icon over its name so the whole name fits. -->
                            <div class="grid grid-cols-2 gap-3 md:grid-cols-4">
                                <button
                                    v-for="item in SENDER_PROVIDERS"
                                    :key="item"
                                    type="button"
                                    :data-testid="`system-sender-form-provider-${item}`"
                                    :disabled="isEdit && item !== provider"
                                    :aria-pressed="provider === item"
                                    :class="cn(
                                        'flex flex-col items-center gap-2 rounded-lg border-2 p-3 text-center transition-all disabled:cursor-not-allowed disabled:opacity-40 sm:flex-row sm:gap-3 sm:text-left',
                                        provider === item ? `${senderProviderStyles[item].border} ${senderProviderStyles[item].bg}` : 'border-muted enabled:hover:border-primary/30',
                                    )"
                                    @click="pickProvider(item)"
                                >
                                    <div :class="cn('flex h-9 w-9 shrink-0 items-center justify-center rounded-lg', senderProviderStyles[item].bg)">
                                        <component :is="senderProviderStyles[item].icon" :class="cn('h-4 w-4', senderProviderStyles[item].text)" />
                                    </div>
                                    <div class="min-w-0">
                                        <p class="text-sm font-medium sm:truncate">{{ SENDER_PROVIDER_LABELS[item] }}</p>
                                        <p class="hidden truncate text-[10px] text-muted-foreground sm:block">{{ senderProviderHints[item] }}</p>
                                    </div>
                                </button>
                            </div>
                        </CardContent>
                    </Card>

                    <!-- Settings -->
                    <Card v-if="provider" class="app-content-panel shadow-none border-muted animate-in slide-in-from-bottom-2 duration-300">
                        <CardContent class="p-4">
                            <div class="mb-4 flex items-center space-x-2">
                                <KeyRound class="h-4 w-4 text-primary" />
                                <span class="font-bold">通道配置</span>
                            </div>
                            <div data-testid="system-sender-form-grid" class="grid gap-4 md:grid-cols-2">
                                <div class="space-y-1.5">
                                    <div class="flex h-5 items-center">
                                        <Label for="system-sender-form-name" class="text-xs">配置名称</Label>
                                    </div>
                                    <Input id="system-sender-form-name" v-model="draft.name" data-testid="system-sender-form-name" placeholder="用于区分多套配置，如：主邮箱" :class="['h-9', dialogInputClass]" />
                                </div>
                                <fieldset data-testid="system-sender-form-status" class="space-y-1.5">
                                    <legend class="flex h-5 items-center text-xs">运行状态</legend>
                                    <div class="flex h-9 items-center space-x-4">
                                        <label for="system-sender-form-enabled" class="flex cursor-pointer items-center space-x-2">
                                            <input id="system-sender-form-enabled" v-model="draft.enabled" type="radio" :value="true" class="accent-green-500" />
                                            <span class="text-sm">启用</span>
                                        </label>
                                        <label for="system-sender-form-disabled" class="flex cursor-pointer items-center space-x-2">
                                            <input id="system-sender-form-disabled" v-model="draft.enabled" type="radio" :value="false" class="accent-red-500" />
                                            <span class="text-sm">停用</span>
                                        </label>
                                    </div>
                                </fieldset>
                                <div v-for="field in fields" :key="field.key" class="min-w-0 space-y-1.5">
                                    <div class="flex h-5 items-center justify-between gap-2">
                                        <Label :for="`system-sender-form-${field.key}`" class="text-xs">
                                            {{ field.label }}<span v-if="field.required" class="ml-0.5 text-destructive">*</span>
                                        </Label>
                                        <TooltipButton
                                            v-if="WRITE_ONLY.includes(field.key)"
                                            variant="ghost"
                                            size="icon"
                                            :label="shown[field.key] ? `隐藏${field.label}` : `显示${field.label}`"
                                            class="h-5 w-5"
                                            @click="shown[field.key] = !shown[field.key]"
                                        >
                                            <component :is="shown[field.key] ? Eye : EyeOff" class="w-3 h-3" />
                                        </TooltipButton>
                                    </div>
                                    <Input
                                        :id="`system-sender-form-${field.key}`"
                                        v-model="draft[field.key]"
                                        :data-testid="`system-sender-form-${field.key}`"
                                        :type="WRITE_ONLY.includes(field.key) && !shown[field.key] ? 'password' : 'text'"
                                        :autocomplete="WRITE_ONLY.includes(field.key) ? 'new-password' : 'off'"
                                        spellcheck="false"
                                        data-lpignore="true"
                                        data-1p-ignore="true"
                                        :placeholder="placeholderOf(field)"
                                        :class="['h-9 font-mono text-xs', dialogInputClass]"
                                    />
                                </div>
                            </div>
                        </CardContent>
                    </Card>
                </template>
            </div>
        </div>

        <!-- Actions go to the layout footer, like the other 系统设置 tabs. -->
        <Teleport to="#page-footer-actions" defer>
            <div data-testid="system-sender-form-footer" class="flex w-full items-center justify-between gap-2">
                <Button variant="ghost" size="sm" class="h-9 px-3 text-xs font-bold text-muted-foreground transition-colors hover:bg-primary/5 hover:text-primary" @click="router.push(SENDER_TAB_PATH)">
                    <ArrowLeft class="w-3.5 h-3.5 mr-1.5" />返回列表
                </Button>
                <div class="flex items-center gap-2">
                    <Button
                        v-if="isEdit && current"
                        data-testid="system-sender-form-test"
                        variant="ghost"
                        size="sm"
                        class="h-9 px-4 text-xs transition-colors hover:bg-primary/5 hover:text-primary"
                        @click="testing = current"
                    >
                        <Send class="w-3.5 h-3.5 mr-1.5" />发送测试
                    </Button>
                    <Button
                        data-testid="system-sender-form-save"
                        size="sm"
                        :disabled="saving || !canSave"
                        class="h-9 px-6 text-xs font-bold shadow-md bg-primary text-primary-foreground transition-all duration-200 hover:bg-primary/90 hover:shadow-lg hover:shadow-primary/20"
                        @click="save"
                    >
                        <Loader2 v-if="saving" class="w-3.5 h-3.5 mr-1.5 animate-spin" />
                        <Save v-else class="w-3.5 h-3.5 mr-1.5" />
                        保存通道
                    </Button>
                </div>
            </div>
        </Teleport>

        <SenderTestDialog :config="testing" @close="testing = null" />
    </div>
</template>
