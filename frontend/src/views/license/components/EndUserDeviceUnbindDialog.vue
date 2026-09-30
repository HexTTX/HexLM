<script setup lang="ts">
// EndUserDeviceUnbindDialog: confirms unbinding one device of an identity, then does it.
import { ref } from 'vue';
import { Unlink } from 'lucide-vue-next';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { getErrorMessage, getErrorStatus } from '@/utils/errors';

const props = defineProps<{
    // Base path of the identity API, without a trailing slash.
    apiBase: string;
    userId: string;
    // The device chain to take back; the dialog is open while it is set.
    chainId: string;
    // Names the device and its owner in the dialog.
    description: string;
}>();

const emit = defineEmits<{
    close: [];
    unbound: [chainId: string];
}>();

const toast = useToast();
const processing = ref(false);

async function confirm() {
    if (processing.value) return;
    processing.value = true;
    try {
        await api.post(`${props.apiBase}/${encodeURIComponent(props.userId)}/devices/${encodeURIComponent(props.chainId)}/unbind`);
        toast.success('已解绑这台设备');
        emit('unbound', props.chainId);
        emit('close');
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '解绑失败，请稍后再试'));
        // A device someone else already unbound drops off the list once it reloads.
        if (getErrorStatus(err) === 404) {
            emit('unbound', props.chainId);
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
        title="解绑这台设备"
        :description="description"
        notice="收回这台设备的设备链，在线的话同时断开：它要重新输入口令才能再登录，名额当场空出，不占这个人的免费换机次数；其他设备照常。"
        notice-short="收回并断开，名额空出，不占免费次数"
        confirm-text="解绑"
        confirm-variant="destructive"
        :icon="Unlink"
        icon-class="text-destructive"
        :is-processing="processing"
        data-test-id="end-user-device-unbind"
        @update:open="open => { if (!open && !processing) emit('close'); }"
        @confirm="confirm"
    />
</template>
