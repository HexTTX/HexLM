<script setup lang="ts">
// AppVersionPublishDialog: modal form for publishing a new version of the current line.
import { AlertTriangle, Info, Loader2, Rocket } from 'lucide-vue-next';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Textarea } from '@/components/ui/textarea';
import { dialogInputClass, dialogSelectTriggerClass, dialogTextareaClass } from '@/lib/dialogFormStyles';
import {
    VERSION_PLATFORM_LABELS,
    VERSION_PLATFORMS,
    type PublishVersionField,
    type PublishVersionForm,
    type VersionPlatform,
} from '@/types/version';

defineProps<{
    open: boolean;
    form: PublishVersionForm;
    largestCode: number;
    keyRegistered: boolean;
    publishing: boolean;
    invalidField: PublishVersionField | '';
}>();

const emit = defineEmits<{
    'update:open': [value: boolean];
    'update:field': [field: keyof PublishVersionForm, value: string];
    publish: [];
}>();

const labelClass = 'block text-xs font-medium text-muted-foreground';
const headerClass = 'flex h-4 items-center justify-between gap-2';
const fieldInputClass = ['app-control-panel h-9 w-full min-w-0 rounded-md text-sm sm:h-8', dialogInputClass];
const fieldSelectClass = ['app-control-panel h-9 w-full min-w-0 rounded-md text-sm sm:h-8', dialogSelectTriggerClass];
const fieldTextareaClass = ['app-control-panel min-h-[76px] resize-y rounded-md text-sm', dialogTextareaClass];

function focusFirstField(event: Event) {
    event.preventDefault();
    document.getElementById('app-version-number-input')?.focus();
}
</script>

<template>
    <Dialog v-if="open" :open="true" @update:open="value => { if (!publishing) emit('update:open', value); }">
        <DialogContent
            data-testid="app-version-publish-dialog"
            :show-close="false"
            class="max-w-[560px] sm:gap-2 sm:p-6"
            @open-auto-focus="focusFirstField"
        >
            <DialogHeaderRow
                test-id="app-version-publish"
                :icon="Rocket"
                title="发布新版"
                description="发布后版本号与版本码不可修改"
            />
            <div data-testid="app-version-publish-body" class="space-y-3 sm:border-y sm:border-border/60 sm:py-3">
                <div data-testid="app-version-publish-fields" class="grid grid-cols-1 gap-3 sm:grid-cols-2">
                    <div class="min-w-0 space-y-1.5">
                        <div :class="headerClass">
                            <Label for="app-version-number-input" :class="labelClass">版本号 *</Label>
                        </div>
                        <Input
                            id="app-version-number-input"
                            data-testid="app-version-number-input"
                            placeholder="1.0.0"
                            autocomplete="off"
                            :class="[fieldInputClass, 'font-mono']"
                            :aria-invalid="invalidField === 'version_number' || undefined"
                            :model-value="form.version_number"
                            @update:model-value="emit('update:field', 'version_number', String($event))"
                        />
                    </div>
                    <div class="min-w-0 space-y-1.5">
                        <div :class="headerClass">
                            <Label for="app-version-code-input" :class="labelClass">版本码 *</Label>
                            <span v-if="largestCode > 0" data-testid="app-version-code-hint" class="truncate text-[11px] leading-4 text-muted-foreground">须大于 {{ largestCode }}</span>
                        </div>
                        <Input
                            id="app-version-code-input"
                            data-testid="app-version-code-input"
                            type="number"
                            min="1"
                            step="1"
                            autocomplete="off"
                            :class="[fieldInputClass, 'font-mono']"
                            :aria-invalid="invalidField === 'version_code' || undefined"
                            :model-value="form.version_code"
                            @update:model-value="emit('update:field', 'version_code', String($event))"
                        />
                    </div>
                    <div class="min-w-0 space-y-1.5">
                        <div :class="headerClass">
                            <span :class="labelClass">平台</span>
                        </div>
                        <Select :model-value="form.platform" @update:model-value="value => emit('update:field', 'platform', String(value as VersionPlatform))">
                            <SelectTrigger data-testid="app-version-platform-select" aria-label="平台" :class="fieldSelectClass">
                                <SelectValue />
                            </SelectTrigger>
                            <SelectContent>
                                <SelectItem v-for="platform in VERSION_PLATFORMS" :key="platform" :value="platform">{{ VERSION_PLATFORM_LABELS[platform] }}</SelectItem>
                            </SelectContent>
                        </Select>
                    </div>
                    <div class="min-w-0 space-y-1.5">
                        <div :class="headerClass">
                            <Label for="app-version-title-input" :class="labelClass">标题</Label>
                        </div>
                        <Input
                            id="app-version-title-input"
                            data-testid="app-version-title-input"
                            maxlength="200"
                            placeholder="选填"
                            autocomplete="off"
                            :class="fieldInputClass"
                            :model-value="form.title"
                            @update:model-value="emit('update:field', 'title', String($event))"
                        />
                    </div>
                    <div class="min-w-0 space-y-1.5 sm:col-span-2">
                        <div :class="headerClass">
                            <Label for="app-version-notes-input" :class="labelClass">更新说明</Label>
                        </div>
                        <Textarea
                            id="app-version-notes-input"
                            data-testid="app-version-notes-input"
                            rows="3"
                            maxlength="10000"
                            placeholder="选填，纯文本显示"
                            :class="fieldTextareaClass"
                            :model-value="form.notes"
                            @update:model-value="emit('update:field', 'notes', String($event))"
                        />
                    </div>
                </div>

                <div v-if="keyRegistered" data-testid="app-version-manifest-notice" class="flex items-start gap-2 rounded-md border border-dashed border-border/70 bg-muted/20 px-3 py-2 text-xs text-muted-foreground">
                    <Info class="mt-0.5 h-3.5 w-3.5 shrink-0 text-primary" />
                    <span class="hidden sm:inline">发布后打包、签清单，再到版本行上交清单；交过清单的版本才推送。</span>
                    <span data-testid="app-version-manifest-notice-short" class="sm:hidden">发布后签清单再交，交过才推送</span>
                </div>
                <div v-else data-testid="app-version-manifest-notice" data-key-missing="true" class="flex items-start gap-2 rounded-md border border-dashed border-warning/50 bg-warning/5 px-3 py-2 text-xs text-warning">
                    <AlertTriangle class="mt-0.5 h-3.5 w-3.5 shrink-0" />
                    <span class="hidden sm:inline">还没登记代码签名公钥：这时发的版本收不到升级推送。</span>
                    <span data-testid="app-version-manifest-notice-short" class="sm:hidden">未登记公钥，这时发的收不到推送</span>
                </div>
            </div>
            <DialogFooter>
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="publishing" @click="emit('update:open', false)">取消</Button>
                <Button
                    data-testid="app-version-publish"
                    class="sm:h-8 sm:px-4 sm:py-0"
                    :disabled="publishing"
                    @click="emit('publish')"
                >
                    <Loader2 v-if="publishing" class="mr-2 h-4 w-4 animate-spin" />
                    发布新版
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
