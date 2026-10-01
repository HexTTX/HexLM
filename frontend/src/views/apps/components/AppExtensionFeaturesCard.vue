/******************************************************************************
 *  File: frontend/src/views/apps/components/AppExtensionFeaturesCard.vue
 *  Description: Vue component AppExtensionFeaturesCard for AppExtensionFeaturesCard, with script setup and template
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
import DecryptedText from '@/components/DecryptedText.vue';
import { TooltipButton } from '@/components/ui/button';
import { computed } from 'vue';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { cn } from '@/lib/utils';
import { tileBase, tileOff, tileOn } from './tileStyles';
import { Cloud, Copy, ExternalLink, Lightbulb, Pencil, RefreshCw, Rocket, Store, Users, Tag, Undo2 } from 'lucide-vue-next';

type SweepAnimation = 'none' | 'enabled' | 'disabled';

interface Props {
    marketEnabled: boolean;
    shopLinkText: string;
    shopLinkEncrypted: boolean;
    shopAliasSaving: boolean;
    promotionEnabled: boolean;
    allowRefundEnabled: boolean;
    cloudEnabled: boolean;
    agentEnabled: boolean;
    marketAnimation: SweepAnimation;
    promotionAnimation: SweepAnimation;
    allowRefundAnimation: SweepAnimation;
    cloudAnimation: SweepAnimation;
    agentAnimation: SweepAnimation;
}

interface Emits {
    (e: 'show-help'): void;
    (e: 'toggle-market', value: boolean): void;
    (e: 'edit-shop-url'): void;
    (e: 'copy-shop-url'): void;
    (e: 'open-shop'): void;
    (e: 'regenerate-shop-key'): void;
    (e: 'toggle-promotion', value: boolean): void;
    (e: 'toggle-refund', value: boolean): void;
    (e: 'toggle-cloud', value: boolean): void;
    (e: 'toggle-agent', value: boolean): void;
}

const props = defineProps<Props>();
const emit = defineEmits<Emits>();

// Refund window in hours, stored per line; capped by the platform refund guard period once that parameter is wired in.
// Without a binding the card keeps its own copy.
const refundWindowModel = defineModel<number>('refundWindowHours', { default: 24 });
const refundWindowHours = computed<string | number>({
    get: () => refundWindowModel.value,
    set: value => { refundWindowModel.value = Number(value); },
});

const refundWindowLocked = computed(() => !props.marketEnabled || !props.allowRefundEnabled);

const prefixClass = 'pointer-events-none absolute inset-y-0 left-3 flex items-center text-xs text-muted-foreground';
const suffixClass = 'pointer-events-none absolute inset-y-0 right-3 flex items-center text-xs text-muted-foreground';
</script>

<template>
    <Card class="app-content-panel shadow-none border-muted/50 hover:border-primary/30 hover:shadow-md hover:shadow-primary/5 transition-all duration-200">
        <CardHeader class="pb-2">
            <CardTitle class="text-lg font-bold flex items-center justify-between">
                <span class="flex items-center">
                    <Rocket class="w-5 h-5 mr-2 text-primary" /> 扩展功能
                </span>
                <Lightbulb @click="emit('show-help')" class="w-4 h-4 text-amber-400/60 hover:text-amber-400 cursor-pointer transition-colors" />
            </CardTitle>
        </CardHeader>
        <CardContent class="space-y-4 pt-1">
            <div class="p-3 rounded-lg border">
                <div class="flex items-center justify-between mb-2">
                    <span class="text-[10px] font-bold text-green-700 uppercase tracking-wider flex items-center">
                        <Store class="w-3 h-3 mr-1.5" /> 在线商城
                    </span>
                    <div
                        @click="emit('toggle-market', !props.marketEnabled)"
                        :class="cn(
                            'flex items-center justify-center px-3 h-6 rounded-md border transition-all cursor-pointer text-[10px] font-bold',
                            props.marketEnabled ? 'border-green-500 bg-green-500/10 text-green-600' : 'border-border/50 bg-background/70 text-muted-foreground hover:border-green-500/20 hover:bg-background/90',
                            props.marketAnimation === 'enabled' ? 'border-sweep-green' : '',
                            props.marketAnimation === 'disabled' ? 'border-sweep-red' : ''
                        )">
                        {{ props.marketEnabled ? '已启用' : '未启用' }}
                    </div>
                </div>

                <div data-testid="shop-link-row" class="flex flex-col items-stretch gap-2 mb-2 sm:flex-row sm:items-center">
                    <span class="text-[10px] font-bold text-muted-foreground uppercase tracking-wider shrink-0">销售链接</span>
                    <div class="flex min-w-0 flex-1 flex-col gap-2 rounded-md bg-muted/10 px-2 py-1 font-mono text-[10px] text-muted-foreground sm:flex-row sm:items-center sm:justify-between">
                        <span class="min-w-0 truncate">
                            <DecryptedText
                                :text="props.shopLinkText"
                                :encrypted="props.shopLinkEncrypted"
                                :duration="2200"
                            />
                        </span>
                        <div data-testid="shop-link-actions" class="grid grid-cols-4 gap-1 sm:flex sm:items-center sm:shrink-0">
                            <TooltipButton label="编辑链接" variant="ghost" size="sm" class="h-5 w-full px-1.5 text-[10px] sm:w-auto" @click="emit('edit-shop-url')" :disabled="!props.marketEnabled || props.shopAliasSaving">
                                <Pencil class="w-3 h-3" />
                            </TooltipButton>
                            <TooltipButton label="重置链接" variant="ghost" size="sm" class="h-5 w-full px-1.5 text-[10px] sm:w-auto" @click="emit('regenerate-shop-key')" :disabled="!props.marketEnabled || props.shopAliasSaving">
                                <RefreshCw class="w-3 h-3" />
                            </TooltipButton>
                            <TooltipButton label="复制链接" variant="ghost" size="sm" class="h-5 w-full px-1.5 text-[10px] sm:w-auto" @click="emit('copy-shop-url')" :disabled="!props.marketEnabled">
                                <Copy class="w-3 h-3" />
                            </TooltipButton>
                            <TooltipButton label="打开链接" variant="ghost" size="sm" class="h-5 w-full px-1.5 text-[10px] sm:w-auto" @click="emit('open-shop')" :disabled="!props.marketEnabled">
                                <ExternalLink class="w-3 h-3" />
                            </TooltipButton>
                        </div>
                    </div>
                </div>

                <!-- One row, three equal columns: promotions, refunds and the refund window. -->
                <div data-testid="market-config-grid" class="grid grid-cols-1 gap-2 sm:grid-cols-3">
                    <button
                        type="button"
                        data-testid="market-promotion-control"
                        :aria-pressed="props.promotionEnabled"
                        :disabled="!props.marketEnabled"
                        :class="cn(
                            tileBase,
                            props.promotionEnabled ? tileOn : tileOff,
                            'disabled:cursor-not-allowed disabled:opacity-50',
                            props.promotionAnimation === 'enabled' && 'border-sweep-green',
                            props.promotionAnimation === 'disabled' && 'border-sweep-red'
                        )"
                        @click="emit('toggle-promotion', !props.promotionEnabled)"
                    >
                        <Tag class="w-3.5 h-3.5 shrink-0" />
                        <span class="whitespace-nowrap text-xs sm:text-sm">优惠活动</span>
                    </button>
                    <button
                        type="button"
                        data-testid="market-refund-control"
                        :aria-pressed="props.allowRefundEnabled"
                        :disabled="!props.marketEnabled"
                        :class="cn(
                            tileBase,
                            props.allowRefundEnabled ? tileOn : tileOff,
                            'disabled:cursor-not-allowed disabled:opacity-50',
                            props.allowRefundAnimation === 'enabled' && 'border-sweep-green',
                            props.allowRefundAnimation === 'disabled' && 'border-sweep-red'
                        )"
                        @click="emit('toggle-refund', !props.allowRefundEnabled)"
                    >
                        <Undo2 class="w-3.5 h-3.5 shrink-0" />
                        <span class="whitespace-nowrap text-xs sm:text-sm">允许退款</span>
                    </button>
                    <div :class="cn('relative min-w-0', refundWindowLocked && 'opacity-50')">
                        <span :class="prefixClass">时限</span>
                        <Input
                            id="market-refund-window"
                            v-model="refundWindowHours"
                            data-testid="market-refund-window"
                            aria-label="退款时限（小时）"
                            type="number"
                            min="1"
                            :disabled="refundWindowLocked"
                            class="h-9 pl-10 pr-10 text-sm font-mono"
                        />
                        <span :class="suffixClass">小时</span>
                    </div>
                </div>
            </div>

            <div class="p-3 rounded-lg border">
                <div class="flex items-center justify-between mb-2">
                    <span class="text-[10px] font-bold text-cyan-700 uppercase tracking-wider flex items-center">
                        <Cloud class="w-3 h-3 mr-1.5" /> 云端业务
                    </span>
                    <div
                        @click="emit('toggle-cloud', !props.cloudEnabled)"
                        :class="cn(
                            'flex items-center justify-center px-3 h-6 rounded-md border transition-all cursor-pointer text-[10px] font-bold',
                            props.cloudEnabled ? 'border-cyan-500 bg-cyan-500/10 text-cyan-600' : 'border-border/50 bg-background/70 text-muted-foreground hover:border-cyan-500/20 hover:bg-background/90',
                            props.cloudAnimation === 'enabled' ? 'border-sweep-green' : '',
                            props.cloudAnimation === 'disabled' ? 'border-sweep-red' : ''
                        )">
                        {{ props.cloudEnabled ? '已启用' : '未启用' }}
                    </div>
                </div>
                <p class="text-[10px] text-muted-foreground leading-relaxed">
                    管动态配置、直链、凭证托管、埋点上报与手动消息；关掉时终端暂停使用，配置都留着。
                </p>
            </div>

            <div class="p-3 rounded-lg border">
                <div class="flex items-center justify-between mb-2">
                    <span class="text-[10px] font-bold text-indigo-700 uppercase tracking-wider flex items-center">
                        <Users class="w-3 h-3 mr-1.5" /> 游商机构
                    </span>
                    <div
                        @click="emit('toggle-agent', !props.agentEnabled)"
                        :class="cn(
                            'flex items-center justify-center px-3 h-6 rounded-md border transition-all cursor-pointer text-[10px] font-bold',
                            props.agentEnabled ? 'border-indigo-500 bg-indigo-500/10 text-indigo-600' : 'border-border/50 bg-background/70 text-muted-foreground hover:border-indigo-500/20 hover:bg-background/90',
                            props.agentAnimation === 'enabled' ? 'border-sweep-green' : '',
                            props.agentAnimation === 'disabled' ? 'border-sweep-red' : ''
                        )">
                        {{ props.agentEnabled ? '已启用' : '未启用' }}
                    </div>
                </div>
                <p class="text-[10px] text-muted-foreground leading-relaxed">
                    开启后可使用代理商管理、代理进货、代理审计等功能，支持多级代理分销体系。
                </p>
            </div>
        </CardContent>
    </Card>
</template>
