<script setup lang="ts">
import { ref, onMounted } from 'vue';
import { useRouter } from 'vue-router';
import { Button } from '@/components/ui/button';
import { Hexagon, ArrowRight, Shield, Zap, Globe, Lock, Sun, Moon } from 'lucide-vue-next';
import { publicApi } from '@/lib/axios';
import { usePublicEntryTheme } from '@/composables/usePublicEntryTheme';

const router = useRouter();
const loading = ref(true);
const entering = ref(false);
const installed = ref(true);

const { isDark, setLight, setDark } = usePublicEntryTheme();

onMounted(async () => {
    try {
        const res = await publicApi.get('/api/install/status');
        installed.value = res.data?.installed === true;
    } catch {
        installed.value = true;
    } finally {
        loading.value = false;
    }
});

const handleEnter = async () => {
    entering.value = true;
    // 等待动画播放
    await new Promise(resolve => setTimeout(resolve, 600));
    if (!installed.value) {
        router.push('/install');
    } else {
        router.push('/login');
    }
};

const features = [
    { icon: Shield, title: '安全加密', desc: '多层加密保护' },
    { icon: Zap, title: '高效稳定', desc: '毫秒级响应' },
    { icon: Globe, title: '云端同步', desc: '数据实时同步' },
    { icon: Lock, title: '权限管理', desc: '精细化权限控制' },
];
</script>

