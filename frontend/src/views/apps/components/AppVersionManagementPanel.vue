<script setup lang="ts">
// AppVersionManagementPanel: the 版本管理 tab; keeps the line's code signing key and publishes, revokes
// and deletes its versions, which take their signed manifests on their rows.
import { computed, reactive, ref, watch } from 'vue';
import { useClipboard } from '@vueuse/core';
import { Ban, Rocket, Trash2 } from 'lucide-vue-next';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import {
    largestVersionCode,
    MAX_VERSION_CODE,
    platformLabel,
    VERSION_NUMBER_PATTERN,
    type AppVersion,
    type CodeSignKeyResult,
    type PublishVersionField,
    type PublishVersionForm,
    type RevokeVersionResult,
    type VersionListResult,
} from '@/types/version';
import { getErrorMessage } from '@/utils/errors';
import AppCodeSignCard from './AppCodeSignCard.vue';
import AppVersionListCard from './AppVersionListCard.vue';
import AppVersionPublishDialog from './AppVersionPublishDialog.vue';
import CodeSignKeyDialog from './CodeSignKeyDialog.vue';
import VersionManifestDialog from './VersionManifestDialog.vue';

const props = defineProps<{
    appId: string;
}>();

const toast = useToast();
const { copy } = useClipboard();

const versions = ref<AppVersion[]>([]);
const loading = ref(false);
const loadError = ref('');
const busyId = ref('');
let loadSeq = 0;

const emptyForm = (): PublishVersionForm => ({ version_number: '', version_code: '', platform: 'all', title: '', notes: '' });
const form = reactive<PublishVersionForm>(emptyForm());
const invalidField = ref<PublishVersionField | ''>('');
const publishing = ref(false);
const publishDialogOpen = ref(false);
const publishConfirmOpen = ref(false);

const lineFingerprint = ref('');
const keyDialogOpen = ref(false);
const keySubmitting = ref(false);
const manifestTarget = ref<AppVersion | null>(null);

const revokeTarget = ref<AppVersion | null>(null);
const revokeConfirmText = ref('');
const deleteTarget = ref<AppVersion | null>(null);

const largestCode = computed(() => largestVersionCode(versions.value, form.platform));
const revokeBlocked = computed(() => !revokeTarget.value || revokeConfirmText.value.trim() !== revokeTarget.value.version_number);

async function loadVersions() {
    const appId = props.appId;
    const seq = ++loadSeq;
    loading.value = true;
    try {
        const response = await api.get<VersionListResult>(`/apps/${encodeURIComponent(appId)}/versions`);
        if (seq !== loadSeq) return;
        versions.value = response.data.items ?? [];
        lineFingerprint.value = response.data.code_sign_fp ?? '';
        loadError.value = '';
    } catch (err: unknown) {
        if (seq !== loadSeq) return;
        loadError.value = getErrorMessage(err, '版本列表加载失败，请稍后重试');
    } finally {
        if (seq === loadSeq) loading.value = false;
    }
}

// The code field follows "largest + 1" until the owner types a code of their own.
let lastSuggestedCode = '';

// Another line starts from an empty list and a clean form.
watch(() => props.appId, () => {
    versions.value = [];
    lineFingerprint.value = '';
    manifestTarget.value = null;
    publishDialogOpen.value = false;
    publishConfirmOpen.value = false;
    loadError.value = '';
    Object.assign(form, emptyForm(), { version_code: '1' });
    lastSuggestedCode = '1';
    invalidField.value = '';
    void loadVersions();
}, { immediate: true });

watch(largestCode, largest => {
    const suggestion = String(largest + 1);
    if (form.version_code === '' || form.version_code === lastSuggestedCode) {
        form.version_code = suggestion;
    }
    lastSuggestedCode = suggestion;
}, { immediate: true });

function updateField(field: keyof PublishVersionForm, value: string) {
    if (field === 'platform') {
        form.platform = value as PublishVersionForm['platform'];
    } else {
        form[field] = value;
    }
    if (field === invalidField.value) invalidField.value = '';
}

function rejectField(field: PublishVersionField, message: string) {
    invalidField.value = field;
    toast.warning(message);
}

function openPublishDialog() {
    invalidField.value = '';
    publishDialogOpen.value = true;
}

