import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { consumeExplicitLogout, markExplicitLogout, requestServerLogout } from './session';

describe('session logout helpers', () => {
  beforeEach(() => {
    localStorage.clear();
    consumeExplicitLogout();
    vi.spyOn(console, 'error').mockImplementation(() => undefined);
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it('tracks explicit logout once and clears after consumption', () => {
    expect(consumeExplicitLogout()).toBe(false);

    markExplicitLogout();
    expect(consumeExplicitLogout()).toBe(true);
    expect(consumeExplicitLogout()).toBe(false);
  });

  it('expires the explicit logout marker after the suppression window', () => {
    vi.useFakeTimers();
    markExplicitLogout();

    vi.advanceTimersByTime(15_000);
    expect(consumeExplicitLogout()).toBe(false);
  });

  it('posts /auth/logout with keepalive, auth, and csrf headers and marks explicit logout', async () => {
    localStorage.setItem('csrf_token', 'csrf-logout');
    const fetchMock = vi.fn().mockResolvedValue({ ok: true });
    vi.stubGlobal('fetch', fetchMock);

    await requestServerLogout('token-1');

    expect(fetchMock).toHaveBeenCalledWith('/auth/logout', expect.objectContaining({
      method: 'POST',
      credentials: 'include',
      keepalive: true,
      headers: expect.objectContaining({
        'Content-Type': 'application/json',
        Authorization: 'Bearer token-1',
        'X-CSRF-Token': 'csrf-logout',
      }),
    }));
    expect(consumeExplicitLogout()).toBe(true);
  });

  it('resolves within the bounded timeout and aborts when /auth/logout hangs', async () => {
    vi.useFakeTimers();
    let capturedSignal: AbortSignal | undefined;
    const fetchMock = vi.fn((_url: string, init?: RequestInit) => {
      capturedSignal = init?.signal ?? undefined;
      return new Promise(() => undefined);
    });
    vi.stubGlobal('fetch', fetchMock);

    let settled = false;
    const logoutPromise = requestServerLogout('token-2', 500).then(() => {
      settled = true;
    });

    await vi.advanceTimersByTimeAsync(499);
    expect(settled).toBe(false);
    expect(capturedSignal?.aborted).toBe(false);

    await vi.advanceTimersByTimeAsync(1);
    await logoutPromise;
    expect(settled).toBe(true);
    expect(capturedSignal?.aborted).toBe(true);
  });

  it('swallows network errors without throwing', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new Error('offline')));

    await expect(requestServerLogout('token-3')).resolves.toBeUndefined();
    expect(consumeExplicitLogout()).toBe(true);
  });
});
