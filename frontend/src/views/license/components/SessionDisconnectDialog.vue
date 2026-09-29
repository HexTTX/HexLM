<script setup lang="ts">
// SessionDisconnectDialog: confirms disconnecting the device a session runs on, then does it.
import { ref } from 'vue';
import { Unplug } from 'lucide-vue-next';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { getErrorMessage } from '@/utils/errors';

const props = defineProps<{
    // The session to disconnect; the dialog is open while it is set.
    sessionId: string;
    // Names the device and its owner in the dialog.
    description: string;
}>();

const emit = defineEmits<{
    close: [];
    disconnected: [sessionId: string];
}>();

const toast = useToast();
const processing = ref(false);

async function confirm() {
    if (processing.value) return;
    processing.value = true;
    try {
        await api.post(`/sessions/${encodeURIComponent(props.sessionId)}/disconnect`);
        toast.success('已断开这台设备');
        emit('disconnected', props.sessionId);
        emit('close');
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '断开失败，请稍后再试'));
    } finally {
        processing.value = false;
    }
}
</script>

<template>
    <ActionConfirmDialog
        :open="true"
        title="断开这台设备"
        :description="description"
        notice="结束这台设备的会话并收回它的设备链：对方要重新输入口令才能登录，设备名额同时空出；这个人的其他设备不受影响。"
        notice-short="对方需重新输口令登录，名额空出，其他设备照常"
        confirm-text="断开"
        confirm-variant="destructive"
        :icon="Unplug"
        icon-class="text-destructive"
        :is-processing="processing"
        data-test-id="session-disconnect"
        @update:open="open => { if (!open && !processing) emit('close'); }"
        @confirm="confirm"
    />
</template>
