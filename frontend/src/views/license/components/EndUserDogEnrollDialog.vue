<script setup lang="ts">
// EndUserDogEnrollDialog: registers hardware keys, one at a time or a pasted batch; each dog opens a
// hardware-key identity of its own.
import { computed, reactive, ref, watch } from 'vue';
import { Loader2, Usb } from 'lucide-vue-next';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { Textarea } from '@/components/ui/textarea';
import { useToast } from '@/composables/useToast';
import { compactTabsListClass, compactTabsTriggerClass } from '@/layout/pageActions';
import api from '@/lib/axios';
import { dialogInputClass, dialogSelectTriggerClass, dialogTextareaClass } from '@/lib/dialogFormStyles';
import { DOG_KEY_VERSIONS, type DogKeyVersion } from '@/types/endUser';
import { getErrorMessage } from '@/utils/errors';

const MAX_DOGS = 200;

const props = withDefaults(defineProps<{
    open: boolean;
    appId: string | null;
    // False when the line does not serve hardware keys yet, so the dogs cannot sign in until it does.
    lineServesDogs?: boolean;
    // Where the dogs go: the user list by default, an organization's shared credentials there.
    endpoint?: string;
    description?: string;
}>(), {
    lineServesDogs: undefined,
    endpoint: '/license/users/dogs',
    description: '每只狗建一个硬件狗用户，公钥只用来验签',
});

const emit = defineEmits<{
    'update:open': [value: boolean];
    enrolled: [count: number];
}>();

interface DogRow {
    serial: string;
    key_ver: string;
    public_key: string;
}

interface Failure {
    line: number;
    serial: string;
    reason: string;
    text: string;
}

const toast = useToast();
const mode = ref<'single' | 'batch'>('single');
const single = reactive<{ serial: string; key_ver: DogKeyVersion; public_key: string }>({ serial: '', key_ver: 'ed25519', public_key: '' });
const batch = ref('');
const failures = ref<Failure[]>([]);
const submitting = ref(false);
const inputClass = ['h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass];

watch(() => props.open, open => {
    if (!open) return;
    mode.value = 'single';
    Object.assign(single, { serial: '', key_ver: 'ed25519', public_key: '' });
    batch.value = '';
    failures.value = [];
}, { immediate: true });

// Pasted lines: serial, algorithm and public key, separated by spaces, commas or tabs.
const parsed = computed(() => {
    const rows: Array<{ line: number; text: string; dog: DogRow | null }> = [];
    batch.value.split(/\r?\n/).forEach((text, index) => {
        if (!text.trim()) return;
        const parts = text.trim().split(/[\s,，]+/);
        const keyVer = normalizeKeyVer(parts[1] ?? '');
        rows.push({
            line: index + 1,
            text,
            dog: parts.length === 3 && keyVer ? { serial: parts[0]!, key_ver: keyVer, public_key: parts[2]! } : null,
        });
    });
    return rows;
});

function normalizeKeyVer(value: string): DogKeyVersion | '' {
    const key = value.toLowerCase().replace('-', '');
    return DOG_KEY_VERSIONS.some(item => item.value === key) ? key as DogKeyVersion : '';
}

function focusFirstField(event: Event) {
    event.preventDefault();
    document.getElementById('end-user-dog-serial')?.focus();
}

async function post(dogs: DogRow[]): Promise<{ created: Array<{ index: number; serial: string }>; failed: Array<{ index: number; serial: string; reason: string }> } | null> {
    try {
        return (await api.post(props.endpoint, { app_id: props.appId, dogs })).data;
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '登记失败，请稍后再试'));
        return null;
    }
}

async function submitSingle() {
    const dog: DogRow = { serial: single.serial.trim(), key_ver: single.key_ver, public_key: single.public_key.trim() };
    if (!dog.serial || !dog.public_key) {
        toast.warning('序列号与公钥都要填');
        return;
    }
    const result = await post([dog]);
    if (!result) return;
    const failed = result.failed[0];
    if (failed) {
        toast.warning(failed.reason);
        return;
    }
    toast.success(`已登记 ${result.created[0]?.serial ?? dog.serial}`);
    emit('enrolled', 1);
    emit('update:open', false);
}

async function submitBatch() {
    const rows = parsed.value;
    if (rows.length === 0) {
        toast.warning('先粘贴要登记的狗，每行一只');
        return;
    }
    if (rows.length > MAX_DOGS) {
        toast.warning(`一次最多登记 ${MAX_DOGS} 只`);
        return;
    }
    const sendable = rows.filter(row => row.dog);
    const local: Failure[] = rows.filter(row => !row.dog).map(row => ({ line: row.line, serial: row.text.trim().split(/[\s,，]+/)[0] ?? '', reason: '格式不对', text: row.text }));
    let created = 0;
    const remote: Failure[] = [];
    if (sendable.length > 0) {
        const result = await post(sendable.map(row => row.dog!));
        if (!result) return;
        created = result.created.length;
        for (const item of result.failed) {
            const row = sendable[item.index]!;
            remote.push({ line: row.line, serial: item.serial || row.dog!.serial, reason: item.reason, text: row.text });
        }
    }
    const left = [...local, ...remote].sort((a, b) => a.line - b.line);
    if (created > 0) emit('enrolled', created);
    if (left.length === 0) {
        toast.success(`已登记 ${created} 只硬件狗`);
        emit('update:open', false);
        return;
    }
    // Only the lines that failed stay, so they can be fixed and sent again.
    failures.value = left;
    batch.value = left.map(item => item.text).join('\n');
    if (created > 0) toast.success(`已登记 ${created} 只，${left.length} 只没登记上`);
}

