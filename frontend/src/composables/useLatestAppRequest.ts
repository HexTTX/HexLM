/******************************************************************************
 *  File: frontend/src/composables/useLatestAppRequest.ts
 *  Description: Frontend module for useLatestAppRequest, exporting AppRequestToken, useLatestAppRequest
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-22
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

export interface AppRequestToken {
  appId: string | null;
  isCurrent: () => boolean;
}

export function useLatestAppRequest(getCurrentAppId: () => string | null) {
  let latestRequestId = 0;

  function start(): AppRequestToken {
    const appId = getCurrentAppId();
    const requestId = ++latestRequestId;

    return {
      appId,
      isCurrent: () => requestId === latestRequestId && getCurrentAppId() === appId,
    };
  }

  return { start };
}
