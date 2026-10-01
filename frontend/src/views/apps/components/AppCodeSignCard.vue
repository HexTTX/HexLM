<script setup lang="ts">
// AppCodeSignCard: the line's code signing public key. Terminals embed it when they are built and
// check every upgrade package against it; versions published without it are never offered.
import { ShieldCheck } from 'lucide-vue-next';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';

defineProps<{
    // The fingerprint of the registered key; empty while none is.
    fingerprint: string;
    loading: boolean;
}>();

const emit = defineEmits<{
    edit: [];
}>();
</script>

<template>
    <Card data-testid="app-code-sign-card" class="app-content-panel min-w-0 shadow-none border-muted/50 hover:border-primary/30 hover:shadow-md hover:shadow-primary/5 transition-all duration-200">
        <CardHeader class="pb-2">
            <CardTitle class="flex items-center text-lg font-bold">
                <ShieldCheck class="mr-2 h-5 w-5 text-primary" /> 代码签名
            </CardTitle>
        </CardHeader>
        <CardContent class="space-y-2 pt-1">
            <div class="flex min-w-0 items-center gap-3">
                <div class="min-w-0 flex-1">
                    <p v-if="fingerprint" data-testid="app-code-sign-fingerprint" class="flex min-w-0 items-center gap-2 text-sm">
                        <span class="shrink-0 text-xs text-muted-foreground">公钥指纹</span>
                        <span class="truncate font-mono text-foreground">{{ fingerprint }}</span>
                    </p>
                    <p v-else-if="!loading" data-testid="app-code-sign-missing" class="truncate text-sm text-warning">
                        <span class="hidden sm:inline">还没登记代码签名公钥：发布的版本收不到升级推送</span>
                        <span class="sm:hidden">未登记公钥，版本收不到推送</span>
                    </p>
                </div>
                <Button
                    data-testid="app-code-sign-edit"
                    variant="outline"
                    size="sm"
                    class="app-control-panel h-9 shrink-0 px-3 text-xs sm:h-8"
                    :disabled="loading"
                    @click="emit('edit')"
                >{{ fingerprint ? '更换…' : '登记…' }}</Button>
            </div>
            <p data-testid="app-code-sign-tool" class="truncate text-xs text-muted-foreground">
                <span class="hidden sm:inline">签名工具 hexlm-codesign 随发布包提供：keygen 生成密钥对，sign 给版本签清单；私钥只留在自己电脑上</span>
                <span class="sm:hidden">签名工具随发布包提供，私钥只留在自己电脑上</span>
            </p>
        </CardContent>
    </Card>
</template>
