/******************************************************************************
 *  File: frontend/src/views/apps/components/AppEncryptionConfigCard.vue
 *  Description: Vue component AppEncryptionConfigCard for AppEncryptionConfigCard, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

<script setup lang="ts">
import type { Component } from 'vue';
import DecryptedText from '@/components/DecryptedText.vue';
import { Badge } from '@/components/ui/badge';
import { TooltipButton } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { cn } from '@/lib/utils';
import { Check, Copy, Eye, EyeOff, Key, Lightbulb, Pencil, RotateCw, Shield, Ticket } from 'lucide-vue-next';

type EncryptionMode = 'plain' | 'lightweight' | 'static' | 'dynamic' | 'stone';

interface EncryptionOption {
    value: Exclude<EncryptionMode, 'stone'>;
    label: string;
    specs: string[];
    desc: string;
    longDesc: string;
    icon: Component;
    color: string;
    bgColor: string;
    borderColor: string;
}

interface VersionOption {
    id: string;
    version: string;
}

interface Props {
    encryptionMode?: string;
    encryptionOptions: EncryptionOption[];
    stoneTextEncrypted: boolean;
    showSecret: boolean;
    x25519PublicKey?: string;
    versions: VersionOption[];
    selectedVersionId: string;
    selectedVersionKey: string;
    versionKeyResetting?: boolean;
    regeneratingKeyType?: string;
}

interface Emits {
    (e: 'show-help'): void;
    (e: 'switch-encryption-mode', value: EncryptionMode): void;
    (e: 'show-secret'): void;
    (e: 'select-version', value: unknown): void;
    (e: 'edit-version-key'): void;
    (e: 'reset-version-key'): void;
    (e: 'copy-version-key'): void;
    (e: 'regenerate-key', value: string): void;
    (e: 'copy-key'): void;
}

const props = defineProps<Props>();
const emit = defineEmits<Emits>();
</script>

<template>
    <Card class="app-content-panel min-w-0 h-full flex flex-col shadow-none border-muted/50 hover:border-primary/30 hover:shadow-md hover:shadow-primary/5 transition-all duration-200">
        <CardHeader class="pb-2">
            <CardTitle class="text-lg font-bold flex items-center justify-between">
                <span class="flex items-center">
                    <Shield class="w-5 h-5 mr-2 text-primary" /> 通信加密
                </span>
                <Lightbulb @click="emit('show-help')" class="w-4 h-4 text-amber-400/60 hover:text-amber-400 cursor-pointer transition-colors" />
            </CardTitle>
        </CardHeader>
        <CardContent class="space-y-3 flex-1 pt-1 flex flex-col">
            <div data-testid="app-encryption-options-grid" class="grid grid-cols-1 gap-2 sm:grid-cols-2">
                <div
                    v-for="opt in props.encryptionOptions"
                    :key="opt.value"
                    @click="emit('switch-encryption-mode', opt.value)"
                    :class="cn(
                        'relative p-3 rounded-lg border-2 cursor-pointer transition-all duration-200 group',
                        props.encryptionMode === opt.value
                            ? `${opt.bgColor} ${opt.borderColor} shadow-sm`
                            : 'border-border/50 bg-background/70 hover:border-primary/20 hover:bg-background/90'
                    )">
                    <div
                        v-if="props.encryptionMode === opt.value"
                        class="absolute top-1.5 right-1.5 w-4 h-4 rounded-full bg-primary flex items-center justify-center">
                        <Check class="w-2.5 h-2.5 text-primary-foreground" />
                    </div>
                    <div class="flex items-center space-x-2 mb-1.5">
                        <component :is="opt.icon" :class="cn('w-4 h-4', opt.color)" />
                        <span class="font-bold text-sm">{{ opt.label }}</span>
                    </div>
                    <div class="flex flex-wrap gap-1 mb-1.5">
                        <Badge
                            v-for="spec in opt.specs"
                            :key="spec"
                            variant="outline"
                            class="h-4 text-[9px] px-1.5 font-mono uppercase bg-background/50">
                            {{ spec }}
                        </Badge>
                    </div>
                    <p class="text-[10px] text-muted-foreground leading-tight">{{ opt.desc }}</p>
                </div>
            </div>

            <div class="flex-1 flex flex-col min-h-[120px]">
                <div
                    v-if="props.encryptionMode === 'plain' || props.encryptionMode === 'stone'"
                    class="flex-1 flex flex-col items-center justify-center text-center p-4 rounded-lg bg-amber-500/5 border border-dashed border-amber-500/30">
                    <Eye class="w-10 h-10 text-amber-600/40 mb-2" />
                    <p class="text-sm font-bold text-amber-700/80">明文模式已激活</p>
                    <p class="text-[11px] text-muted-foreground mt-1">
                        <DecryptedText
                            text="无需配置密钥，数据将以明文方式自由奔跑~"
                            :encrypted="props.stoneTextEncrypted"
                            :duration="2500"
                        />
                    </p>
                    <Badge variant="outline" class="mt-3 text-[10px] border-amber-500/30 text-amber-700 bg-amber-500/10">
                        仅限测试环境
                    </Badge>
                </div>

                <div
                    v-else-if="props.encryptionMode === 'lightweight'"
                    class="flex-1 flex flex-col p-3 rounded-lg border bg-green-500/5 border-green-500/30">
                    <div class="mb-3 pb-2 border-b border-green-500/10">
                        <div class="flex justify-between text-[8px] text-muted-foreground/60">
                            <span><span class="text-amber-600">明文</span> 无加密</span>
                            <span><span class="text-green-600 font-medium">轻量</span> XOR混淆</span>
                            <span><span class="text-violet-600">静态</span> 无PFS</span>
                            <span><span class="text-blue-600">动态</span> 有PFS</span>
                        </div>
                    </div>
                    <div class="mt-auto">
                        <div class="flex items-center justify-between mb-1.5">
                            <span class="text-[10px] font-bold uppercase tracking-wider flex items-center text-green-700">
                                <Ticket class="w-3 h-3 mr-1.5" /> 版本密钥
                                <span class="text-[9px] font-mono text-green-600/60 ml-1.5">32B</span>
                            </span>
                            <TooltipButton :label="props.showSecret ? '隐藏' : '显示'" variant="ghost" size="icon" class="h-5 w-5" @click="emit('show-secret')">
                                <component :is="props.showSecret ? EyeOff : Eye" class="h-3 w-3 text-muted-foreground" />
                            </TooltipButton>
                        </div>
                        <div class="flex flex-wrap items-center gap-1.5 sm:flex-nowrap">
                            <div :class="cn(
                                'flex-1 min-w-0 basis-full sm:basis-auto flex items-center px-2.5 h-7 rounded border font-mono text-[10px] text-muted-foreground truncate border-green-500/20 bg-background/50',
                                props.showSecret ? 'select-all' : 'select-none cursor-not-allowed'
                            )">
                                <DecryptedText
                                    v-if="props.selectedVersionKey"
                                    :text="props.selectedVersionKey"
                                    :encrypted="!props.showSecret"
                                    :duration="1500"
                                />
                                <span v-else class="text-muted-foreground/50">选择版本</span>
                            </div>
                            <div class="w-20 shrink-0">
                                <Select aria-label="轻量模式版本" :model-value="props.selectedVersionId" @update:model-value="emit('select-version', $event)">
                                    <SelectTrigger aria-label="轻量模式版本" class="h-7 text-[10px] border-green-500/20 bg-background/50 w-full">
                                        <SelectValue placeholder="版本" />
                                    </SelectTrigger>
                                    <SelectContent>
                                        <SelectItem v-for="v in props.versions" :key="v.id" :value="v.id">
                                            {{ v.version }}
                                        </SelectItem>
                                    </SelectContent>
                                </Select>
                            </div>
                            <TooltipButton label="编辑" variant="outline" size="icon" class="h-7 min-w-0 w-auto flex-1 sm:w-7 sm:flex-none border-green-500/30 hover:bg-green-500/10"
                                @click="emit('edit-version-key')" :disabled="!props.selectedVersionId">
                                <Pencil class="h-3 w-3" />
                            </TooltipButton>
                            <TooltipButton label="重置" variant="outline" size="icon" class="h-7 min-w-0 w-auto flex-1 sm:w-7 sm:flex-none border-green-500/30 hover:bg-green-500/10"
                                @click="emit('reset-version-key')" :disabled="!props.selectedVersionId || props.versionKeyResetting">
                                <RotateCw class="h-3 w-3" />
                            </TooltipButton>
                            <TooltipButton label="复制" variant="outline" size="icon" class="h-7 min-w-0 w-auto flex-1 sm:w-7 sm:flex-none border-green-500/30 hover:bg-green-500/10"
                                @click="emit('copy-version-key')" :disabled="!props.selectedVersionKey">
                                <Copy class="h-3 w-3" />
                            </TooltipButton>
                        </div>
                    </div>
                    <p class="text-[10px] text-muted-foreground text-center leading-relaxed mt-3">
                        XOR 混淆加密，轻量高效
                    </p>
                    <p class="text-[9px] text-green-500/70 text-center">
                        极低计算开销，适合性能敏感场景
                    </p>
                </div>

                <div
                    v-else-if="props.encryptionMode === 'static' || props.encryptionMode === 'dynamic'"
                    :class="cn(
                        'flex-1 flex flex-col p-3 rounded-lg border',
                        props.encryptionMode === 'static'
                            ? 'bg-violet-500/5 border-violet-500/30'
                            : 'bg-blue-500/5 border-blue-500/30'
                    )">
                    <div class="space-y-1.5 mb-3">
                        <div class="flex items-center justify-between">
                            <span :class="cn(
                                'text-[10px] font-bold uppercase tracking-wider flex items-center',
                                props.encryptionMode === 'static' ? 'text-violet-700' : 'text-blue-700'
                            )">
                                <Key class="w-3 h-3 mr-1.5" /> 协商公钥
                                <span :class="cn(
                                    'text-[9px] font-mono ml-1.5',
                                    props.encryptionMode === 'static' ? 'text-violet-600/60' : 'text-blue-600/60'
                                )">32B</span>
                            </span>
                            <TooltipButton :label="props.showSecret ? '隐藏' : '显示'" variant="ghost" size="icon" class="h-5 w-5" @click="emit('show-secret')">
                                <component :is="props.showSecret ? EyeOff : Eye" class="h-3 w-3 text-muted-foreground" />
                            </TooltipButton>
                        </div>
                        <div class="flex flex-wrap items-center gap-1.5 sm:flex-nowrap">
                            <div :class="cn(
                                'flex-1 min-w-0 basis-full sm:basis-auto flex items-center px-2.5 h-7 rounded border font-mono text-[10px] text-muted-foreground truncate',
                                props.encryptionMode === 'static' ? 'border-violet-500/20 bg-background/50' : 'border-blue-500/20 bg-background/50',
                                props.showSecret ? 'select-all' : 'select-none cursor-not-allowed'
                            )">
                                <DecryptedText
                                    v-if="props.x25519PublicKey"
                                    :text="props.x25519PublicKey"
                                    :encrypted="!props.showSecret"
                                    :duration="1500"
                                />
                                <span v-else>未生成</span>
                            </div>
                            <div data-testid="app-encryption-public-key-actions" class="grid w-full grid-cols-2 gap-1.5 sm:w-auto sm:flex sm:shrink-0">
                                <TooltipButton label="重置密钥" variant="outline" size="icon" class="h-7 w-full sm:w-7"
                                    :class="props.encryptionMode === 'static' ? 'border-violet-500/30 hover:bg-violet-500/10' : 'border-blue-500/30 hover:bg-blue-500/10'"
                                    @click="emit('regenerate-key', props.encryptionMode)" :disabled="props.regeneratingKeyType === props.encryptionMode">
                                    <RotateCw class="h-3 w-3" />
                                </TooltipButton>
                                <TooltipButton label="复制" variant="outline" size="icon" class="h-7 w-full sm:w-7"
                                    :class="props.encryptionMode === 'static' ? 'border-violet-500/30 hover:bg-violet-500/10' : 'border-blue-500/30 hover:bg-blue-500/10'"
                                    @click="emit('copy-key')">
                                    <Copy class="h-3 w-3" />
                                </TooltipButton>
                            </div>
                        </div>
                    </div>

                    <div class="space-y-1.5 mb-3">
                        <div class="flex items-center justify-between">
                            <span :class="cn(
                                'text-[10px] font-bold flex items-center',
                                props.encryptionMode === 'static' ? 'text-violet-700' : 'text-blue-700'
                            )">
                                <Ticket class="w-3 h-3 mr-1.5" /> 版本密钥
                                <span :class="cn(
                                    'text-[9px] font-mono ml-1.5',
                                    props.encryptionMode === 'static' ? 'text-violet-600/60' : 'text-blue-600/60'
                                )">32B</span>
                            </span>
                        </div>
                        <div class="flex flex-wrap items-center gap-1.5 sm:flex-nowrap">
                            <div :class="cn(
                                'flex-1 min-w-0 basis-full sm:basis-auto flex items-center px-2.5 h-7 rounded border font-mono text-[10px] text-muted-foreground truncate',
                                props.encryptionMode === 'static' ? 'border-violet-500/20 bg-background/50' : 'border-blue-500/20 bg-background/50',
                                props.showSecret ? 'select-all' : 'select-none cursor-not-allowed'
                            )">
                                <DecryptedText
                                    v-if="props.selectedVersionKey"
                                    :text="props.selectedVersionKey"
                                    :encrypted="!props.showSecret"
                                    :duration="1500"
                                />
                                <span v-else class="text-muted-foreground/50">选择版本</span>
                            </div>
                            <div class="w-20 shrink-0">
                                <Select aria-label="协商模式版本" :model-value="props.selectedVersionId" @update:model-value="emit('select-version', $event)">
                                    <SelectTrigger aria-label="协商模式版本" :class="cn(
                                        'h-7 text-[10px] bg-background/50 w-full',
                                        props.encryptionMode === 'static' ? 'border-violet-500/20' : 'border-blue-500/20'
                                    )">
                                        <SelectValue placeholder="版本" />
                                    </SelectTrigger>
                                    <SelectContent>
                                        <SelectItem v-for="v in props.versions" :key="v.id" :value="v.id">
                                            {{ v.version }}
                                        </SelectItem>
                                    </SelectContent>
                                </Select>
                            </div>
                            <TooltipButton label="编辑" variant="outline" size="icon" class="h-7 min-w-0 w-auto flex-1 sm:w-7 sm:flex-none"
                                :class="props.encryptionMode === 'static' ? 'border-violet-500/30 hover:bg-violet-500/10' : 'border-blue-500/30 hover:bg-blue-500/10'"
                                @click="emit('edit-version-key')" :disabled="!props.selectedVersionId">
                                <Pencil class="h-3 w-3" />
                            </TooltipButton>
                            <TooltipButton label="重置" variant="outline" size="icon" class="h-7 min-w-0 w-auto flex-1 sm:w-7 sm:flex-none"
                                :class="props.encryptionMode === 'static' ? 'border-violet-500/30 hover:bg-violet-500/10' : 'border-blue-500/30 hover:bg-blue-500/10'"
                                @click="emit('reset-version-key')" :disabled="!props.selectedVersionId || props.versionKeyResetting">
                                <RotateCw class="h-3 w-3" />
                            </TooltipButton>
                            <TooltipButton label="复制" variant="outline" size="icon" class="h-7 min-w-0 w-auto flex-1 sm:w-7 sm:flex-none"
                                :class="props.encryptionMode === 'static' ? 'border-violet-500/30 hover:bg-violet-500/10' : 'border-blue-500/30 hover:bg-blue-500/10'"
                                @click="emit('copy-version-key')" :disabled="!props.selectedVersionKey">
                                <Copy class="h-3 w-3" />
                            </TooltipButton>
                        </div>
                    </div>
                    <p class="text-[10px] text-muted-foreground text-center leading-relaxed">
                        <template v-if="props.encryptionMode === 'static'">
                            服务端公钥直接加密 + AES-128-GCM
                        </template>
                        <template v-else>
                            X2559 ECDH + AES-128-GCM + PFS
                        </template>
                    </p>
                    <p v-if="props.encryptionMode === 'static'" class="text-[9px] text-violet-500/70 text-center">
                        固定密钥协商，低资源消耗的稳定方案
                    </p>
                    <p v-else-if="props.encryptionMode === 'dynamic'" class="text-[9px] text-blue-500/70 text-center">
                        客户端可通过 X-Key-Lifecycle 控制安全级别
                    </p>
                </div>
            </div>
        </CardContent>
    </Card>
</template>
