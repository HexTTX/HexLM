/******************************************************************************
 *  File: frontend/src/lib/performance-baseline.test.ts
 *  Description: Frontend module for performance-baseline test, with helpers and types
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

import { describe, expect, it } from 'vitest';
import {
  DEFAULT_PERFORMANCE_THRESHOLDS,
  createPerformanceReport,
  evaluatePerformanceThresholds,
  percentile,
  summarizePerformanceSamples,
  summarizeTrend,
  type PerformanceMetric,
  type PerformanceSample,
} from './performance-baseline';

const supported = (value: number): PerformanceMetric => ({ supported: true, value });
const unsupported = (): PerformanceMetric => ({ supported: false, value: null });

function sample(overrides: Partial<PerformanceSample> = {}): PerformanceSample {
  return {
    routeDurationMs: 100,
    routeMountDurationMs: 60,
    routeTransitionDurationMs: 40,
    routePaintDurationMs: 20,
    longTaskCount: 1,
    longTaskDurationMs: 40,
    framesOver34Ms: 0,
    maxFrameIntervalMs: 20,
    domNodeCount: 1000,
    routeLayerCount: 1,
    heapUsedBytes: unsupported(),
    ...overrides,
  };
}

describe('performance baseline metrics', () => {
  it('returns null for an empty percentile input and selects the nearest rank', () => {
    expect(percentile([], 0.95)).toBeNull();
    expect(percentile([10, 20, 30, 40], 0.5)).toBe(20);
    expect(percentile([10, 20, 30, 40], 0.95)).toBe(40);
  });

  it('summarizes first, last, extrema and monotonic growth for a sample series', () => {
    expect(summarizeTrend([100, 110, 125])).toEqual({
      supported: true,
      first: 100,
      last: 125,
      min: 100,
      max: 125,
      delta: 25,
      monotonicIncrease: true,
    });
    expect(summarizeTrend([100, 90, 95]).monotonicIncrease).toBe(false);
    expect(summarizeTrend([])).toEqual({
      supported: false,
      first: null,
      last: null,
      min: null,
      max: null,
      delta: null,
      monotonicIncrease: false,
    });
  });

  it('ignores unsupported heap metrics when evaluating thresholds', () => {
    const violations = evaluatePerformanceThresholds([sample({
      heapUsedBytes: unsupported(),
    })], DEFAULT_PERFORMANCE_THRESHOLDS);

    expect(violations.some(violation => violation.metric === 'heapGrowthBytes')).toBe(false);
  });

  it('reports route, long-task, frame and DOM-growth threshold violations', () => {
    const violations = evaluatePerformanceThresholds([
      sample({
        routeDurationMs: 900,
        longTaskCount: 5,
        longTaskDurationMs: 700,
        framesOver34Ms: 8,
        maxFrameIntervalMs: 90,
        domNodeCount: 1000,
      }),
      sample({
        routeDurationMs: 1100,
        longTaskCount: 1,
        longTaskDurationMs: 10,
        framesOver34Ms: 1,
        maxFrameIntervalMs: 20,
        domNodeCount: 1800,
      }),
    ], {
      maxRouteDurationMs: 500,
      maxLongTaskCount: 3,
      maxLongTaskDurationMs: 500,
      maxFramesOver34Ms: 5,
      maxFrameIntervalMs: 60,
      maxDomNodeGrowth: 500,
      maxHeapGrowthBytes: 1024,
    });

    expect(violations.map(violation => violation.metric)).toEqual([
      'routeDurationMs',
      'longTaskCount',
      'longTaskDurationMs',
      'framesOver34Ms',
      'maxFrameIntervalMs',
      'domNodeGrowth',
    ]);
  });

  it('does not fail a long run for one isolated frame scheduling outlier', () => {
    const samples = Array.from({ length: 20 }, (_, index) => sample({
      framesOver34Ms: index === 19 ? 13 : 0,
      maxFrameIntervalMs: index === 19 ? 284 : 16,
    }));

    const violations = evaluatePerformanceThresholds(samples, DEFAULT_PERFORMANCE_THRESHOLDS);

    expect(violations.some(violation => violation.metric === 'framesOver34Ms')).toBe(false);
    expect(violations.some(violation => violation.metric === 'maxFrameIntervalMs')).toBe(false);
  });

  it('summarizes route duration and retention trends without treating unsupported heap as zero', () => {
    const summary = summarizePerformanceSamples([
      sample({ routeDurationMs: 100, domNodeCount: 1000, heapUsedBytes: unsupported() }),
      sample({ routeDurationMs: 200, domNodeCount: 1100, heapUsedBytes: unsupported() }),
      sample({ routeDurationMs: 300, domNodeCount: 1200, heapUsedBytes: unsupported() }),
    ]);

    expect(summary.routeDurationMs).toEqual({ p50: 200, p95: 300, max: 300 });
    expect(summary.domNodeCount).toMatchObject({ first: 1000, last: 1200, delta: 200, max: 1200 });
    expect(summary.heapUsedBytes.supported).toBe(false);
    expect(summary.heapUsedBytes.delta).toBeNull();
  });

  it('summarizes route mount and visual transition durations separately', () => {
    const summary = summarizePerformanceSamples([
      Object.assign(sample({ routeDurationMs: 100 }), { routeMountDurationMs: 40, routeTransitionDurationMs: 60 }),
      Object.assign(sample({ routeDurationMs: 200 }), { routeMountDurationMs: 100, routeTransitionDurationMs: 100 }),
      Object.assign(sample({ routeDurationMs: 300 }), { routeMountDurationMs: 140, routeTransitionDurationMs: 160 }),
    ]);

    expect(summary).toMatchObject({
      routeMountDurationMs: { p50: 100, p95: 140, max: 140 },
      routeTransitionDurationMs: { p50: 100, p95: 160, max: 160 },
    });
  });

  it('summarizes the first stable paint duration separately from the route transition', () => {
    const summary = summarizePerformanceSamples([
      sample({ routePaintDurationMs: 18 }),
      sample({ routePaintDurationMs: 24 }),
      sample({ routePaintDurationMs: 42 }),
    ]);

    expect(summary.routePaintDurationMs).toEqual({ p50: 24, p95: 42, max: 42 });
  });

  it('creates a report with explicit page metric support and threshold violations', () => {
    const report = createPerformanceReport('firefox', [sample({ routeDurationMs: 900 })], {
      navigation: {
        durationMs: supported(400),
        domContentLoadedMs: supported(200),
        loadEventEndMs: supported(400),
      },
      resources: {
        supported: true,
        count: 2,
        totalDurationMs: 80,
        maxDurationMs: 50,
        byInitiatorType: { script: { count: 2, totalDurationMs: 80, maxDurationMs: 50 } },
      },
      userExperience: {
        firstContentfulPaintMs: supported(100),
        largestContentfulPaintMs: { supported: false, value: null },
        cumulativeLayoutShift: supported(0),
        interactionToNextPaintMs: { supported: false, value: null },
      },
    }, {
      ...DEFAULT_PERFORMANCE_THRESHOLDS,
      maxRouteDurationMs: 500,
    });

    expect(report.project).toBe('firefox');
    expect(report.samples).toHaveLength(1);
    expect(report.userExperience.largestContentfulPaintMs.supported).toBe(false);
    expect(report.violations).toEqual([
      { metric: 'routeDurationMs', actual: 900, limit: 500 },
    ]);
  });
});
