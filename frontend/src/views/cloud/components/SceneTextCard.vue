<script setup lang="ts">
// SceneTextCard: the owner's text for one scene the server sends on its own, edited in place with
// its placeholders and a preview of what goes out; saved on its own. A scene that must be said has
// no switch and falls back to its neutral sentence when left blank.
import { computed, nextTick, ref, watch } from 'vue';
import { Loader2 } from 'lucide-vue-next';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Label } from '@/components/ui/label';
import { Switch } from '@/components/ui/switch';
import { Textarea } from '@/components/ui/textarea';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { dialogTextareaClass } from '@/lib/dialogFormStyles';
import { PUSH_CONTENT_MAX, renderSceneSample, type SceneDefinition, type SceneText } from '@/types/push';
import { getErrorMessage } from '@/utils/errors';

const props = defineProps<{
    definition: SceneDefinition;
    appId: string;
    text: SceneText | null;
}>();

const emit = defineEmits<{
    saved: [text: SceneText];
}>();

const toast = useToast();
const enabled = ref(false);
const content = ref('');
const saving = ref(false);
const editor = ref<HTMLElement | null>(null);

const mandatory = computed(() => Boolean(props.definition.defaultText));
// Test ids and field ids name the scene and, for the appeal result, the verdict.
const key = computed(() => (props.definition.variant ? `${props.definition.scene}-${props.definition.variant}` : props.definition.scene));
const saved = computed(() => ({ enabled: mandatory.value || (props.text?.enabled ?? false), content: props.text?.content ?? '' }));
const blank = computed(() => content.value.trim() === '');
const dirty = computed(() => enabled.value !== saved.value.enabled || content.value !== saved.value.content);
const preview = computed(() => renderSceneSample(props.definition.scene, blank.value ? props.definition.defaultText ?? '' : content.value));

watch(saved, value => {
    enabled.value = value.enabled;
    content.value = value.content;
}, { immediate: true });

// A marketing scene cannot be on without a body, so clearing the body turns it off.
watch(blank, isBlank => {
    if (isBlank && !mandatory.value) enabled.value = false;
});

function textarea(): HTMLTextAreaElement | null {
    return editor.value?.querySelector('textarea') ?? null;
}

// Puts the placeholder where the caret was and the caret right after it, once the textarea shows
// the new text.
async function insert(placeholder: string) {
    const element = textarea();
    const start = element?.selectionStart ?? content.value.length;
    const end = element?.selectionEnd ?? content.value.length;
    content.value = content.value.slice(0, start) + placeholder + content.value.slice(end);
    await nextTick();
    element?.focus();
    element?.setSelectionRange(start + placeholder.length, start + placeholder.length);
}

function fillExample() {
    content.value = props.definition.example;
}

async function save() {
    if (saving.value || !dirty.value) return;
    saving.value = true;
    try {
        const response = await api.put(`/cloud/scene-texts/${props.definition.scene}`, { app_id: props.appId, variant: props.definition.variant ?? '', enabled: enabled.value, content: content.value });
        const removed = mandatory.value ? `已恢复${props.definition.title}的默认文案` : `已删除${props.definition.title}的文案`;
        toast.success(blank.value ? removed : `已保存${props.definition.title}`);
        emit('saved', response.data);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '保存失败，请稍后再试'));
    } finally {
        saving.value = false;
    }
}
</script>

<template>
    <Card :data-testid="`scene-text-${key}`" class="app-content-panel shadow-none border-muted">
        <CardContent class="space-y-3 p-4">
            <div class="flex items-center justify-between gap-3">
                <template v-if="mandatory">
                    <p class="text-sm font-semibold">{{ definition.title }}</p>
                    <Badge :data-testid="`scene-text-${key}-mandatory`" variant="outline" class="h-5 border-primary/30 text-[10px] text-primary">必发</Badge>
                </template>
                <template v-else>
                    <Label :for="`scene-text-${key}-switch`" class="text-sm font-semibold">{{ definition.title }}</Label>
                    <Switch
                        :id="`scene-text-${key}-switch`"
                        v-model="enabled"
                        :data-testid="`scene-text-${key}-enabled`"
                        :disabled="blank || saving"
                    />
                </template>
            </div>
            <p :data-testid="`scene-text-${key}-rule`" class="text-xs text-muted-foreground">
                <span class="hidden sm:inline">{{ definition.rule }}</span>
                <span class="sm:hidden">{{ definition.ruleShort }}</span>
            </p>
            <div class="flex flex-wrap items-center gap-2">
                <button
                    v-for="placeholder in definition.placeholders"
                    :key="placeholder"
                    type="button"
                    :data-testid="`scene-text-${key}-slot`"
                    class="rounded-md border border-primary/30 bg-primary/5 px-2 py-0.5 font-mono text-xs text-primary hover:bg-primary/10"
                    @click="insert(placeholder)"
                >{{ placeholder }}</button>
                <Button :data-testid="`scene-text-${key}-example`" variant="ghost" size="sm" class="ml-auto h-7 px-2 text-xs" @click="fillExample">填入示例</Button>
            </div>
            <div ref="editor" class="space-y-1.5">
                <div class="flex items-center justify-between gap-2">
                    <Label :for="`scene-text-${key}-content`" class="block text-xs font-bold opacity-70">正文</Label>
                    <span class="text-[10px] text-muted-foreground">{{ content.length }} / {{ PUSH_CONTENT_MAX }}</span>
                </div>
                <Textarea
                    :id="`scene-text-${key}-content`"
                    v-model="content"
                    :data-testid="`scene-text-${key}-content`"
                    rows="4"
                    :maxlength="PUSH_CONTENT_MAX"
                    :placeholder="definition.defaultText ?? '写好并打开开关才会发'"
                    :class="['min-h-24 w-full text-sm', dialogTextareaClass]"
                />
            </div>
            <p :data-testid="`scene-text-${key}-preview`" class="break-words text-xs text-muted-foreground">
                <template v-if="blank && !mandatory">还没写正文，这个场景不会发</template>
                <template v-else>发出去是这样：<span class="text-foreground">{{ preview }}</span></template>
            </p>
            <div class="flex justify-end">
                <Button :data-testid="`scene-text-${key}-save`" class="h-9 sm:h-8" :disabled="!dirty || saving" @click="save">
                    <Loader2 v-if="saving" class="w-4 h-4 mr-2 animate-spin" />
                    保存
                </Button>
            </div>
        </CardContent>
    </Card>
</template>
