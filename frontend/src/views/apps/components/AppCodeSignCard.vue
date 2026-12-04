<script setup lang="ts">
// AppCodeSignCard: compact status strip for the line's code signing public key. Terminals embed it
// when they are built and verify every upgrade package against it.
import { Info, ShieldCheck } from 'lucide-vue-next';
import HoverTooltip from '@/components/HoverTooltip.vue';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';

defineProps<{
    // The fingerprint of the registered key; empty while none is.
    fingerprint: string;
    loading: boolean;
}>();

const emit = defineEmits<{
    edit: [];
}>();

const toolTip = '签名工具 hexlm-codesign 随发布包提供：keygen 生成密钥对，sign 给版本签清单；私钥只留在自己电脑上';
</script>

<template>
    <Card data-testid="app-code-sign-card" class="app-content-panel min-w-0 shadow-none border-muted/50 px-4 py-2.5">
        <div class="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-2 sm:flex-nowrap">
            <div class="flex shrink-0 items-center gap-2 text-sm font-semibold text-foreground">
                <ShieldCheck class="h-4 w-4 text-primary" />
                <span>代码签名</span>
            </div>
            <span aria-hidden="true" class="hidden h-3.5 w-px shrink-0 bg-border/70 sm:inline-block" />
            <div class="min-w-0 flex-1">
                <p v-if="fingerprint" data-testid="app-code-sign-fingerprint" class="flex min-w-0 items-center gap-2 text-xs">
                    <span class="shrink-0 text-muted-foreground">公钥指纹</span>
                    <span class="truncate font-mono text-foreground">{{ fingerprint }}</span>
                </p>
                <p v-else-if="!loading" data-testid="app-code-sign-missing" class="truncate text-xs text-warning">
                    <span class="hidden sm:inline">还没登记代码签名公钥，发布的版本收不到升级推送</span>
                    <span class="sm:hidden">未登记公钥，版本收不到推送</span>
                </p>
            </div>
            <div class="ml-auto flex shrink-0 items-center gap-1.5">
                <HoverTooltip :content="toolTip" side="bottom">
                    <button
                        type="button"
                        data-testid="app-code-sign-tool"
                        aria-label="代码签名工具说明"
                        class="inline-flex h-7 w-7 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-muted/60 hover:text-foreground"
                    >
                        <Info class="h-3.5 w-3.5" />
                    </button>
                </HoverTooltip>
                <Button
                    data-testid="app-code-sign-edit"
                    variant="outline"
                    size="sm"
                    class="app-control-panel h-8 shrink-0 px-3 text-xs"
                    :disabled="loading"
                    @click="emit('edit')"
                >{{ fingerprint ? '更换公钥' : '登记公钥' }}</Button>
            </div>
        </div>
    </Card>
</template>
