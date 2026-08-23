/******************************************************************************
 *  File: frontend/src/lib/performance-baseline.ts
 *  Description: Frontend module for performance-baseline, exporting PerformanceMetric, PerformanceSample, DurationSummary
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

export interface PerformanceMetric {
  supported: boolean;
  value: number | null;
}

export interface PerformanceSample {
  routeDurationMs: number;
  routeMountDurationMs: number;
  routePaintDurationMs: number;
  routeTransitionDurationMs: number;
  longTaskCount: number;
  longTaskDurationMs: number;
  framesOver34Ms: number;
  maxFrameIntervalMs: number;
  domNodeCount: number;
  routeLayerCount: number;
  heapUsedBytes: PerformanceMetric;
}

export interface DurationSummary {
  p50: number | null;
  p95: number | null;
  max: number | null;
}

export interface PerformanceThresholds {
  maxRouteDurationMs: number;
  maxLongTaskCount: number;
  maxLongTaskDurationMs: number;
  maxFramesOver34Ms: number;
  maxFrameIntervalMs: number;
  maxDomNodeGrowth: number;
  maxHeapGrowthBytes: number;
}

export type PerformanceViolationMetric =
  | 'routeDurationMs'
  | 'longTaskCount'
  | 'longTaskDurationMs'
  | 'framesOver34Ms'
  | 'maxFrameIntervalMs'
  | 'domNodeGrowth'
  | 'heapGrowthBytes';

export interface PerformanceViolation {
  metric: PerformanceViolationMetric;
  actual: number;
  limit: number;
}

export interface TrendSummary {
  supported: boolean;
  first: number | null;
  last: number | null;
  min: number | null;
  max: number | null;
  delta: number | null;
  monotonicIncrease: boolean;
}

export interface PerformanceSampleSummary {
  routeDurationMs: DurationSummary;
  routeMountDurationMs: DurationSummary;
  routePaintDurationMs: DurationSummary;
  routeTransitionDurationMs: DurationSummary;
  domNodeCount: TrendSummary;
  routeLayerCount: TrendSummary;
  heapUsedBytes: TrendSummary;
}

export interface NavigationPerformanceMetrics {
  durationMs: PerformanceMetric;
  domContentLoadedMs: PerformanceMetric;
  loadEventEndMs: PerformanceMetric;
}

export interface ResourceTypeSummary {
  count: number;
  totalDurationMs: number;
  maxDurationMs: number;
}

export interface ResourcePerformanceMetrics {
  supported: boolean;
  count: number;
  totalDurationMs: number;
  maxDurationMs: number;
  byInitiatorType: Record<string, ResourceTypeSummary>;
}

export interface UserExperiencePerformanceMetrics {
  firstContentfulPaintMs: PerformanceMetric;
  largestContentfulPaintMs: PerformanceMetric;
  cumulativeLayoutShift: PerformanceMetric;
  interactionToNextPaintMs: PerformanceMetric;
}

export interface PagePerformanceMetrics {
  navigation: NavigationPerformanceMetrics;
  resources: ResourcePerformanceMetrics;
  userExperience: UserExperiencePerformanceMetrics;
}

export interface PerformanceReport extends PagePerformanceMetrics {
  generatedAt: string;
  project: string;
  routeCycleCount: number;
  samples: PerformanceSample[];
  sampleSummary: PerformanceSampleSummary;
  thresholds: PerformanceThresholds;
  violations: PerformanceViolation[];
}

export const DEFAULT_PERFORMANCE_THRESHOLDS: PerformanceThresholds = {
  maxRouteDurationMs: 1_500,
  maxLongTaskCount: 12,
  maxLongTaskDurationMs: 1_200,
  maxFramesOver34Ms: 12,
  maxFrameIntervalMs: 200,
  maxDomNodeGrowth: 500,
  maxHeapGrowthBytes: 16 * 1024 * 1024,
};

export function percentile(values: number[], rank: number): number | null {
  const finiteValues = values.filter(Number.isFinite).sort((left, right) => left - right);
  if (finiteValues.length === 0) return null;

  const normalizedRank = Math.min(1, Math.max(0, rank));
  const nearestRank = Math.max(1, Math.ceil(normalizedRank * finiteValues.length));
  return finiteValues[nearestRank - 1] ?? finiteValues[finiteValues.length - 1] ?? null;
}

export function summarizeTrend(values: number[]): TrendSummary {
  const finiteValues = values.filter(Number.isFinite);
  if (finiteValues.length === 0) {
    return {
      supported: false,
      first: null,
      last: null,
      min: null,
      max: null,
      delta: null,
      monotonicIncrease: false,
    };
  }

  const first = finiteValues[0] ?? null;
  const last = finiteValues[finiteValues.length - 1] ?? null;
  return {
    supported: true,
    first,
    last,
    min: Math.min(...finiteValues),
    max: Math.max(...finiteValues),
    delta: first !== null && last !== null ? last - first : null,
    monotonicIncrease: finiteValues.every((value, index) => index === 0 || value >= (finiteValues[index - 1] ?? value)),
  };
}

export function summarizePerformanceSamples(samples: PerformanceSample[]): PerformanceSampleSummary {
  const routeDurations = samples.map(sample => sample.routeDurationMs).filter(Number.isFinite);
  const routeMountDurations = samples.map(sample => sample.routeMountDurationMs).filter(Number.isFinite);
  const routePaintDurations = samples.map(sample => sample.routePaintDurationMs).filter(Number.isFinite);
  const routeTransitionDurations = samples.map(sample => sample.routeTransitionDurationMs).filter(Number.isFinite);
  const heapValues = samples
    .filter(sample => sample.heapUsedBytes.supported && sample.heapUsedBytes.value !== null)
    .map(sample => sample.heapUsedBytes.value as number)
    .filter(Number.isFinite);

  return {
    routeDurationMs: {
      p50: percentile(routeDurations, 0.5),
      p95: percentile(routeDurations, 0.95),
      max: routeDurations.length > 0 ? Math.max(...routeDurations) : null,
    },
    routeMountDurationMs: {
      p50: percentile(routeMountDurations, 0.5),
      p95: percentile(routeMountDurations, 0.95),
      max: routeMountDurations.length > 0 ? Math.max(...routeMountDurations) : null,
    },
    routePaintDurationMs: {
      p50: percentile(routePaintDurations, 0.5),
      p95: percentile(routePaintDurations, 0.95),
      max: routePaintDurations.length > 0 ? Math.max(...routePaintDurations) : null,
    },
    routeTransitionDurationMs: {
      p50: percentile(routeTransitionDurations, 0.5),
      p95: percentile(routeTransitionDurations, 0.95),
      max: routeTransitionDurations.length > 0 ? Math.max(...routeTransitionDurations) : null,
    },
    domNodeCount: summarizeTrend(samples.map(sample => sample.domNodeCount)),
    routeLayerCount: summarizeTrend(samples.map(sample => sample.routeLayerCount)),
    heapUsedBytes: summarizeTrend(heapValues),
  };
}

export function createPerformanceReport(
  project: string,
  samples: PerformanceSample[],
  pageMetrics: PagePerformanceMetrics,
  thresholds: PerformanceThresholds = DEFAULT_PERFORMANCE_THRESHOLDS,
): PerformanceReport {
  return {
    ...pageMetrics,
    generatedAt: new Date().toISOString(),
    project,
    routeCycleCount: Math.floor(samples.length / 2),
    samples,
    sampleSummary: summarizePerformanceSamples(samples),
    thresholds,
    violations: evaluatePerformanceThresholds(samples, thresholds),
  };
}

function maxOf(samples: PerformanceSample[], selector: (sample: PerformanceSample) => number): number {
  return Math.max(...samples.map(selector));
}

function p95Of(samples: PerformanceSample[], selector: (sample: PerformanceSample) => number): number {
  return percentile(samples.map(selector), 0.95) ?? 0;
}

function growthFromFirst(samples: PerformanceSample[], selector: (sample: PerformanceSample) => number): number | null {
  if (samples.length === 0) return null;
  const first = selector(samples[0] as PerformanceSample);
  return Math.max(0, maxOf(samples, selector) - first);
}

function supportedGrowthFromFirst(samples: PerformanceSample[], selector: (sample: PerformanceSample) => PerformanceMetric): number | null {
  const supportedValues = samples
    .map(selector)
    .filter(metric => metric.supported && metric.value !== null && Number.isFinite(metric.value))
    .map(metric => metric.value as number);
  if (supportedValues.length < 2) return null;
  return Math.max(0, Math.max(...supportedValues) - (supportedValues[0] as number));
}

export function evaluatePerformanceThresholds(
  samples: PerformanceSample[],
  thresholds: PerformanceThresholds,
): PerformanceViolation[] {
  if (samples.length === 0) return [];

  const violations: PerformanceViolation[] = [];
  const checks: Array<[PerformanceViolationMetric, number, number]> = [
    ['routeDurationMs', maxOf(samples, sample => sample.routeDurationMs), thresholds.maxRouteDurationMs],
    ['longTaskCount', maxOf(samples, sample => sample.longTaskCount), thresholds.maxLongTaskCount],
    ['longTaskDurationMs', maxOf(samples, sample => sample.longTaskDurationMs), thresholds.maxLongTaskDurationMs],
    // Frame cadence is sampled across many route changes; P95 avoids failing on one host-scheduling outlier.
    ['framesOver34Ms', p95Of(samples, sample => sample.framesOver34Ms), thresholds.maxFramesOver34Ms],
    ['maxFrameIntervalMs', p95Of(samples, sample => sample.maxFrameIntervalMs), thresholds.maxFrameIntervalMs],
  ];

  for (const [metric, actual, limit] of checks) {
    if (actual > limit) violations.push({ metric, actual, limit });
  }

  const domNodeGrowth = growthFromFirst(samples, sample => sample.domNodeCount);
  if (domNodeGrowth !== null && domNodeGrowth > thresholds.maxDomNodeGrowth) {
    violations.push({ metric: 'domNodeGrowth', actual: domNodeGrowth, limit: thresholds.maxDomNodeGrowth });
  }

  const heapGrowthBytes = supportedGrowthFromFirst(samples, sample => sample.heapUsedBytes);
  if (heapGrowthBytes !== null && heapGrowthBytes > thresholds.maxHeapGrowthBytes) {
    violations.push({ metric: 'heapGrowthBytes', actual: heapGrowthBytes, limit: thresholds.maxHeapGrowthBytes });
  }

  return violations;
}
