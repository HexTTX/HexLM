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
