<script setup lang="ts">
// SceneTextCard: the owner's text for one scene the server sends on its own, edited in place with
// its placeholders and a preview of what goes out; saved on its own. A scene that must be said has
// no switch and falls back to its neutral sentence when left blank. A scene with a text per case,
// such as the appeal result, shows one box per case and saves the ones that changed.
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
    // The saved texts by variant; a scene with one text keeps it under ''.
    texts: Partial<Record<string, SceneText>>;
}>();

const emit = defineEmits<{
    saved: [text: SceneText];
}>();

interface Box {
    variant: string;
    label: string;
    example: string;
    defaultText: string | undefined;
    // Test ids and field ids name the scene and, for a scene with cases, the case.
    id: string;
}

const toast = useToast();
const enabled = ref(false);
const contents = ref<Record<string, string>>({});
const saving = ref(false);
const editor = ref<HTMLElement | null>(null);
// The box the placeholders go into: the last one focused.
const target = ref('');

const scene = computed(() => props.definition.scene);
const boxes = computed<Box[]>(() => props.definition.variants
    ? props.definition.variants.map(item => ({ variant: item.value, label: item.label, example: item.example, defaultText: item.defaultText, id: `${scene.value}-${item.value}` }))
    : [{ variant: '', label: '正文', example: props.definition.example, defaultText: props.definition.defaultText, id: scene.value }]);
const mandatory = computed(() => boxes.value.every(box => Boolean(box.defaultText)));
const savedEnabled = computed(() => mandatory.value || (props.texts['']?.enabled ?? false));
const savedContent = (variant: string) => props.texts[variant]?.content ?? '';
const contentOf = (variant: string) => contents.value[variant] ?? '';
const blankOf = (variant: string) => contentOf(variant).trim() === '';
const changed = computed(() => boxes.value.filter(box => contentOf(box.variant) !== savedContent(box.variant)
    || (!mandatory.value && enabled.value !== savedEnabled.value)));
const dirty = computed(() => changed.value.length > 0);
// Only a single marketing box can be switched off, and clearing it turns it off.
const singleBlank = computed(() => blankOf(boxes.value[0]?.variant ?? ''));

function preview(box: Box): string {
    return renderSceneSample(scene.value, blankOf(box.variant) ? box.defaultText ?? '' : contentOf(box.variant));
}

// A box follows its saved text when that changes, so saving one case keeps the edits in the others.
const savedContents = computed(() => Object.fromEntries(boxes.value.map(box => [box.variant, savedContent(box.variant)])));
watch(savedContents, (next, previous) => {
    const updated = { ...contents.value };
    for (const [variant, content] of Object.entries(next)) {
        if (!previous || previous[variant] !== content) updated[variant] = content;
    }
    contents.value = updated;
}, { immediate: true });
watch(savedEnabled, value => { enabled.value = value; }, { immediate: true });
watch(scene, () => { target.value = boxes.value[0]?.variant ?? ''; }, { immediate: true });

watch(singleBlank, isBlank => {
    if (isBlank && !mandatory.value) enabled.value = false;
});

function textarea(variant: string): HTMLTextAreaElement | null {
    return editor.value?.querySelector<HTMLTextAreaElement>(`[data-variant="${variant}"] textarea`) ?? null;
}

// Puts the placeholder where the caret was in the last box focused and the caret right after it,
// once the textarea shows the new text.
async function insert(placeholder: string) {
    const variant = target.value;
    const element = textarea(variant);
    const current = contentOf(variant);
    const start = element?.selectionStart ?? current.length;
    const end = element?.selectionEnd ?? current.length;
    contents.value = { ...contents.value, [variant]: current.slice(0, start) + placeholder + current.slice(end) };
    await nextTick();
    element?.focus();
    element?.setSelectionRange(start + placeholder.length, start + placeholder.length);
}

function fillExample() {
    contents.value = Object.fromEntries(boxes.value.map(box => [box.variant, box.example]));
}

function setContent(variant: string, value: string | number) {
    contents.value = { ...contents.value, [variant]: String(value) };
}

async function save() {
    if (saving.value || !dirty.value) return;
    saving.value = true;
    const pending = changed.value.map(box => ({ variant: box.variant, content: contentOf(box.variant) }));
    const restored = pending.every(box => box.content.trim() === '');
    try {
        for (const box of pending) {
            const response = await api.put(`/cloud/scene-texts/${scene.value}`, { app_id: props.appId, variant: box.variant, enabled: enabled.value, content: box.content });
            emit('saved', response.data);
        }
        const removed = mandatory.value ? `已恢复${props.definition.title}的默认文案` : `已删除${props.definition.title}的文案`;
        toast.success(restored ? removed : `已保存${props.definition.title}`);
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '保存失败，请稍后再试'));
    } finally {
        saving.value = false;
    }
}
</script>