<template>
    <div class="min-h-screen relative overflow-hidden flex items-center justify-center bg-slate-100 dark:bg-gradient-to-br dark:from-slate-950 dark:via-slate-900 dark:to-slate-950">
        <!-- 动态渐变背景 -->
        <div class="absolute inset-0 bg-gradient-to-br from-slate-100 via-white to-slate-200 dark:from-slate-950 dark:via-slate-900 dark:to-slate-950">
            <!-- 渐变光晕 -->
            <div class="absolute top-0 left-1/4 w-96 h-96 bg-emerald-200/50 dark:bg-emerald-500/20 rounded-full blur-3xl animate-pulse"></div>
            <div class="absolute bottom-0 right-1/4 w-96 h-96 bg-emerald-100/30 dark:bg-emerald-500/10 rounded-full blur-3xl animate-pulse" style="animation-delay: 1s;"></div>
            <div class="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-[800px] h-[800px] bg-emerald-50/20 dark:bg-emerald-500/5 rounded-full blur-3xl"></div>
        </div>

        <!-- 浮动几何图形 -->
        <div class="absolute inset-0 overflow-hidden pointer-events-none">
            <div
                v-for="i in 8"
                :key="i"
                class="absolute opacity-[0.03] dark:opacity-[0.03]"
                :style="{
                    left: (i * 12) % 100 + '%',
                    top: (i * 15) % 100 + '%',
                    width: 60 + (i * 20) + 'px',
                    height: 60 + (i * 20) + 'px',
                    animation: `float ${8 + i}s ease-in-out infinite`,
                    animationDelay: i * 0.5 + 's',
                }"
            >
                <Hexagon class="w-full h-full text-slate-800 dark:text-white" />
            </div>
        </div>

        <!-- 主内容 -->
        <div 
            class="relative z-10 text-center px-4 max-w-2xl transition-all duration-500"
            :class="entering ? 'opacity-0 scale-95' : 'opacity-100 scale-100'"
        >
            <!-- Logo -->
            <div class="mb-8 flex justify-center">
                <div class="relative">
                    <div class="w-28 h-28 rounded-3xl bg-emerald-100 dark:bg-emerald-500/20 border border-slate-200 dark:border-white/10 flex items-center justify-center shadow-2xl shadow-emerald-200/50 dark:shadow-emerald-500/20 transform hover:scale-105 transition-transform duration-500">
                        <svg class="w-16 h-16 text-slate-800 dark:text-white" viewBox="0 0 200 200" xmlns="http://www.w3.org/2000/svg">
                            <path fill="#33A95B" d="M102.3,74.78c14.89,9.06,15.28,25.6,14.68,36.06c-0.12,2.11,2.71,2.87,3.68,1c0.96-1.85,1.78-3.78,2.44-5.76c0.95-2.84,4.67-3.47,6.48-1.09c3.33,4.37,5.12,9.73,5.08,15.23c0,18.91-15.32,34.23-34.23,34.23s-34.21-15.32-34.21-34.21C68,104.13,90.44,91.21,95.42,77.23C96.43,74.42,99.76,73.23,102.3,74.78z"/>
                            <path fill="currentColor" d="M99.66,164.37c-5.37,0-11.18-0.92-16.89-2.68c-6.95-2.14-13.28-5.37-18.82-9.59c-9.67-7.36-21.28-21.31-21.72-45.96c-0.05-0.9-0.34-7.43,2.18-16.1c2.44-8.4,8.1-20.55,21.21-30.7c1.27-0.99,2.93-1.31,4.55-0.88c1.83,0.48,3.42,1.87,4.15,3.62c0.79,1.89,1.72,2.16,2.07,2.2c-0.03,0-0.06,0.01-0.01,0.01h0.01c0.43-0.12,2.37-0.79,4.88-3.48c4.95-5.33,8.07-14.12,9.82-20.55c0.41-1.52,1.46-2.83,2.87-3.61c1.4-0.77,2.99-0.93,4.47-0.47c3.61,1.13,10.15,4.59,16.71,10.64c5.28,4.87,12.27,13.06,15.61,24.41c0.46,1.55-0.43,3.18-1.98,3.64c-1.55,0.46-3.18-0.43-3.64-1.98c-2.96-10.07-9.23-17.39-13.96-21.76c-6.19-5.71-11.93-8.54-14.41-9.33c-0.01,0.01-0.02,0.01-0.02,0.02C89.7,67.77,78.43,69.95,77.17,70.11c-0.68,0.08-5.66,0.45-8.25-5.76c-0.01-0.03-0.04-0.06-0.06-0.09c-9.26,7.27-15.56,16.42-18.75,27.18c-2.42,8.19-2.03,14.31-2.02,14.37c0,0.05,0.01,0.11,0.01,0.16c0.16,9.51,2.14,18.03,5.87,25.33c3.24,6.33,7.79,11.76,13.54,16.14c10.73,8.18,23.53,11.07,32.2,11.07c0.23,0,0.45,0,0.67-0.01c8.21-0.14,15.75-1.73,22.43-4.72c5.88-2.63,11.12-6.36,15.58-11.08c10.55-11.16,14.89-25.92,14.51-35.58c-0.01-0.13-0.01-0.27,0-0.41c0.7-22.7-10.68-35.31-17.52-40.82c-1.26-1.01-1.46-2.86-0.45-4.12c1.01-1.26,2.86-1.46,4.12-0.45c3.77,3.03,9.13,8.29,13.3,16.2c4.58,8.67,6.73,18.55,6.4,29.36c0.43,10.89-4.39,27.43-16.11,39.83c-4.99,5.28-10.86,9.45-17.44,12.4c-7.4,3.31-15.72,5.08-24.72,5.24C100.21,164.37,99.93,164.37,99.66,164.37z"/>
                        </svg>
                    </div>
                    <!-- 光环效果 -->
                    <div class="absolute inset-0 rounded-3xl border border-emerald-300/50 dark:border-emerald-500/30 animate-ping opacity-20"></div>
                </div>
            </div>

            <!-- 标题 -->
            <h1 class="text-5xl md:text-6xl font-black text-slate-800 dark:text-white mb-4 tracking-tight">
                Hex<span class="text-emerald-500 dark:text-emerald-400">LM</span>
            </h1>
            <p class="text-xl md:text-2xl text-slate-600 dark:text-white/60 mb-2 font-light">
                授权管理平台
            </p>
            <p class="text-sm text-slate-500 dark:text-white/40 mb-12">
                安全 · 稳定 · 高效
            </p>

            <!-- 特性卡片 -->
            <div class="grid grid-cols-2 md:grid-cols-4 gap-3 mb-12">
                <div
                    v-for="feature in features"
                    :key="feature.title"
                    class="group p-4 rounded-xl bg-white/80 dark:bg-white/5 border border-slate-200 dark:border-white/10 backdrop-blur-sm hover:bg-white dark:hover:bg-white/10 hover:border-emerald-300 dark:hover:border-emerald-500/30 shadow-sm dark:shadow-none transition-all duration-300"
                >
                    <component
                        :is="feature.icon"
                        class="w-6 h-6 text-emerald-500 dark:text-emerald-400 mx-auto mb-2 group-hover:scale-110 transition-transform"
                    />
                    <h3 class="text-sm font-semibold text-slate-800 dark:text-white mb-1">{{ feature.title }}</h3>
                    <p class="text-xs text-slate-500 dark:text-white/50">{{ feature.desc }}</p>
                </div>
            </div>

            <!-- 进入按钮 -->
            <Button
                size="lg"
                class="px-12 h-14 text-lg font-semibold bg-emerald-500 hover:bg-emerald-600 shadow-xl shadow-emerald-500/30 hover:shadow-2xl hover:shadow-emerald-500/40 transition-all duration-300"
                :disabled="loading || entering"
                @click="handleEnter"
            >
                <span v-if="loading" class="flex items-center gap-2">
                    <svg class="animate-spin h-5 w-5" viewBox="0 0 24 24">
                        <circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4" fill="none"></circle>
                        <path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"></path>
                    </svg>
                    检测中...
                </span>
                <span v-else-if="entering" class="flex items-center gap-2">
                    <ArrowRight class="w-5 h-5 animate-bounce" />
                    正在进入...
                </span>
                <span v-else class="flex items-center gap-2">
                    进入系统
                    <ArrowRight class="w-5 h-5" />
                </span>
            </Button>

            <!-- 底部信息 -->
            <p class="text-xs text-slate-400 dark:text-white/30 mt-8">
                © 2024 HexLM. All rights reserved.
            </p>
        </div>
        
        <!-- 主题切换按钮 -->
        <button
            v-if="isDark"
            @click="setLight"
            class="absolute top-4 right-4 p-3 rounded-full bg-white/80 dark:bg-slate-800/80 border border-slate-200 dark:border-slate-700 shadow-lg hover:scale-110 transition-transform duration-200"
        >
            <Sun class="w-5 h-5 text-amber-500" />
        </button>
        <button
            v-else
            @click="setDark"
            class="absolute top-4 right-4 p-3 rounded-full bg-white/80 dark:bg-slate-800/80 border border-slate-200 dark:border-slate-700 shadow-lg hover:scale-110 transition-transform duration-200"
        >
            <Moon class="w-5 h-5 text-slate-600" />
        </button>
    </div>
</template>

<style>
@keyframes float {
    0%, 100% {
        transform: translateY(0) rotate(0deg);
    }
    50% {
        transform: translateY(-20px) rotate(5deg);
    }
}
</style>
