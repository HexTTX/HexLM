/******************************************************************************
 *  File: frontend/src/views/cloud/CloudConfigKeyReconciliationCases.vue
 *  Description: Vue component CloudConfigKeyReconciliationCases for CloudConfigKeyReconciliationCases, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-30
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

<script setup lang="ts">
import { Check, TriangleAlert } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'

interface CloudConfigItem {
  id: string
  key: string
  value: string
  type: string
}

interface CloudConfigKeyReconciliationCase {
  key: string
  config_ids: string
}

const props = defineProps<{
  cases: CloudConfigKeyReconciliationCase[]
  configs: CloudConfigItem[]
  resolvingConfigID: string
}>()

const emit = defineEmits<{
  resolve: [key: string, configID: string]
}>()

const candidatesFor = (reconciliationCase: CloudConfigKeyReconciliationCase) => reconciliationCase.config_ids
  .split(',')
  .map(id => id.trim())
  .filter(Boolean)
  .map(id => props.configs.find(config => config.id === id))
  .filter((config): config is CloudConfigItem => config !== undefined)
</script>

<template>
  <section class="border border-amber-500/40 bg-amber-500/5 p-3" aria-live="polite">
    <div class="flex items-start gap-2">
      <TriangleAlert class="mt-0.5 size-4 shrink-0 text-amber-600" aria-hidden="true" />
      <div class="min-w-0">
        <p class="text-sm font-medium">历史配置键冲突</p>
        <p class="mt-1 text-xs text-muted-foreground">请选择确认后的配置值恢复下发。</p>
      </div>
    </div>

    <div
      v-for="reconciliationCase in cases"
      :key="reconciliationCase.key"
      :data-testid="`cloud-config-reconciliation-case-${reconciliationCase.key}`"
      class="mt-3 border-t border-amber-500/30 pt-3"
    >
      <code class="text-sm font-medium">{{ reconciliationCase.key }}</code>
      <div class="mt-2 space-y-2">
        <div
          v-for="config in candidatesFor(reconciliationCase)"
          :key="config.id"
          class="flex min-w-0 items-center gap-3 border border-border/70 bg-background/70 px-2.5 py-2"
        >
          <div class="min-w-0 flex-1">
            <p class="truncate font-mono text-xs">{{ config.value || '（空值）' }}</p>
            <p class="mt-0.5 text-[11px] text-muted-foreground">{{ config.type }}</p>
          </div>
          <Button
            size="sm"
            variant="outline"
            :data-testid="`cloud-config-reconciliation-resolve-${config.id}`"
            :disabled="resolvingConfigID !== ''"
            @click="emit('resolve', reconciliationCase.key, config.id)"
          >
            <Check class="size-3.5" />
            采用此配置
          </Button>
        </div>
      </div>
    </div>
  </section>
</template>