<template>
    <!-- The card fills its grid row and a single box grows with it, so cards side by side end on one line. -->
    <Card :data-testid="`scene-text-${scene}`" class="app-content-panel flex flex-col overflow-hidden shadow-none border-muted">
        <div class="flex items-center justify-between gap-3 border-b border-border/60 px-4 py-2.5">
            <template v-if="mandatory">
                <p class="text-sm font-semibold">{{ definition.title }}</p>
                <Badge :data-testid="`scene-text-${scene}-mandatory`" variant="outline" class="h-5 whitespace-nowrap border-primary/30 text-[10px] text-primary">必发</Badge>
            </template>
            <template v-else>
                <Label :for="`scene-text-${scene}-switch`" class="text-sm font-semibold">{{ definition.title }}</Label>
                <Switch
                    :id="`scene-text-${scene}-switch`"
                    v-model="enabled"
                    :data-testid="`scene-text-${scene}-enabled`"
                    :disabled="singleBlank || saving"
                />
            </template>
        </div>
        <CardContent class="flex flex-1 flex-col space-y-3 p-4">
            <p :data-testid="`scene-text-${scene}-rule`" class="text-xs text-muted-foreground">
                <span class="hidden sm:inline">{{ definition.rule }}</span>
                <span class="sm:hidden">{{ definition.ruleShort }}</span>
            </p>
            <div class="flex flex-wrap items-center gap-2">
                <button
                    v-for="placeholder in definition.placeholders"
                    :key="placeholder"
                    type="button"
                    :data-testid="`scene-text-${scene}-slot`"
                    class="rounded-md border border-primary/30 bg-primary/5 px-2 py-0.5 font-mono text-xs text-primary hover:bg-primary/10"
                    @click="insert(placeholder)"
                >{{ placeholder }}</button>
                <Button :data-testid="`scene-text-${scene}-example`" variant="ghost" size="sm" class="ml-auto h-7 px-2 text-xs text-muted-foreground hover:text-foreground" @click="fillExample">填入示例</Button>
            </div>
            <div ref="editor" class="flex flex-1 flex-col space-y-3">
                <div v-for="box in boxes" :key="box.variant" :data-variant="box.variant" :class="['space-y-1.5', boxes.length === 1 && 'flex flex-1 flex-col']">
                    <div class="flex items-center justify-between gap-2">
                        <Label :for="`scene-text-${box.id}-content`" class="block text-xs font-medium text-muted-foreground">{{ box.label }}</Label>
                        <span class="font-mono text-[10px] tabular-nums text-muted-foreground">{{ contentOf(box.variant).length }} / {{ PUSH_CONTENT_MAX }}</span>
                    </div>
                    <Textarea
                        :id="`scene-text-${box.id}-content`"
                        :model-value="contentOf(box.variant)"
                        :data-testid="`scene-text-${box.id}-content`"
                        :rows="boxes.length > 1 ? 2 : 4"
                        :maxlength="PUSH_CONTENT_MAX"
                        :placeholder="box.defaultText ?? '写好并打开开关才会发'"
                        :class="[boxes.length > 1 ? 'min-h-16' : 'min-h-24 flex-1', 'app-control-panel w-full text-sm', dialogTextareaClass]"
                        @update:model-value="value => setContent(box.variant, value)"
                        @focus="target = box.variant"
                    />
                    <p :data-testid="`scene-text-${box.id}-preview`" class="rounded-md bg-muted/20 px-2.5 py-1.5 break-words text-xs text-muted-foreground">
                        <template v-if="blankOf(box.variant) && !mandatory">还没写正文，这个场景不会发</template>
                        <template v-else>发出去是这样：<span class="text-foreground">{{ preview(box) }}</span></template>
                    </p>
                </div>
            </div>
            <div class="flex justify-end pt-1">
                <Button :data-testid="`scene-text-${scene}-save`" class="h-9 sm:h-8" :disabled="!dirty || saving" @click="save">
                    <Loader2 v-if="saving" class="w-4 h-4 mr-2 animate-spin" />
                    保存
                </Button>
            </div>
        </CardContent>
    </Card>
</template>
