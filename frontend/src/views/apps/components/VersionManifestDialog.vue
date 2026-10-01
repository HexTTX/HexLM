<script setup lang="ts">
// VersionManifestDialog: hands in the signed manifest of a version. It shows the signing command for
// the version, checks the two files on the server as soon as both are chosen, and only then lets the
// owner hand them in, so what the manifest says can be compared first.
import { computed, reactive, ref, watch } from 'vue';
import { Copy, FileCheck2, FileUp, Loader2 } from 'lucide-vue-next';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Button, TooltipButton } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import { Label } from '@/components/ui/label';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import { bytesToBase64, signCommand, type AppVersion, type ManifestCheckResult } from '@/types/version';
import { getErrorMessage } from '@/utils/errors';
import { formatFileSize } from '@/utils/formatters';

const props = defineProps<{
    version: AppVersion | null;
}>();

const emit = defineEmits<{
    close: [];
    submitted: [version: AppVersion];
}>();

const toast = useToast();
const files = reactive<{ manifest: string; signature: string }>({ manifest: '', signature: '' });
// The names of the chosen files, shown on the pick buttons.
const names = reactive({ manifest: '', signature: '' });
const manifestInput = ref<HTMLInputElement | null>(null);
const signatureInput = ref<HTMLInputElement | null>(null);
const checked = ref<ManifestCheckResult | null>(null);
const checkError = ref('');
const checking = ref(false);
const submitting = ref(false);
const replacing = computed(() => Boolean(props.version?.download_url));
const command = computed(() => props.version ? signCommand(props.version) : '');
const pickClass = ['h-9 w-full min-w-0 justify-start rounded-md px-3 text-xs font-normal shadow-none sm:h-8', dialogInputClass];

watch(() => props.version?.version_id, () => {
    Object.assign(files, { manifest: '', signature: '' });
    Object.assign(names, { manifest: '', signature: '' });
    checked.value = null;
    checkError.value = '';
}, { immediate: true });

async function readBytes(event: Event, field: keyof typeof names): Promise<Uint8Array | null> {
    const file = (event.target as HTMLInputElement).files?.[0];
    names[field] = file?.name ?? '';
    return file ? new Uint8Array(await file.arrayBuffer()) : null;
}

async function chooseManifest(event: Event) {
    const bytes = await readBytes(event, 'manifest');
    files.manifest = bytes ? bytesToBase64(bytes) : '';
    void check();
}

// The signing tool writes the signature as base64 text; a raw 64-byte signature works as well.
async function chooseSignature(event: Event) {
    const bytes = await readBytes(event, 'signature');
    if (!bytes) files.signature = '';
    else if (bytes.length === 64) files.signature = bytesToBase64(bytes);
    else files.signature = new TextDecoder().decode(bytes).trim();
    void check();
}

let checkSeq = 0;
async function check() {
    checked.value = null;
    checkError.value = '';
    const version = props.version;
    if (!version || !files.manifest || !files.signature) return;
    const seq = ++checkSeq;
    checking.value = true;
    try {
        const response = await api.post<ManifestCheckResult>(`/apps/versions/${encodeURIComponent(version.version_id)}/manifest/check`, {
            manifest: files.manifest, manifest_sig: files.signature,
        });
        if (seq === checkSeq) checked.value = response.data;
    } catch (err: unknown) {
        if (seq === checkSeq) checkError.value = getErrorMessage(err, '清单验不过，请稍后再试');
    } finally {
        if (seq === checkSeq) checking.value = false;
    }
}

async function copyCommand() {
    try {
        await navigator.clipboard.writeText(command.value);
        toast.success('已复制签名命令');
    } catch {
        toast.error('复制失败，请手动选择命令');
    }
}

async function submit() {
    const version = props.version;
    if (!version || !checked.value || submitting.value) return;
    submitting.value = true;
    try {
        const response = await api.post<AppVersion>(`/apps/versions/${encodeURIComponent(version.version_id)}/manifest`, {
            manifest: files.manifest, manifest_sig: files.signature,
        });
        toast.success(`${replacing.value ? '已重交' : '已交'} ${version.version_number} 的清单`);
        emit('submitted', response.data);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '交清单失败，请稍后再试'));
    } finally {
        submitting.value = false;
    }
}

function focusFirstField(event: Event) {
    event.preventDefault();
    document.getElementById('version-manifest-file-pick')?.focus();
}
</script>

