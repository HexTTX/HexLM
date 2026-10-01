<script setup lang="ts">
// EndUserEnforcementReleaseDialog: confirms lifting one running enforcement of an identity, then does it.
import { ref } from 'vue';
import { ShieldOff } from 'lucide-vue-next';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { getErrorMessage, getErrorStatus } from '@/utils/errors';

const props = defineProps<{
    // Base path of the identity API, without a trailing slash.
    apiBase: string;
    userId: string;
    // The enforcement record to lift; the dialog is open while it is set.
    recordId: string;
    // Names the enforcement and its owner in the dialog.
    description: string;
}>();

const emit = defineEmits<{
    close: [];
    released: [recordId: string];
}>();

const toast = useToast();
const processing = ref(false);

async function confirm() {
    if (processing.value) return;
    processing.value = true;
    try {
        await api.post(`${props.apiBase}/${encodeURIComponent(props.userId)}/enforcements/${encodeURIComponent(props.recordId)}/release`);
        toast.success('已解除这条处置');
        emit('released', props.recordId);
        emit('close');
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '解除失败，请稍后再试'));
        // A record that ended meanwhile, or is gone, shows its real state once the list reloads.
        const status = getErrorStatus(err);
        if (status === 404 || status === 409) {
            emit('released', props.recordId);
            emit('close');
        }
    } finally {
        processing.value = false;
    }
}
</script>

<template>
    <ActionConfirmDialog
        :open="true"
        title="解除这条处置"
        :description="description"
        notice="解除后这条处置立即不再限制这个用户；已经收回的设备不会恢复，仍要重新登录。"
        notice-short="立即不再限制，收回的设备不恢复"
        confirm-text="解除"
        confirm-variant="default"
        :icon="ShieldOff"
        icon-class="text-primary"
        :is-processing="processing"
        data-test-id="end-user-enforcement-release"
        @update:open="open => { if (!open && !processing) emit('close'); }"
        @confirm="confirm"
    />
</template>
