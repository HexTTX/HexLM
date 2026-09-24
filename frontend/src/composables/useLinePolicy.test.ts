import { beforeEach, describe, expect, it, vi } from 'vitest';
import api from '@/lib/axios';
import { useLinePolicy } from './useLinePolicy';
import { DEFAULT_LINE_SIGNUP, LINE_SIGNUP_KEYS, type LineSignupPolicy } from '@/types/linePolicy';

vi.mock('@/lib/axios', () => ({ default: { get: vi.fn(), put: vi.fn() } }));

const mockedGet = vi.mocked(api.get);
const mockedPut = vi.mocked(api.put);

const stored: LineSignupPolicy = { ...DEFAULT_LINE_SIGNUP, signup_mode: 'mixed', idle_purge_days: 365 };

const createPolicy = () => useLinePolicy<LineSignupPolicy>('signup', LINE_SIGNUP_KEYS, DEFAULT_LINE_SIGNUP, '注册配置');

describe('useLinePolicy', () => {
    beforeEach(() => {
        vi.clearAllMocks();
    });

    it('loads the row into the draft and is clean until edited', async () => {
        mockedGet.mockResolvedValue({ data: { ...stored, updated_at: '2026-09-25T00:00:00Z' } });
        const policy = createPolicy();

        await policy.load('app-1');

        expect(mockedGet).toHaveBeenCalledWith('/lines/app-1/signup');
        expect(policy.draft.signup_mode).toBe('mixed');
        expect(policy.isDirty.value).toBe(false);
        policy.update('agreement_url', 'https://example.com/terms');
        expect(policy.isDirty.value).toBe(true);
        policy.reset();
        expect(policy.isDirty.value).toBe(false);
    });

    it('fills fields the server left out with the defaults', async () => {
        mockedGet.mockResolvedValue({ data: { signup_mode: 'account' } });
        const policy = createPolicy();

        await policy.load('app-1');

        expect(policy.draft.signup_mode).toBe('account');
        expect(policy.draft.scan_issuers).toBe(DEFAULT_LINE_SIGNUP.scan_issuers);
        expect(policy.isDirty.value).toBe(false);
    });

    it('saves the whole row only when dirty and takes the server answer as the new baseline', async () => {
        mockedGet.mockResolvedValue({ data: { ...stored } });
        const policy = createPolicy();
        await policy.load('app-1');

        expect(await policy.save()).toBe(false);
        expect(mockedPut).not.toHaveBeenCalled();

        mockedPut.mockResolvedValue({ data: { ...stored, gift_start: '2026-10-01' } });
        policy.update('gift_start', '2026-10-01');
        expect(await policy.save()).toBe(true);

        expect(mockedPut).toHaveBeenCalledWith('/lines/app-1/signup', { ...stored, gift_start: '2026-10-01' });
        expect(policy.isDirty.value).toBe(false);
    });

    it('reports a load failure and refuses to save without a loaded row', async () => {
        mockedGet.mockRejectedValue({ response: { data: { error: '读取失败' } } });
        const policy = createPolicy();

        await expect(policy.load('app-1')).rejects.toBeTruthy();
        expect(policy.loadError.value).toBe('读取失败');
        policy.update('agreement_url', 'https://example.com/terms');
        expect(await policy.save()).toBe(false);
        expect(mockedPut).not.toHaveBeenCalled();
    });
});