<template>
    <Dialog v-if="version" :open="true" @update:open="value => { if (!value && !submitting) emit('close'); }">
        <DialogContent data-testid="version-manifest-dialog" :show-close="false" class="max-w-[640px] sm:gap-2 sm:p-6" @open-auto-focus="focusFirstField">
            <DialogHeaderRow
                test-id="version-manifest"
                :icon="FileCheck2"
                :title="replacing ? '重交清单' : '交清单'"
                :description="`${version.version_number} 打包后用签名工具签好交上来`"
            />
            <div data-testid="version-manifest-body" class="space-y-3 sm:border-y sm:border-border/60 sm:py-2">
                <div class="space-y-1.5">
                    <div class="flex items-center justify-between gap-2">
                        <span class="text-xs font-bold opacity-70">签名命令</span>
                        <TooltipButton data-testid="version-manifest-copy-command" label="复制签名命令" variant="ghost" size="icon" class="h-8 w-8 text-muted-foreground hover:text-foreground" @click="copyCommand">
                            <Copy class="h-4 w-4" />
                        </TooltipButton>
                    </div>
                    <pre data-testid="version-manifest-command" class="max-h-28 overflow-auto whitespace-pre-wrap break-all rounded-md border border-border/60 bg-muted/30 px-3 py-2 font-mono text-[11px] leading-5 text-foreground">{{ command }}</pre>
                    <p class="truncate text-[11px] text-muted-foreground">
                        <span class="hidden sm:inline">补上下载直链与安装包；要限定最低起装版本码时加 -min</span>
                        <span class="sm:hidden">补上下载直链与安装包</span>
                    </p>
                </div>
                <div class="grid gap-3 sm:grid-cols-2">
                    <div class="space-y-1.5">
                        <Label for="version-manifest-file-pick" class="block text-xs font-bold opacity-70">清单（.json）</Label>
                        <input ref="manifestInput" data-testid="version-manifest-file" type="file" class="hidden" accept=".json,application/json" @change="chooseManifest" />
                        <Button id="version-manifest-file-pick" data-testid="version-manifest-file-pick" type="button" variant="outline" :class="pickClass" @click="manifestInput?.click()">
                            <FileUp class="mr-2 h-3.5 w-3.5 shrink-0 text-muted-foreground" />
                            <span :class="['truncate', names.manifest ? 'font-mono text-foreground' : 'text-muted-foreground']">{{ names.manifest || '选择清单文件' }}</span>
                        </Button>
                    </div>
                    <div class="space-y-1.5">
                        <Label for="version-manifest-sig-pick" class="block text-xs font-bold opacity-70">签名（.sig）</Label>
                        <input ref="signatureInput" data-testid="version-manifest-sig" type="file" class="hidden" accept=".sig" @change="chooseSignature" />
                        <Button id="version-manifest-sig-pick" data-testid="version-manifest-sig-pick" type="button" variant="outline" :class="pickClass" @click="signatureInput?.click()">
                            <FileUp class="mr-2 h-3.5 w-3.5 shrink-0 text-muted-foreground" />
                            <span :class="['truncate', names.signature ? 'font-mono text-foreground' : 'text-muted-foreground']">{{ names.signature || '选择签名文件' }}</span>
                        </Button>
                    </div>
                </div>
                <p v-if="checking" data-testid="version-manifest-checking" class="flex items-center text-xs text-muted-foreground">
                    <Loader2 class="mr-1.5 h-3.5 w-3.5 animate-spin" /> 正在验清单…
                </p>
                <p v-else-if="checkError" data-testid="version-manifest-error" class="text-xs text-destructive">{{ checkError }}</p>
                <dl v-else-if="checked" data-testid="version-manifest-checked" class="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1.5 rounded-md border border-success/40 bg-success/5 px-3 py-2 text-xs">
                    <dt class="text-muted-foreground">下载直链</dt>
                    <dd class="min-w-0 truncate font-mono">{{ checked.download_url }}</dd>
                    <dt class="text-muted-foreground">大小</dt>
                    <dd class="font-mono">{{ formatFileSize(checked.size_bytes) }}</dd>
                    <dt class="text-muted-foreground">摘要</dt>
                    <dd class="min-w-0 truncate font-mono">{{ checked.digest }}</dd>
                    <dt class="text-muted-foreground">最低起装</dt>
                    <dd class="font-mono">{{ checked.min_version_code > 0 ? `版本码 ${checked.min_version_code}` : '不限' }}</dd>
                </dl>
            </div>
            <DialogFooter>
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="emit('close')">取消</Button>
                <Button data-testid="version-manifest-submit" class="sm:h-8 sm:px-3 sm:py-0" :disabled="!checked || submitting" @click="submit">
                    <Loader2 v-if="submitting" class="w-4 h-4 mr-2 animate-spin" />
                    {{ replacing ? '重交清单' : '交清单' }}
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
