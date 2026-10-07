<script setup lang="ts">
// OrgEnterprise: the enterprise admin's page for the one organization the account manages; the
// owner's organization pane without the list, the organization's own actions or its admins.
import { computed, onMounted, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { defaultEnterpriseTab, enterpriseTabs, type Enterprise, type EnterpriseTab } from '@/types/enterprise';
import { getErrorMessage } from '@/utils/errors';
import EnterpriseDetailPane from './components/EnterpriseDetailPane.vue';
import { ORG_ADMIN_ENTERPRISE_PORTAL } from './components/enterprisePortal';

const route = useRoute();
const router = useRouter();
const toast = useToast();
const portal = ORG_ADMIN_ENTERPRISE_PORTAL;

const enterprise = ref<Enterprise | null>(null);
const lineName = ref('');
const loadError = ref('');

const activeTab = computed<EnterpriseTab>(() => {
    const tab = typeof route.query.tab === 'string' ? route.query.tab : '';
    return (enterpriseTabs(enterprise.value, portal.tabs) as string[]).includes(tab) ? tab as EnterpriseTab : defaultEnterpriseTab(enterprise.value);
});

// Tabs replace the address entry, so back leaves the page instead of walking through them.
function switchTab(tab: EnterpriseTab) {
    const query = { ...route.query };
    if (tab === defaultEnterpriseTab(enterprise.value)) delete query.tab;
    else query.tab = tab;
    void router.replace({ query });
}

async function load(announce = false) {
    loadError.value = '';
    try {
        const { data } = await api.get('/org/enterprise');
        enterprise.value = data.organization;
        lineName.value = data.line_name;
        if (announce) toast.success('已刷新');
    } catch (err: unknown) {
        const message = getErrorMessage(err, '企业暂时不可用，请稍后重试');
        if (enterprise.value) toast.error(message);
        else loadError.value = message;
    }
}

onMounted(() => {
    void load();
});
</script>

<template>
    <div data-testid="org-enterprise-page" class="flex flex-1 min-h-0 flex-col gap-3 overflow-hidden p-3 md:gap-4 md:p-4 animate-in fade-in duration-300">
        <EnterpriseDetailPane
            :enterprise="enterprise"
            :tab="activeTab"
            app-id=""
            :not-found="false"
            :load-error="loadError"
            :show-back="false"
            :portal="portal"
            @switch-tab="switchTab"
            @retry="load()"
            @changed="load()"
            @refresh="load(true)"
        />
    </div>

    <Teleport to="#page-footer-actions" defer>
        <span v-if="lineName" data-testid="org-enterprise-line" class="text-xs text-muted-foreground">
            软件线 <span class="font-bold text-foreground">{{ lineName }}</span>
        </span>
    </Teleport>
</template>
