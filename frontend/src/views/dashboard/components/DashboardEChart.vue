/******************************************************************************
 *  File: frontend/src/views/dashboard/components/DashboardEChart.vue
 *  Description: Vue component DashboardEChart for DashboardEChart, with script setup and template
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
import { use } from 'echarts/core';
import { LineChart, MapChart } from 'echarts/charts';
import { GridComponent, LegendComponent, TooltipComponent, VisualMapComponent } from 'echarts/components';
import { CanvasRenderer } from 'echarts/renderers';
import VChart from 'vue-echarts';

use([CanvasRenderer, LineChart, MapChart, GridComponent, TooltipComponent, LegendComponent, VisualMapComponent]);

defineProps<{
    option: Record<string, unknown>;
    autoresize?: boolean;
}>();

const emit = defineEmits<{
    click: [payload: { seriesType?: string; name?: string }];
}>();
</script>

<template>
    <VChart
        :option="option"
        :autoresize="autoresize"
        @click="emit('click', $event)"
    />
</template>
