import { computed, reactive, ref, type UnwrapRef } from 'vue';
import api from '@/lib/axios';
import { getErrorMessage } from '@/utils/errors';

/**
 * Loads, edits and saves one whole-row policy of a software line (`/lines/:sid/<path>`).
 *
 * @remarks
 * Same shape as useLineDeviceSession: the last server snapshot is kept apart from the
 * editable draft, so the page footer can ask `isDirty`. Saving sends the whole row.
 */
export function useLinePolicy<T extends object>(path: string, keys: readonly (keyof T)[], defaults: T, label: string) {
    const softwareId = ref('');
    const snapshot = ref<T | null>(null) as { value: T | null };
    const draft = reactive({ ...defaults }) as UnwrapRef<T> & T;
    const loading = ref(false);
    const loadError = ref('');

    // Values are copied deeply so list fields in the draft never share arrays with the snapshot.
    const pick = (source: T): T => {
        const picked = { ...defaults };
        for (const key of keys) picked[key] = JSON.parse(JSON.stringify(source[key] ?? defaults[key]));
        return picked;
    };
    const sameValue = (left: unknown, right: unknown) => JSON.stringify(left) === JSON.stringify(right);

    const apply = (id: string, data: T) => {
        softwareId.value = id;
        snapshot.value = pick(data);
        Object.assign(draft, pick(snapshot.value));
    };

    const isDirty = computed(() => {
        const base = snapshot.value;
        return base !== null && keys.some(key => !sameValue(draft[key], base[key]));
    });

    const load = async (id: string) => {
        loading.value = true;
        loadError.value = '';
        try {
            const res = await api.get<T>(`/lines/${id}/${path}`);
            apply(id, res.data);
        } catch (error: unknown) {
            snapshot.value = null;
            loadError.value = getErrorMessage(error, `加载${label}失败`);
            throw error;
        } finally {
            loading.value = false;
        }
    };

    const update = <K extends keyof T>(key: K, value: T[K]) => {
        (draft as T)[key] = value;
    };

    const reset = () => {
        if (snapshot.value) Object.assign(draft, pick(snapshot.value));
    };

    /** Sends the whole row; resolves to false when there was nothing to save. */
    const save = async (): Promise<boolean> => {
        if (!softwareId.value || !isDirty.value) return false;
        const res = await api.put<T>(`/lines/${softwareId.value}/${path}`, pick(draft as T));
        apply(softwareId.value, res.data);
        return true;
    };

    return { draft, loading, loadError, isDirty, load, update, reset, save };
}
