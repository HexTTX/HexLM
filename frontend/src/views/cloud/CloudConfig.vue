<script setup lang="ts">
// CloudConfig: the 动态配置 page. Line variables and hosted links are both values a terminal fetches
// by key under an optional feature lock, so they share one page as two tabs. The tab stays in the
// address; each tab keeps its own header actions, search and footer count.
import { computed, reactive, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { compactTabsListClass, compactTabsTriggerClass } from '@/layout/pageActions';
import CloudVarPanel from './components/CloudVarPanel.vue';
import LinkHostPanel from './components/LinkHostPanel.vue';

type ConfigTab = 'vars' | 'links';

const CONFIG_TABS: ReadonlyArray<{ value: ConfigTab; label: string }> = [
    { value: 'vars', label: '云端变量' },
    { value: 'links', label: '直链托管' },
];

const route = useRoute();
const router = useRouter();

const tab = computed<ConfigTab>(() => (route.query.tab === 'links' ? 'links' : 'vars'));
// Keep visited panels mounted so switching between tabs never unmounts them or flashes a spinner.
const visited = reactive<Record<ConfigTab, boolean>>({
    vars: tab.value === 'vars',
    links: tab.value === 'links',
});
watch(tab, next => {
    visited[next] = true;
});

function switchTab(value: ConfigTab) {
    if (value === tab.value) return;
    void router.replace({ query: value === 'links' ? { tab: 'links' } : {} });
}
</script>

<template>
    <div data-testid="cloud-config-page" class="flex flex-1 min-h-0 flex-col overflow-hidden animate-in fade-in duration-300">
        <div v-if="visited.vars" v-show="tab === 'vars'" class="flex flex-1 min-h-0 flex-col overflow-hidden">
            <CloudVarPanel :active="tab === 'vars'">
                <template #tabs>
                    <Tabs :model-value="tab" @update:model-value="value => switchTab(value as ConfigTab)">
                        <TabsList data-testid="cloud-config-tabs" :class="['app-control-panel sm:inline-flex sm:w-auto', compactTabsListClass(), 'sm:h-9']">
                            <TabsTrigger
                                v-for="option in CONFIG_TABS"
                                :key="option.value"
                                :value="option.value"
                                :data-testid="`cloud-config-tab-${option.value}`"
                                :class="compactTabsTriggerClass"
                            >
                                {{ option.label }}
                            </TabsTrigger>
                        </TabsList>
                    </Tabs>
                </template>
            </CloudVarPanel>
        </div>
        <div v-if="visited.links" v-show="tab === 'links'" class="flex flex-1 min-h-0 flex-col overflow-hidden">
            <LinkHostPanel :active="tab === 'links'">
                <template #tabs>
                    <Tabs :model-value="tab" @update:model-value="value => switchTab(value as ConfigTab)">
                        <TabsList data-testid="cloud-config-tabs" :class="['app-control-panel sm:inline-flex sm:w-auto', compactTabsListClass(), 'sm:h-9']">
                            <TabsTrigger
                                v-for="option in CONFIG_TABS"
                                :key="option.value"
                                :value="option.value"
                                :data-testid="`cloud-config-tab-${option.value}`"
                                :class="compactTabsTriggerClass"
                            >
                                {{ option.label }}
                            </TabsTrigger>
                        </TabsList>
                    </Tabs>
                </template>
            </LinkHostPanel>
        </div>
    </div>
</template>