async function submit() {
    if (submitting.value || !props.appId) return;
    submitting.value = true;
    try {
        await (mode.value === 'single' ? submitSingle() : submitBatch());
    } finally {
        submitting.value = false;
    }
}
</script>

<template>
    <Dialog v-if="open" :open="true" @update:open="value => { if (!submitting) emit('update:open', value); }">
        <DialogContent data-testid="end-user-dog-enroll-dialog" :show-close="false" class="max-w-[620px] sm:gap-2 sm:p-6" @open-auto-focus="focusFirstField">
            <!-- On phones the note that the line serves no dogs yet moves under the title, shortened. -->
            <DialogHeaderRow
                test-id="end-user-dog-enroll"
                :icon="Usb"
                title="登记硬件狗"
                :description="description"
                :phone-description="lineServesDogs === false ? '这条线还没开硬件狗登录' : ''"
            />
            <div data-testid="end-user-dog-enroll-body" class="space-y-3 sm:border-y sm:border-border/60 sm:py-2">
                <p v-if="lineServesDogs === false" data-testid="end-user-dog-enroll-line-hint" class="hidden text-xs text-warning sm:block">
                    这条线还没开硬件狗登录，登记后到应用配置里开启才能登录
                </p>
                <Tabs v-model="mode">
                    <TabsList data-testid="end-user-dog-enroll-tabs" :class="compactTabsListClass()">
                        <TabsTrigger value="single" data-testid="end-user-dog-enroll-tab-single" :class="compactTabsTriggerClass">逐只登记</TabsTrigger>
                        <TabsTrigger value="batch" data-testid="end-user-dog-enroll-tab-batch" :class="compactTabsTriggerClass">批量粘贴</TabsTrigger>
                    </TabsList>
                </Tabs>

                <div v-if="mode === 'single'" class="space-y-3">
                    <div class="grid gap-3 sm:grid-cols-2">
                        <div class="space-y-1.5">
                            <Label for="end-user-dog-serial" class="block text-xs font-bold opacity-70">序列号</Label>
                            <Input id="end-user-dog-serial" v-model="single.serial" data-testid="end-user-dog-serial" maxlength="64" placeholder="印在狗身上的号" :class="inputClass" />
                        </div>
                        <div class="space-y-1.5">
                            <Label id="end-user-dog-key-ver-label" class="block text-xs font-bold opacity-70">签名算法</Label>
                            <Select v-model="single.key_ver">
                                <SelectTrigger data-testid="end-user-dog-key-ver" :class="['h-9 w-full sm:h-8', dialogSelectTriggerClass]" aria-labelledby="end-user-dog-key-ver-label">
                                    <SelectValue />
                                </SelectTrigger>
                                <SelectContent>
                                    <SelectItem v-for="item in DOG_KEY_VERSIONS" :key="item.value" :value="item.value">{{ item.label }}</SelectItem>
                                </SelectContent>
                            </Select>
                        </div>
                    </div>
                    <div class="space-y-1.5">
                        <Label for="end-user-dog-public-key" class="block text-xs font-bold opacity-70">公钥</Label>
                        <Input id="end-user-dog-public-key" v-model="single.public_key" data-testid="end-user-dog-public-key" maxlength="130" placeholder="十六进制" :class="[...inputClass, 'font-mono']" />
                    </div>
                </div>

                <div v-else class="space-y-1.5">
                    <div class="flex items-center justify-between gap-2">
                        <Label for="end-user-dog-batch" class="block shrink-0 text-xs font-bold opacity-70">每行一只</Label>
                        <span data-testid="end-user-dog-batch-count" class="text-[10px] text-muted-foreground">识别到 {{ parsed.length }} 只</span>
                    </div>
                    <Textarea
                        id="end-user-dog-batch"
                        v-model="batch"
                        data-testid="end-user-dog-batch"
                        rows="7"
                        placeholder="序列号 算法 公钥"
                        :class="['min-h-32 w-full font-mono text-xs', dialogTextareaClass]"
                    />
                    <p class="text-[10px] text-muted-foreground">
                        <span class="sm:hidden">算法：ed25519、p256、sm2</span>
                        <span class="hidden sm:inline">空格、逗号或制表符分开；算法写 ed25519、p256 或 sm2，一次最多 200 只</span>
                    </p>
                    <ul v-if="failures.length" data-testid="end-user-dog-batch-failures" class="space-y-1 rounded-md border border-warning/40 bg-warning/10 p-2 text-xs">
                        <li v-for="item in failures" :key="item.line" data-testid="end-user-dog-batch-failure" class="flex min-w-0 gap-2">
                            <span class="shrink-0 text-muted-foreground">第 {{ item.line }} 行</span>
                            <span class="min-w-0 truncate font-mono">{{ item.serial || '—' }}</span>
                            <span class="ml-auto shrink-0 text-warning">{{ item.reason }}</span>
                        </li>
                    </ul>
                </div>
            </div>
            <DialogFooter>
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="emit('update:open', false)">取消</Button>
                <Button data-testid="end-user-dog-enroll-submit" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting || !appId" @click="submit">
                    <Loader2 v-if="submitting" class="w-4 h-4 mr-2 animate-spin" />
                    登记
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