function requestPublish() {
    if (publishing.value) return;
    const number = form.version_number.trim();
    const code = Number(form.version_code);
    if (!number) return rejectField('version_number', '请输入版本号');
    if (number.length > 50 || !VERSION_NUMBER_PATTERN.test(number)) return rejectField('version_number', '版本号须为语义化版本，如 1.0.0');
    if (!Number.isInteger(code) || code < 1 || code > MAX_VERSION_CODE) return rejectField('version_code', `版本码须为 1 到 ${MAX_VERSION_CODE} 之间的整数`);
    if (code <= largestCode.value) return rejectField('version_code', `版本码须大于 ${largestCode.value}，否则不会被识别为升级`);
    invalidField.value = '';
    publishConfirmOpen.value = true;
}

function insertVersion(version: AppVersion) {
    versions.value = [version, ...versions.value.filter(item => item.version_id !== version.version_id)]
        .sort((a, b) => b.version_code - a.version_code);
}

async function confirmPublish() {
    if (publishing.value) return;
    publishing.value = true;
    try {
        const response = await api.post<AppVersion>(`/apps/${encodeURIComponent(props.appId)}/versions`, {
            version_number: form.version_number.trim(),
            version_code: Number(form.version_code),
            platform: form.platform,
            title: form.title.trim(),
            notes: form.notes.trim(),
        });
        insertVersion(response.data);
        toast.success(`已发布 ${response.data.version_number}，可在列表里复制公钥`);
        publishConfirmOpen.value = false;
        publishDialogOpen.value = false;
        Object.assign(form, { ...emptyForm(), version_code: form.version_code });
        lastSuggestedCode = form.version_code;
    } catch (err: unknown) {
        const message = getErrorMessage(err, '发布失败，请稍后再试');
        publishConfirmOpen.value = false;
        if (message.includes('版本号')) invalidField.value = 'version_number';
        else if (message.includes('版本码')) invalidField.value = 'version_code';
        toast.error(message);
    } finally {
        publishing.value = false;
    }
}

function copyText(text: string, label: string) {
    if (!text) {
        toast.warning('内容为空');
        return;
    }
    void copy(text);
    toast.success(`已复制${label}`);
}

async function submitKey(payload: { public_key: string; confirm: string }) {
    if (keySubmitting.value) return;
    const replacing = lineFingerprint.value !== '';
    keySubmitting.value = true;
    try {
        const response = await api.put<CodeSignKeyResult>(`/apps/${encodeURIComponent(props.appId)}/code-sign-key`, payload);
        lineFingerprint.value = response.data.code_sign_fp;
        toast.success(replacing ? '已更换代码签名公钥' : '已登记代码签名公钥');
        keyDialogOpen.value = false;
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '保存失败，请稍后再试'));
    } finally {
        keySubmitting.value = false;
    }
}

function manifestSubmitted(version: AppVersion) {
    versions.value = versions.value.map(item => item.version_id === version.version_id ? version : item);
    manifestTarget.value = null;
}

function requestRevoke(version: AppVersion) {
    if (busyId.value) return;
    revokeConfirmText.value = '';
    revokeTarget.value = version;
}

async function confirmRevoke() {
    const target = revokeTarget.value;
    if (!target || revokeBlocked.value || busyId.value) return;
    busyId.value = target.version_id;
    try {
        const response = await api.post<RevokeVersionResult>(`/apps/versions/${encodeURIComponent(target.version_id)}/revoke`);
        versions.value = versions.value.map(item => item.version_id === target.version_id ? response.data.version : item);
        toast.success(`已吊销 ${target.version_number}，结束在线会话 ${response.data.ended_sessions} 个`);
        revokeTarget.value = null;
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '吊销失败，请稍后再试'));
    } finally {
        busyId.value = '';
    }
}

function requestDelete(version: AppVersion) {
    if (busyId.value) return;
    deleteTarget.value = version;
}

async function confirmDelete() {
    const target = deleteTarget.value;
    if (!target || busyId.value) return;
    busyId.value = target.version_id;
    try {
        await api.delete(`/apps/versions/${encodeURIComponent(target.version_id)}`);
        versions.value = versions.value.filter(item => item.version_id !== target.version_id);
        toast.deleted(`版本 ${target.version_number} 已删除`);
        deleteTarget.value = null;
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '删除失败，请稍后再试'));
    } finally {
        busyId.value = '';
    }
}
</script>

