/**
 * 应用数据加载 Composable
 * 用于统一处理应用切换时的数据加载逻辑
 */

import { ref, watch, computed, type Ref } from 'vue';
import { useAppStore } from '@/stores/app';
import { useToast } from '@/composables/useToast';

interface UseAppDataOptions<T> {
    // 数据加载函数，接收 appId 返回 Promise<T[]>
    fetchFn: (appId: string) => Promise<T[]>;
    // 是否立即加载
    immediate?: boolean;
    // 初始数据
    initialData?: T[];
    // 加载成功回调
    onSuccess?: (data: T[]) => void;
    // 加载失败回调
    onError?: (error: Error) => void;
}

interface UseAppDataReturn<T> {
    // 数据
    data: Ref<T[]>;
    // 加载状态
    loading: Ref<boolean>;
    // 错误信息
    error: Ref<Error | null>;
    // 手动刷新
    refresh: () => Promise<void>;
    // 当前应用ID
    currentAppId: Ref<string | null>;
}

/**
 * 应用数据加载 Hook
 * @param options 配置选项
 */
export function useAppData<T>(options: UseAppDataOptions<T>): UseAppDataReturn<T> {
    const { fetchFn, immediate = true, initialData = [], onSuccess, onError } = options;

    const appStore = useAppStore();
    const toast = useToast();

    const data = ref<T[]>(initialData) as Ref<T[]>;
    const loading = ref(false);
    const error = ref<Error | null>(null);

    const loadData = async (appId: string) => {
        if (!appId) return;

        loading.value = true;
        error.value = null;

        try {
            const result = await fetchFn(appId);
            data.value = result;
            onSuccess?.(result);
        } catch (err) {
            const e = err instanceof Error ? err : new Error(String(err));
            error.value = e;
            onError?.(e);
            toast.error('数据加载失败');
            console.error('Failed to load data:', e);
        } finally {
            loading.value = false;
        }
    };

    const refresh = async () => {
        if (appStore.currentAppId) {
            await loadData(appStore.currentAppId);
        }
    };

    // 监听应用切换
    watch(
        () => appStore.currentAppId,
        (newAppId) => {
            if (newAppId) {
                loadData(newAppId);
            }
        },
        { immediate }
    );

    // 直接返回 store 的响应式引用，避免创建快照
    return {
        data,
        loading,
        error,
        refresh,
        currentAppId: computed(() => appStore.currentAppId) as Ref<string | null>
    };
}

/**
 * 简化版：仅监听应用切换，不自动加载数据
 * 适用于需要手动控制加载时机的场景
 */
export function useAppWatch(callback: (appId: string) => void, immediate = true) {
    const appStore = useAppStore();

    watch(
        () => appStore.currentAppId,
        (newAppId) => {
            if (newAppId) {
                callback(newAppId);
            }
        },
        { immediate }
    );

    return {
        currentAppId: appStore.currentAppId,
        currentApp: appStore.currentApp
    };
}
