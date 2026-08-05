<script setup lang="ts">
import { ref, onMounted } from 'vue';
import { useRouter } from 'vue-router';
import { Button } from '@/components/ui/button';
import { Hexagon, ArrowRight, Shield, Zap, Globe, Lock, Sun, Moon } from 'lucide-vue-next';
import { publicApi } from '@/lib/axios';
import { usePublicEntryTheme } from '@/composables/usePublicEntryTheme';
import HexLMBrandMark from '@/components/HexLMBrandMark.vue';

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
                <HexLMBrandMark data-testid="welcome-brand-icon" class="welcome-brand-icon w-24 h-24 animate-heartbeat text-slate-800 dark:text-white drop-shadow-lg" view-box="36 34 128 134" />
            </div>

            <!-- 标题 -->
            <h1 class="text-5xl md:text-6xl font-black text-slate-800 dark:text-white mb-4 tracking-tight">
                Hex<span class="text-hexlm-brand-accent">LM</span>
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
                © 2025 Hex<span class="text-hexlm-brand-accent">LM</span>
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
.welcome-brand-icon.animate-heartbeat {
    transform-origin: center;
}

.welcome-brand-icon.animate-heartbeat:hover {
    animation: heartbeat 2s ease-in-out infinite;
}

@keyframes heartbeat {
    0%, 100% { transform: scale(1); }
    14% { transform: scale(1.15); }
    28% { transform: scale(1); }
    42% { transform: scale(1.1); }
    56% { transform: scale(1); }
}

@keyframes float {
    0%, 100% {
        transform: translateY(0) rotate(0deg);
    }
    50% {
        transform: translateY(-20px) rotate(5deg);
    }
}
</style>
