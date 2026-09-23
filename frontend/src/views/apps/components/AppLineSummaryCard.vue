<script setup lang="ts">
// AppLineSummaryCard: placeholder for the line summary (delivery form, payment config, store link) on the basic tab.
import type { Component } from 'vue';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Banknote, LayoutList, Link2, ShieldCheck } from 'lucide-vue-next';

const ITEMS: { key: string; label: string; hint: string; icon: Component }[] = [
    { key: 'delivery', label: '交付形态', hint: '按是否配置云端函数自动标出', icon: ShieldCheck },
    { key: 'payment', label: '收款配置', hint: '每种钱包使用的商户配置', icon: Banknote },
    { key: 'store', label: '商城链接', hint: '会长自己的专属链接', icon: Link2 },
];
</script>

<template>
    <Card data-testid="app-line-summary-card" class="app-content-panel min-w-0 shadow-none border-muted/50 hover:border-primary/30 hover:shadow-md hover:shadow-primary/5 transition-all duration-200">
        <CardHeader class="pb-2">
            <CardTitle class="text-lg font-bold flex items-center justify-between">
                <span class="flex items-center">
                    <LayoutList class="w-5 h-5 mr-2 text-primary" /> 软件线概况
                </span>
                <span class="rounded-md bg-primary/10 px-2 py-0.5 text-[10px] font-bold text-primary">即将开放</span>
            </CardTitle>
        </CardHeader>
        <CardContent class="space-y-2 pt-1">
            <div
                v-for="item in ITEMS"
                :key="item.key"
                :data-testid="`app-line-summary-${item.key}`"
                class="flex items-center gap-3 rounded-lg border border-dashed border-border/60 bg-muted/10 px-3 py-2.5"
            >
                <component :is="item.icon" class="w-4 h-4 shrink-0 text-muted-foreground" />
                <div class="min-w-0">
                    <p class="text-xs font-bold text-foreground">{{ item.label }}</p>
                    <p class="text-[10px] leading-relaxed text-muted-foreground">{{ item.hint }}</p>
                </div>
            </div>
        </CardContent>
    </Card>
</template>
