/******************************************************************************
 *  File: frontend/e2e/helpers/performance-probe.ts
 *  Description: Frontend module for performance-probe, exporting PerformanceProbe
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-06
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import type { Page } from '@playwright/test';
import type {
  PagePerformanceMetrics,
  PerformanceMetric,
  PerformanceSample,
} from '../../src/lib/performance-baseline';

export interface PerformanceProbe {
  beginSample(): Promise<void>;
  markRouteMounted(): Promise<void>;
  markRoutePainted(): Promise<void>;
  endSample(): Promise<PerformanceSample>;
  readPageMetrics(): Promise<PagePerformanceMetrics>;
  dispose(): Promise<void>;
}

type ProbeHost = Window & {
  __hexLmPerformanceProbe?: {
    beginSample: () => void;
    markRouteMounted: () => void;
    markRoutePainted: () => void;
    endSample: () => PerformanceSample;
    readPageMetrics: () => PagePerformanceMetrics;
    dispose: () => void;
  };
};

export async function createPerformanceProbe(page: Page): Promise<PerformanceProbe> {
  await page.evaluate(() => {
    const host = window as ProbeHost;
    host.__hexLmPerformanceProbe?.dispose();

    type EntryType = 'event' | 'layout-shift' | 'largest-contentful-paint' | 'longtask' | 'paint';
    type MemoryLike = { usedJSHeapSize?: number };
    type MetricState = {
      fcp: number | null;
      lcp: number | null;
      cls: number;
      inp: number | null;
      longTasks: number[];
      framesOver34Ms: number;
      maxFrameIntervalMs: number;
      frameSampleCount: number;
      previousFrameAt: number | undefined;
      sampleStartedAt: number | undefined;
      routeMountedAt: number | undefined;
      routePaintedAt: number | undefined;
    };

    const state: MetricState = {
      fcp: null,
      lcp: null,
      cls: 0,
      inp: null,
      longTasks: [],
      framesOver34Ms: 0,
      maxFrameIntervalMs: 0,
      frameSampleCount: 0,
      previousFrameAt: undefined,
      sampleStartedAt: undefined,
      routeMountedAt: undefined,
      routePaintedAt: undefined,
    };
    const observers: PerformanceObserver[] = [];
    const supportedEntryTypes = new Set<EntryType>(
      typeof PerformanceObserver !== 'undefined' && Array.isArray(PerformanceObserver.supportedEntryTypes)
        ? PerformanceObserver.supportedEntryTypes.filter((type): type is EntryType =>
          ['event', 'layout-shift', 'largest-contentful-paint', 'longtask', 'paint'].includes(type),
        )
        : [],
    );
    const observedEntryTypes = new Set<EntryType>();
    let frameHandle: number | undefined;

    const observe = (
      type: EntryType,
      callback: PerformanceObserverCallback,
      options: Record<string, unknown> = {},
    ) => {
      if (!supportedEntryTypes.has(type)) return;
      try {
        const observer = new PerformanceObserver(callback);
        observer.observe({ type, buffered: true, ...options } as PerformanceObserverInit);
        observers.push(observer);
        observedEntryTypes.add(type);
      } catch {
        // Some engines advertise an entry type but reject its options.
      }
    };

    observe('longtask', list => {
      state.longTasks.push(...list.getEntries().map(entry => entry.duration));
    });
    observe('paint', list => {
      for (const entry of list.getEntries()) {
        if (entry.name === 'first-contentful-paint') state.fcp = entry.startTime;
      }
    });
    observe('largest-contentful-paint', list => {
      const entry = list.getEntries().at(-1);
      if (entry) state.lcp = entry.startTime;
    });
    observe('layout-shift', list => {
      for (const entry of list.getEntries()) {
        const layoutShift = entry as PerformanceEntry & { hadRecentInput?: boolean; value?: number };
        if (!layoutShift.hadRecentInput) state.cls += layoutShift.value ?? 0;
      }
    });
    observe('event', list => {
      for (const entry of list.getEntries()) {
        const eventTiming = entry as PerformanceEntry & { duration: number; interactionId?: number };
        if (eventTiming.interactionId && (state.inp === null || eventTiming.duration > state.inp)) {
          state.inp = eventTiming.duration;
        }
      }
    }, { durationThreshold: 16 });

    const sampleFrame = (timestamp: number) => {
      if (state.sampleStartedAt !== undefined) {
        state.frameSampleCount += 1;
        if (state.previousFrameAt !== undefined) {
          const frameInterval = timestamp - state.previousFrameAt;
          state.maxFrameIntervalMs = Math.max(state.maxFrameIntervalMs, frameInterval);
          if (frameInterval > 34) state.framesOver34Ms += 1;
        }
        state.previousFrameAt = timestamp;
      }
      frameHandle = requestAnimationFrame(sampleFrame);
    };
    frameHandle = requestAnimationFrame(sampleFrame);

    const metric = (supported: boolean, value: number | null): PerformanceMetric => ({
      supported,
      value: value !== null && Number.isFinite(value) ? value : null,
    });

    const readMemory = (): PerformanceMetric => {
      const memory = (performance as Performance & { memory?: MemoryLike }).memory;
      return metric(typeof memory?.usedJSHeapSize === 'number', memory?.usedJSHeapSize ?? null);
    };

    const readNavigation = () => {
      const entry = performance.getEntriesByType('navigation')[0] as PerformanceNavigationTiming | undefined;
      if (!entry) {
        return {
          durationMs: metric(false, null),
          domContentLoadedMs: metric(false, null),
          loadEventEndMs: metric(false, null),
        };
      }
      return {
        durationMs: metric(true, entry.duration),
        domContentLoadedMs: metric(true, entry.domContentLoadedEventEnd),
        loadEventEndMs: metric(true, entry.loadEventEnd),
      };
    };

    const readResources = () => {
      const entries = performance.getEntriesByType('resource') as PerformanceResourceTiming[];
      const byInitiatorType: Record<string, { count: number; totalDurationMs: number; maxDurationMs: number }> = {};
      let totalDurationMs = 0;
      let maxDurationMs = 0;
      for (const entry of entries) {
        const duration = Number.isFinite(entry.duration) ? entry.duration : 0;
        const initiatorType = entry.initiatorType || 'other';
        const summary = byInitiatorType[initiatorType] ?? { count: 0, totalDurationMs: 0, maxDurationMs: 0 };
        summary.count += 1;
        summary.totalDurationMs += duration;
        summary.maxDurationMs = Math.max(summary.maxDurationMs, duration);
        byInitiatorType[initiatorType] = summary;
        totalDurationMs += duration;
        maxDurationMs = Math.max(maxDurationMs, duration);
      }
      return {
        supported: typeof performance.getEntriesByType === 'function',
        count: entries.length,
        totalDurationMs,
        maxDurationMs,
        byInitiatorType,
      };
    };

    const readUserExperience = () => {
      const firstContentfulPaint = state.fcp ?? performance.getEntriesByName('first-contentful-paint')[0]?.startTime ?? null;
      const largestContentfulPaint = state.lcp
        ?? performance.getEntriesByType('largest-contentful-paint').at(-1)?.startTime
        ?? null;
      return {
        firstContentfulPaintMs: metric(observedEntryTypes.has('paint'), firstContentfulPaint),
        largestContentfulPaintMs: metric(observedEntryTypes.has('largest-contentful-paint'), largestContentfulPaint),
        cumulativeLayoutShift: metric(observedEntryTypes.has('layout-shift'), state.cls),
        interactionToNextPaintMs: metric(observedEntryTypes.has('event'), state.inp),
      };
    };

    const dispose = () => {
      observers.forEach(observer => observer.disconnect());
      observers.length = 0;
      if (frameHandle !== undefined) cancelAnimationFrame(frameHandle);
      frameHandle = undefined;
      delete host.__hexLmPerformanceProbe;
    };

    host.__hexLmPerformanceProbe = {
      beginSample: () => {
        state.longTasks = [];
        state.framesOver34Ms = 0;
        state.maxFrameIntervalMs = 0;
        state.frameSampleCount = 0;
        state.previousFrameAt = undefined;
        state.sampleStartedAt = performance.now();
        state.routeMountedAt = undefined;
        state.routePaintedAt = undefined;
      },
      markRouteMounted: () => {
        if (state.sampleStartedAt === undefined) throw new Error('performance sample was not started');
        state.routeMountedAt = performance.now();
      },
      markRoutePainted: () => {
        if (state.sampleStartedAt === undefined) throw new Error('performance sample was not started');
        state.routePaintedAt = performance.now();
      },
      endSample: () => {
        if (state.sampleStartedAt === undefined) throw new Error('performance sample was not started');
        const endedAt = performance.now();
        const routeMountedAt = state.routeMountedAt ?? endedAt;
        const routePaintedAt = state.routePaintedAt ?? routeMountedAt;
        const sample: PerformanceSample = {
          routeDurationMs: endedAt - state.sampleStartedAt,
          routeMountDurationMs: routeMountedAt - state.sampleStartedAt,
          routePaintDurationMs: Math.max(0, routePaintedAt - routeMountedAt),
          routeTransitionDurationMs: Math.max(0, endedAt - routePaintedAt),
          longTaskCount: state.longTasks.length,
          longTaskDurationMs: state.longTasks.reduce((total, duration) => total + duration, 0),
          framesOver34Ms: state.framesOver34Ms,
          maxFrameIntervalMs: state.maxFrameIntervalMs,
          domNodeCount: document.querySelectorAll('*').length,
          routeLayerCount: document.querySelectorAll('[data-testid="admin-route-layer"]').length,
          heapUsedBytes: readMemory(),
        };
        state.sampleStartedAt = undefined;
        state.routeMountedAt = undefined;
        state.routePaintedAt = undefined;
        state.previousFrameAt = undefined;
        return sample;
      },
      readPageMetrics: () => ({
        navigation: readNavigation(),
        resources: readResources(),
        userExperience: readUserExperience(),
      }),
      dispose,
    };
  });

  return {
    beginSample: () => page.evaluate(() => {
      const probe = (window as ProbeHost).__hexLmPerformanceProbe;
      if (!probe) throw new Error('performance probe is unavailable');
      probe.beginSample();
    }),
    markRouteMounted: () => page.evaluate(() => {
      const probe = (window as ProbeHost).__hexLmPerformanceProbe;
      if (!probe) throw new Error('performance probe is unavailable');
      probe.markRouteMounted();
    }),
    markRoutePainted: () => page.evaluate(() => {
      const probe = (window as ProbeHost).__hexLmPerformanceProbe;
      if (!probe) throw new Error('performance probe is unavailable');
      probe.markRoutePainted();
    }),
    endSample: () => page.evaluate(() => {
      const probe = (window as ProbeHost).__hexLmPerformanceProbe;
      if (!probe) throw new Error('performance probe is unavailable');
      return probe.endSample();
    }),
    readPageMetrics: () => page.evaluate(() => {
      const probe = (window as ProbeHost).__hexLmPerformanceProbe;
      if (!probe) throw new Error('performance probe is unavailable');
      return probe.readPageMetrics();
    }),
    dispose: () => page.evaluate(() => {
      (window as ProbeHost).__hexLmPerformanceProbe?.dispose();
    }),
  };
}
