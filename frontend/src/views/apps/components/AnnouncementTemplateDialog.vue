/******************************************************************************
 *  File: frontend/src/views/apps/components/AnnouncementTemplateDialog.vue
 *  Description: Vue component AnnouncementTemplateDialog for AnnouncementTemplateDialog, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

<script setup lang="ts">
import { Button } from '@/components/ui/button';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Dialog, DialogContent } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { dialogInputClass, dialogSelectTriggerClass } from '@/lib/dialogFormStyles';
import { CheckCircle2, MessageSquare } from 'lucide-vue-next';

interface AnnouncementTemplate {
    name: string;
    title: string;
    content: string;
    category: 'system' | 'user';
}

interface Props {
    open: boolean;
    template: AnnouncementTemplate | null;
    params: Record<string, string>;
    previewContent: string;
    durationOptions: string[];
}

interface Emits {
    (e: 'update:open', value: boolean): void;
    (e: 'update:params', value: Record<string, string>): void;
    (e: 'apply'): void;
}

const props = defineProps<Props>();
const emit = defineEmits<Emits>();

const getParamType = (key: string): 'date' | 'time' | 'duration' | 'text' => {
    if (key.includes('日期')) return 'date';
    if (key.includes('时间') && !key.includes('时长')) return 'time';
    if (key.includes('时长') || key.includes('持续时间')) return 'duration';
    return 'text';
};

const updateParam = (key: string, value: unknown) => {
    emit('update:params', {
        ...props.params,
        [key]: String(value ?? ''),
    });
};

const paramInputId = (key: string) => `announcement-param-${key}`;
</script>

<template>
    <Dialog :open="props.open" @update:open="emit('update:open', $event)">
        <DialogContent :show-close="false" class="max-w-[620px]">
            <DialogHeaderRow
                test-id="announcement-template"
                :icon="MessageSquare"
                :title="`${props.template?.name ?? ''} - 参数配置`"
                description="填写模板参数并预览公告内容"
                class="pr-1"
            />

            <div class="max-h-[72vh] space-y-3 overflow-y-auto py-2 pr-1">
                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 text-sm text-muted-foreground">
                    <div class="mb-1 font-medium">公告标题：</div>
                    <div class="text-foreground">{{ props.template?.title }}</div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary">
                        模板标题
                    </span>
                </div>

                <div v-if="Object.keys(props.params).length > 0" class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 space-y-3">
                    <div v-for="(_, key) in props.params" :key="key" class="space-y-1.5">
                        <Label :for="paramInputId(key)" class="text-sm">{{ key }}</Label>

                        <div v-if="getParamType(key) === 'date'" class="flex gap-2">
                            <Input
                                :id="paramInputId(key)"
                                :model-value="props.params[key]"
                                :placeholder="`请选择${key}`"
                                :class="['h-9 flex-1 rounded-md sm:h-8', dialogInputClass]"
                                readonly
                                @update:model-value="updateParam(key, $event)"
                            />
                            <input
                                :id="`${paramInputId(key)}-date`"
                                type="date"
                                :aria-label="`${key}日期`"
                                :class="['h-9 px-3 rounded-md cursor-pointer sm:h-8', dialogInputClass]"
                                @change="updateParam(key, ($event.target as HTMLInputElement).value)"
                            />
                        </div>

                        <div v-else-if="getParamType(key) === 'time'" class="flex gap-2">
                            <Input
                                :id="paramInputId(key)"
                                :model-value="props.params[key]"
                                :placeholder="`请选择${key}`"
                                :class="['h-9 flex-1 rounded-md sm:h-8', dialogInputClass]"
                                readonly
                                @update:model-value="updateParam(key, $event)"
                            />
                            <input
                                :id="`${paramInputId(key)}-time`"
                                type="time"
                                :aria-label="`${key}时间`"
                                :class="['h-9 px-3 rounded-md cursor-pointer sm:h-8', dialogInputClass]"
                                @change="updateParam(key, ($event.target as HTMLInputElement).value)"
                            />
                        </div>

                        <div v-else-if="getParamType(key) === 'duration'" class="flex gap-2">
                            <Input
                                :id="paramInputId(key)"
                                :model-value="props.params[key]"
                                :placeholder="`请选择${key}`"
                                :class="['h-9 flex-1 rounded-md sm:h-8', dialogInputClass]"
                                readonly
                                @update:model-value="updateParam(key, $event)"
                            />
                            <Select :aria-label="key" :model-value="props.params[key]" @update:model-value="updateParam(key, $event)">
                                <SelectTrigger :aria-label="key" :class="['w-32 h-9 sm:h-8 sm:py-0', dialogSelectTriggerClass]">
                                    <SelectValue placeholder="选择" />
                                </SelectTrigger>
                                <SelectContent>
                                    <SelectItem v-for="opt in props.durationOptions" :key="opt" :value="opt">
                                        {{ opt }}
                                    </SelectItem>
                                </SelectContent>
                            </Select>
                        </div>

                        <Input
                            v-else
                            :id="paramInputId(key)"
                            :model-value="props.params[key]"
                            :placeholder="`请输入${key}`"
                            :class="['h-9 rounded-md sm:h-8', dialogInputClass]"
                            @update:model-value="updateParam(key, $event)"
                        />
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 !mt-0 inline-flex items-center rounded-md bg-cyan-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-cyan-600 dark:text-cyan-400">
                        参数配置
                    </span>
                </div>

                <div class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-9">
                    <div class="rounded-lg border border-border/50 bg-background/70 p-3 text-sm text-muted-foreground max-h-40 overflow-auto whitespace-pre-line">
                        {{ props.previewContent }}
                    </div>
                    <span class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-amber-500/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-amber-600 dark:text-amber-400">
                        内容预览
                    </span>
                </div>
            </div>

            <div class="flex flex-row-reverse justify-start gap-2 mt-4 sm:flex-row sm:justify-end">
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" @click="emit('update:open', false)">取消</Button>
                <Button class="sm:h-8 sm:px-3 sm:py-0" @click="emit('apply')">
                    <CheckCircle2 class="w-4 h-4 mr-1" />
                    应用模板
                </Button>
            </div>
        </DialogContent>
    </Dialog>
</template>
