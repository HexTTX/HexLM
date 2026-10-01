<script setup lang="ts">
// AppVersionPublishCard: the form that publishes a new version of a line; the parent owns the form.
import { AlertTriangle, Info, Loader2, Rocket } from 'lucide-vue-next';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Textarea } from '@/components/ui/textarea';
import { VERSION_PLATFORM_LABELS, VERSION_PLATFORMS, type PublishVersionField, type PublishVersionForm, type VersionPlatform } from '@/types/version';

defineProps<{
    form: PublishVersionForm;
    // The largest version code of the chosen platform; a new version must beat it.
    largestCode: number;
    // Whether the line has a code signing key; versions published without one are never offered.
    keyRegistered: boolean;
    publishing: boolean;
    invalidField: PublishVersionField | '';
}>();

const emit = defineEmits<{
    'update:field': [field: keyof PublishVersionForm, value: string];
    publish: [];
}>();

// Block with a fixed line height so both field headers are equally tall, hint or not.
const labelClass = 'block text-[10px] leading-4 font-bold text-muted-foreground uppercase tracking-wider';
const headerClass = 'flex h-4 items-center justify-between gap-2';
</script>

<template>
    <Card data-testid="app-version-publish-card" class="app-content-panel min-w-0 shadow-none border-muted/50 hover:border-primary/30 hover:shadow-md hover:shadow-primary/5 transition-all duration-200">
        <CardHeader class="pb-2">
            <CardTitle class="flex items-center text-lg font-bold">
                <Rocket class="mr-2 h-5 w-5 text-primary" /> 发布新版本
            </CardTitle>
        </CardHeader>
        <CardContent class="space-y-3 pt-1">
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
                        class="h-9 text-sm font-mono"
                        :aria-invalid="invalidField === 'version_number' || undefined"
                        :model-value="form.version_number"
                        @update:model-value="emit('update:field', 'version_number', String($event))"
                    />
                </div>
                <div class="min-w-0 space-y-1.5">
                    <div :class="headerClass">
                        <Label for="app-version-code-input" :class="labelClass">版本码 *</Label>
                        <span v-if="largestCode > 0" data-testid="app-version-code-hint" class="truncate text-[10px] leading-4 text-muted-foreground">须大于 {{ largestCode }}</span>
                    </div>
                    <Input
                        id="app-version-code-input"
                        data-testid="app-version-code-input"
                        type="number"
                        min="1"
                        step="1"
                        autocomplete="off"
                        class="h-9 text-sm font-mono"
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
                        <SelectTrigger data-testid="app-version-platform-select" aria-label="平台" class="h-9 w-full text-sm">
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
                        class="h-9 text-sm"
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
                        class="min-h-[76px] resize-y text-sm"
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

            <div class="flex justify-end">
                <Button
                    data-testid="app-version-publish"
                    class="h-9 px-4 text-xs font-bold shadow-md bg-primary hover:bg-primary/90 hover:shadow-lg hover:shadow-primary/20 sm:px-6"
                    :disabled="publishing"
                    @click="emit('publish')"
                >
                    <Loader2 v-if="publishing" class="mr-2 h-4 w-4 animate-spin" />
                    发布…
                </Button>
            </div>
        </CardContent>
    </Card>
</template>
