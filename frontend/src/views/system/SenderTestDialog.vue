<script setup lang="ts">
// SenderTestDialog: sends one test message through a saved sending service, enabled or not.
import { computed, ref, watch } from 'vue';
import api from '@/lib/axios';
import ActionConfirmDialog from '@/components/ActionConfirmDialog.vue';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useToast } from '@/composables/useToast';
import { dialogInputClass } from '@/lib/dialogFormStyles';
import { getErrorMessage } from '@/utils/errors';
import type { SenderConfigView } from '@/types/senderConfig';
import { Send } from 'lucide-vue-next';

const props = defineProps<{ config: SenderConfigView | null }>();
const emit = defineEmits<{ close: [] }>();

const toast = useToast();
const target = ref('');
const sending = ref(false);

const isEmail = computed(() => props.config?.channel === 'email');

watch(() => props.config?.id, () => {
    target.value = '';
});

const send = async () => {
    const config = props.config;
    if (!config || !target.value.trim()) return;
    sending.value = true;
    try {
        await api.post(`system/sender-configs/${config.id}/test`, { target: target.value.trim() });
        toast.success(isEmail.value ? '测试邮件已发送，请检查收件箱' : '测试短信已发送，请检查手机');
        emit('close');
    } catch (error: unknown) {
        toast.error(getErrorMessage(error, '发送失败'));
    } finally {
        sending.value = false;
    }
};

const onOpenChange = (open: boolean) => {
    if (!open && !sending.value) emit('close');
};
</script>

<template>
    <ActionConfirmDialog
        :open="config !== null"
        title="发送测试"
        :description="config ? `用「${config.name}」发送一条测试${isEmail ? '邮件' : '短信'}` : ''"
        notice="未启用的通道也可以先测试，确认能收到后再启用。"
        confirm-text="发送"
        :is-processing="sending"
        :confirm-disabled="!target.trim()"
        :icon="Send"
        icon-class="text-primary"
        data-test-id="sender-test"
        @update:open="onOpenChange"
        @confirm="send"
    >
        <template #body>
            <div class="space-y-1.5">
                <Label for="sender-test-target" class="text-xs">{{ isEmail ? '接收邮箱' : '接收手机号' }}</Label>
                <Input
                    id="sender-test-target"
                    v-model="target"
                    data-testid="sender-test-target"
                    :placeholder="isEmail ? 'test@example.com' : '13800138000'"
                    autocomplete="off"
                    :class="['h-9', dialogInputClass]"
                    @keydown.enter.prevent="send"
                />
            </div>
        </template>
    </ActionConfirmDialog>
</template>
