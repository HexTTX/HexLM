/******************************************************************************
 *  File: frontend/src/lib/session.ts
 *  Description: Frontend module for session, exporting requestServerLogout
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-29
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

const LOGOUT_REQUEST_TIMEOUT_MS = 2500;
const EXPLICIT_LOGOUT_SUPPRESS_MS = 10_000;

let explicitLogoutUntil = 0;

// Suppresses the login route's auto-restore pass right after a user-initiated logout
// so an in-flight /auth/logout cannot race against /auth/refresh.
export function markExplicitLogout(): void {
  explicitLogoutUntil = Date.now() + EXPLICIT_LOGOUT_SUPPRESS_MS;
}

export function consumeExplicitLogout(): boolean {
  if (explicitLogoutUntil === 0) return false;
  const active = Date.now() <= explicitLogoutUntil;
  explicitLogoutUntil = 0;
  return active;
}

export async function requestServerLogout(token: string, timeoutMs = LOGOUT_REQUEST_TIMEOUT_MS): Promise<void> {
  markExplicitLogout();
  const csrfToken = localStorage.getItem('csrf_token');
  const controller = typeof AbortController !== 'undefined' ? new AbortController() : null;
  let timer: ReturnType<typeof setTimeout> | null = null;

  try {
    const requestPromise = fetch('/auth/logout', {
      method: 'POST',
      credentials: 'include',
      keepalive: true,
      ...(controller ? { signal: controller.signal } : {}),
      headers: {
        'Content-Type': 'application/json',
        ...(token ? { Authorization: `Bearer ${token}` } : {}),
        ...(csrfToken ? { 'X-CSRF-Token': csrfToken } : {}),
      },
      body: JSON.stringify({}),
    })
      .then(() => undefined)
      .catch((error: unknown) => {
        if (!controller?.signal.aborted) {
          console.error('Logout request failed:', error);
        }
      });

    if (timeoutMs > 0) {
      await new Promise<void>((resolve) => {
        timer = setTimeout(() => {
          controller?.abort();
          resolve();
        }, timeoutMs);
        void requestPromise.then(() => resolve());
      });
    } else {
      await requestPromise;
    }
  } catch (error) {
    console.error('Logout request failed:', error);
  } finally {
    if (timer !== null) {
      clearTimeout(timer);
    }
  }
}
