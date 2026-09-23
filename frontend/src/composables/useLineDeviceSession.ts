import { computed, reactive, ref } from 'vue';
import api from '@/lib/axios';
import { getErrorMessage } from '@/utils/errors';
import {
    LINE_DEVICE_SESSION_KEYS,
    type LineDeviceSessionKey,
    type LineDeviceSessionLimits,
    type LineDeviceSessionResponse,
    type LineDeviceSessionSettings,
} from '@/types/line';

const EMPTY_SETTINGS: LineDeviceSessionSettings = {
    device_quota: 1,
    session_quota: null,
    reissue_ttl_seconds: null,
    rate_limit_rate: null,
    grace_window_seconds: 0,
    pin_policy: 'strict',
    free_rebind_quota: 2,
    rebind_reset_count: 1,
    rebind_reset_unit: 'month',
    rebind_overflow: 'purchase',
    rebind_cost_points: 0,
    rebind_cost_seconds: 86400,
    device_overflow: 'reject',
    device_switch_count: 10,
    device_switch_unit: 'day',
    rebind_strategy: 'mixed',
};

function pickSettings(source: LineDeviceSessionSettings): LineDeviceSessionSettings {
    return {
        device_quota: source.device_quota,
        session_quota: source.session_quota,
        reissue_ttl_seconds: source.reissue_ttl_seconds,
        rate_limit_rate: source.rate_limit_rate,
        grace_window_seconds: source.grace_window_seconds,
        pin_policy: source.pin_policy,
        free_rebind_quota: source.free_rebind_quota,
        rebind_reset_count: source.rebind_reset_count,
        rebind_reset_unit: source.rebind_reset_unit,
        rebind_overflow: source.rebind_overflow,
        rebind_cost_points: source.rebind_cost_points,
        rebind_cost_seconds: source.rebind_cost_seconds,
        device_overflow: source.device_overflow,
        device_switch_count: source.device_switch_count,
        device_switch_unit: source.device_switch_unit,
        rebind_strategy: source.rebind_strategy,
    };
}

/**
 * Loads, edits and saves the device & session settings of one software line.
 *
 * @remarks
 * Keeps the last server snapshot separately from the editable draft so the page's
 * shared footer can ask `isDirty` and `save()` only sends the fields that changed.
 */
export function useLineDeviceSession() {
    const softwareId = ref('');
    const snapshot = ref<LineDeviceSessionSettings | null>(null);
    const draft = reactive<LineDeviceSessionSettings>({ ...EMPTY_SETTINGS });
    const limits = ref<LineDeviceSessionLimits | null>(null);
    const enforced = ref(true);
    const loading = ref(false);
    const loadError = ref('');

    const applyResponse = (data: LineDeviceSessionResponse) => {
        softwareId.value = data.line.software_id;
        snapshot.value = pickSettings(data.line);
        Object.assign(draft, snapshot.value);
        limits.value = data.limits;
        enforced.value = data.enforced;
    };

    const changedKeys = computed<LineDeviceSessionKey[]>(() => {
        const base = snapshot.value;
        if (!base) return [];
        return LINE_DEVICE_SESSION_KEYS.filter(key => draft[key] !== base[key]);
    });

    const isDirty = computed(() => changedKeys.value.length > 0);

    const load = async (id: string) => {
        loading.value = true;
        loadError.value = '';
        try {
            const res = await api.get<LineDeviceSessionResponse>(`/lines/${id}`);
            applyResponse(res.data);
        } catch (error: unknown) {
            snapshot.value = null;
            loadError.value = getErrorMessage(error, '加载设备会话配置失败');
            throw error;
        } finally {
            loading.value = false;
        }
    };

    const update = <K extends LineDeviceSessionKey>(key: K, value: LineDeviceSessionSettings[K]) => {
        draft[key] = value;
    };

    const reset = () => {
        if (snapshot.value) Object.assign(draft, snapshot.value);
    };

    /** Sends only the changed fields; resolves to false when there was nothing to save. */
    const save = async (): Promise<boolean> => {
        if (!softwareId.value || !isDirty.value) return false;
        const body: Partial<LineDeviceSessionSettings> = {};
        for (const key of changedKeys.value) {
            (body as Record<string, unknown>)[key] = draft[key];
        }
        const res = await api.patch<LineDeviceSessionResponse>(`/lines/${softwareId.value}`, body);
        applyResponse(res.data);
        return true;
    };

    return {
        draft,
        limits,
        enforced,
        loading,
        loadError,
        isDirty,
        changedKeys,
        load,
        update,
        reset,
        save,
    };
}