<template>
    <!-- Compact code signing strip on top; full-width version list below; publishing opens in a dialog. -->
    <div data-testid="app-version-layout" class="space-y-4">
        <AppCodeSignCard
            :fingerprint="lineFingerprint"
            :loading="loading && versions.length === 0"
            @edit="keyDialogOpen = true"
        />
        <AppVersionListCard
            :versions="versions"
            :loading="loading"
            :load-error="loadError"
            :busy-id="busyId"
            :line-fingerprint="lineFingerprint"
            @retry="loadVersions"
            @publish="openPublishDialog"
            @copy-public-key="version => copyText(version.public_key, '公钥')"
            @copy-version-id="version => copyText(version.version_id, '版本 ID')"
            @revoke="requestRevoke"
            @delete="requestDelete"
            @manifest="version => manifestTarget = version"
        />
    </div>

    <AppVersionPublishDialog
        v-model:open="publishDialogOpen"
        :form="form"
        :largest-code="largestCode"
        :key-registered="lineFingerprint !== ''"
        :publishing="publishing"
        :invalid-field="invalidField"
        @update:field="updateField"
        @publish="requestPublish"
    />

    <CodeSignKeyDialog
        v-model:open="keyDialogOpen"
        :current-fingerprint="lineFingerprint"
        :submitting="keySubmitting"
        @submit="submitKey"
    />

    <VersionManifestDialog
        :version="manifestTarget"
        @close="manifestTarget = null"
        @submitted="manifestSubmitted"
    />

    <ActionConfirmDialog
        :open="publishConfirmOpen"
        title="发布版本"
        description="核对以下信息，发布后不能修改"
        notice="发布时生成这个版本的密钥对，终端嵌入列表里复制的公钥后即可登录。"
        notice-short="发布时生成密钥对，嵌入公钥即可登录"
        confirm-text="发布"
        :icon="Rocket"
        icon-class="text-primary"
        :is-processing="publishing"
        data-test-id="app-version-publish-confirm"
        @update:open="open => { if (!open && !publishing) publishConfirmOpen = false; }"
        @confirm="confirmPublish"
    >
        <template #body>
            <dl data-testid="app-version-publish-summary" class="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1.5 text-sm">
                <dt class="text-muted-foreground">版本号</dt>
                <dd class="min-w-0 truncate font-mono">{{ form.version_number.trim() }}</dd>
                <dt class="text-muted-foreground">版本码</dt>
                <dd class="font-mono">{{ form.version_code }}</dd>
                <dt class="text-muted-foreground">平台</dt>
                <dd>{{ platformLabel(form.platform) }}</dd>
                <template v-if="form.title.trim()">
                    <dt class="text-muted-foreground">标题</dt>
                    <dd class="min-w-0 truncate">{{ form.title.trim() }}</dd>
                </template>
            </dl>
        </template>
    </ActionConfirmDialog>

    <ActionConfirmDialog
        v-if="revokeTarget"
        :open="true"
        title="吊销版本"
        :description="`版本 ${revokeTarget.version_number}（${revokeTarget.version_id}）`"
        notice="该版本的在线会话立即作废，新登录被拒；不可恢复。"
        notice-short="会话立即作废、新登录被拒，不可恢复"
        confirm-text="吊销"
        confirm-variant="destructive"
        :icon="Ban"
        icon-class="text-destructive"
        :is-processing="busyId === revokeTarget.version_id"
        :confirm-disabled="revokeBlocked"
        data-test-id="app-version-revoke-confirm"
        @update:open="open => { if (!open && !busyId) revokeTarget = null; }"
        @confirm="confirmRevoke"
    >
        <template #body>
            <div class="space-y-1.5">
                <Label for="app-version-revoke-input" class="block text-xs font-bold opacity-70">输入版本号确认吊销</Label>
                <p class="select-all break-all font-mono text-xs text-muted-foreground">{{ revokeTarget.version_number }}</p>
                <Input
                    id="app-version-revoke-input"
                    v-model="revokeConfirmText"
                    data-testid="app-version-revoke-input"
                    autocomplete="off"
                    :class="['h-9 w-full min-w-0 rounded-md font-mono', dialogInputClass]"
                />
            </div>
        </template>
    </ActionConfirmDialog>

    <ActionConfirmDialog
        v-if="deleteTarget"
        :open="true"
        title="删除版本"
        :description="`版本 ${deleteTarget.version_number}（${deleteTarget.version_id}）`"
        notice="删除后，仍在用这个版本的客户端收不到升级提示；平时建议只吊销。"
        notice-short="删除后旧客户端收不到升级提示"
        confirm-text="删除"
        confirm-variant="destructive"
        :icon="Trash2"
        icon-class="text-destructive"
        :is-processing="busyId === deleteTarget.version_id"
        data-test-id="app-version-delete-confirm"
        @update:open="open => { if (!open && !busyId) deleteTarget = null; }"
        @confirm="confirmDelete"
    />
</template>
