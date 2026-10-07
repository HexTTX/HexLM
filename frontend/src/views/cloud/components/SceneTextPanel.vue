<script setup lang="ts">
// SceneTextPanel: the line's texts for the scenes the server sends on its own, one card a scene.
import { ref, watch } from 'vue';
import ListErrorState from '@/components/ListErrorState.vue';
import ListLoadingState from '@/components/ListLoadingState.vue';
import api from '@/lib/axios';
import { SCENE_DEFINITIONS, type SceneDefinition, type SceneKey, type SceneText } from '@/types/push';
import { getErrorMessage } from '@/utils/errors';
import SceneTextCard from './SceneTextCard.vue';

const props = defineProps<{
    appId: string;
}>();

// Keyed by scene and variant: the appeal result keeps one text per verdict.
const texts = ref<Record<string, SceneText> | null>(null);
const keyOf = (scene: SceneKey, variant = '') => `${scene}|${variant}`;
const loadError = ref('');

async function load() {
    const appId = props.appId;
    loadError.value = '';
    try {
        const response = await api.get('/cloud/scene-texts', { params: { app_id: appId } });
        if (props.appId !== appId) return;
        const next: Record<string, SceneText> = {};
        for (const item of (response.data.items || []) as SceneText[]) next[keyOf(item.scene, item.variant)] = item;
        texts.value = next;
    } catch (err: unknown) {
        if (props.appId === appId) loadError.value = getErrorMessage(err, '场景文案暂时读不到');
    }
}

watch(() => props.appId, () => {
    texts.value = null;
    void load();
}, { immediate: true });

// A card's saved texts by variant; a scene with one text keeps it under ''.
function textsOf(definition: SceneDefinition): Partial<Record<string, SceneText>> {
    const variants = definition.variants?.map(item => item.value) ?? [''];
    return Object.fromEntries(variants.flatMap(variant => {
        const text = texts.value?.[keyOf(definition.scene, variant)];
        return text ? [[variant, text]] : [];
    }));
}

function saved(text: SceneText) {
    if (texts.value) texts.value = { ...texts.value, [keyOf(text.scene, text.variant)]: text };
}
</script>

<template>
    <ListErrorState v-if="loadError && !texts" title="场景文案暂时不可用" :message="loadError" @retry="load" />
    <ListLoadingState v-else-if="!texts" />
    <div v-else data-testid="scene-text-panel" class="grid gap-3 md:gap-4 lg:grid-cols-2">
        <SceneTextCard
            v-for="definition in SCENE_DEFINITIONS"
            :key="definition.scene"
            :definition="definition"
            :app-id="appId"
            :texts="textsOf(definition)"
            @saved="saved"
        />
    </div>
</template>
