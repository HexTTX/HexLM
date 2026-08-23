/******************************************************************************
 *  File: frontend/src/views/NotFound.vue
 *  Description: Vue component NotFound for NotFound, with script setup and template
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
import { RouterLink } from 'vue-router';
import { ArrowLeft, Hexagon } from 'lucide-vue-next';
import { Button } from '@/components/ui/button';
</script>

<template>
  <div class="public-entry-viewport relative overflow-hidden">
    <div class="absolute inset-0 bg-gradient-to-br from-slate-950 via-slate-900 to-slate-950">
      <div class="absolute top-0 left-1/4 w-96 h-96 bg-primary/20 rounded-full blur-3xl animate-pulse"></div>
      <div class="absolute bottom-0 right-1/4 w-96 h-96 bg-primary/10 rounded-full blur-3xl animate-pulse" style="animation-delay: 1s;"></div>
      <div class="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-[600px] h-[600px] bg-primary/5 rounded-full blur-3xl"></div>
    </div>

    <div class="absolute inset-0 overflow-hidden pointer-events-none opacity-10">
      <Hexagon class="absolute top-20 left-[12%] w-16 h-16 text-white" />
      <Hexagon class="absolute top-1/3 right-[18%] w-24 h-24 text-white" />
      <Hexagon class="absolute bottom-24 left-1/4 w-20 h-20 text-white" />
      <Hexagon class="absolute bottom-1/3 right-[10%] w-14 h-14 text-white" />
    </div>

    <div class="relative z-10 min-h-full flex items-center justify-center p-4">
      <div class="w-full max-w-2xl text-center py-20">
        <div class="inline-flex items-center gap-2 px-4 py-2 rounded-full bg-white/10 backdrop-blur-sm border border-white/20 mb-6">
          <span class="text-sm text-white/80">请求的页面不可访问</span>
        </div>

        <div class="text-8xl md:text-9xl font-bold text-white/20 mb-4">404</div>
        <h1 class="text-3xl md:text-4xl font-bold text-white mb-3">页面不存在</h1>
        <p class="text-white/60 text-lg mb-8">请检查链接是否正确，或返回首页继续浏览。</p>

        <Button as-child size="lg" class="px-8 h-11 bg-primary hover:bg-primary/90">
          <RouterLink to="/">
            <ArrowLeft class="w-4 h-4 mr-2" />
            返回首页
          </RouterLink>
        </Button>
      </div>
    </div>
  </div>
</template>
