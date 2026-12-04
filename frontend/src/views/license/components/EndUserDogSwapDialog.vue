<script setup lang="ts">
// EndUserDogSwapDialog: binds a replacement dog to a hardware-key identity, lost or not; the old dog
// and every device signed in with it stop working at once.
import { reactive, ref, watch } from 'vue';
import { Loader2, Usb } from 'lucide-vue-next';
import DialogHeaderRow from '@/components/DialogHeaderRow.vue';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { useToast } from '@/composables/useToast';
import api from '@/lib/axios';
import { dialogInputClass, dialogSelectTriggerClass } from '@/lib/dialogFormStyles';
import { DOG_KEY_VERSIONS, endUserDisplayName, type DogKeyVersion, type EndUserListItem } from '@/types/endUser';
import { getErrorMessage } from '@/utils/errors';

const props = defineProps<{
    // The identity whose dog is swapped; the dialog is open while it is set.
    user: EndUserListItem;
    // Base path of the identity API, without a trailing slash.
    apiBase: string;
}>();

const emit = defineEmits<{
    close: [];
    swapped: [id: string];
}>();

const toast = useToast();
const form = reactive<{ serial: string; key_ver: DogKeyVersion; public_key: string }>({ serial: '', key_ver: 'ed25519', public_key: '' });
const submitting = ref(false);
const inputClass = ['h-9 w-full min-w-0 rounded-md sm:h-8', dialogInputClass];

watch(() => props.user.id, () => {
    Object.assign(form, { serial: '', key_ver: 'ed25519', public_key: '' });
}, { immediate: true });

function close(open: boolean) {
    if (!open && !submitting.value) emit('close');
}

async function submit() {
    if (submitting.value) return;
    const body = { serial: form.serial.trim(), key_ver: form.key_ver, public_key: form.public_key.trim() };
    if (!body.serial || !body.public_key) {
        toast.warning('新硬锁的序列号与公钥都要填');
        return;
    }
    submitting.value = true;
    try {
        const response = await api.post(`${props.apiBase}/${encodeURIComponent(props.user.id)}/swap-dog`, body);
        toast.success(`已换绑 ${response.data.serial ?? body.serial}`);
        emit('swapped', props.user.id);
        emit('close');
    } catch (err: unknown) {
        toast.error(getErrorMessage(err, '换绑失败，请稍后再试'));
    } finally {
        submitting.value = false;
    }
}
</script>

<template>
    <Dialog :open="true" @update:open="close">
        <DialogContent data-testid="end-user-dog-swap-dialog" :show-close="false" class="max-w-[620px] sm:gap-2 sm:p-6">
            <!-- On phones the warning moves under the title, shortened: it must be seen before swapping. -->
            <DialogHeaderRow
                test-id="end-user-dog-swap"
                :icon="Usb"
                title="换绑新硬锁"
                description="录入新硬锁，旧硬锁当场作废"
                phone-description="旧硬锁作废，要用新硬锁重新登录"
            >
                <span data-testid="end-user-dog-swap-name" class="ml-2 text-sm font-normal text-muted-foreground">{{ endUserDisplayName(user) }}</span>
            </DialogHeaderRow>
            <div data-testid="end-user-dog-swap-body" class="space-y-3 sm:border-y sm:border-border/60 sm:py-2">
                <p data-testid="end-user-dog-swap-current" class="text-xs text-muted-foreground">
                    当前 <span class="font-mono text-foreground">{{ user.dog_serial || '已挂失' }}</span>
                </p>
                <div class="grid gap-3 sm:grid-cols-2">
                    <div class="space-y-1.5">
                        <Label for="end-user-dog-swap-serial" class="block text-xs font-bold opacity-70">新硬锁序列号</Label>
                        <Input id="end-user-dog-swap-serial" v-model="form.serial" data-testid="end-user-dog-swap-serial" maxlength="64" placeholder="印在硬锁上的号" :class="inputClass" />
                    </div>
                    <div class="space-y-1.5">
                        <Label id="end-user-dog-swap-key-ver-label" class="block text-xs font-bold opacity-70">签名算法</Label>
                        <Select v-model="form.key_ver">
                            <SelectTrigger data-testid="end-user-dog-swap-key-ver" :class="['h-9 w-full sm:h-8', dialogSelectTriggerClass]" aria-labelledby="end-user-dog-swap-key-ver-label">
                                <SelectValue />
                            </SelectTrigger>
                            <SelectContent>
                                <SelectItem v-for="item in DOG_KEY_VERSIONS" :key="item.value" :value="item.value">{{ item.label }}</SelectItem>
                            </SelectContent>
                        </Select>
                    </div>
                </div>
                <div class="space-y-1.5">
                    <Label for="end-user-dog-swap-public-key" class="block text-xs font-bold opacity-70">公钥</Label>
                    <Input id="end-user-dog-swap-public-key" v-model="form.public_key" data-testid="end-user-dog-swap-public-key" maxlength="130" placeholder="十六进制" :class="[...inputClass, 'font-mono']" />
                </div>
                <p data-testid="end-user-dog-swap-warning" class="hidden text-xs text-warning sm:block">
                    换绑后旧硬锁登录不了，这个人在用的设备都要用新硬锁重新登录；时长与余额不变。
                </p>
            </div>
            <DialogFooter>
                <Button variant="outline" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="close(false)">取消</Button>
                <Button data-testid="end-user-dog-swap-submit" class="sm:h-8 sm:px-3 sm:py-0" :disabled="submitting" @click="submit">
                    <Loader2 v-if="submitting" class="w-4 h-4 mr-2 animate-spin" />
                    换绑
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
