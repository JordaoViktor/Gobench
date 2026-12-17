export type RunStatus = "running" | "completed" | "canceled" | "failed";

export interface BenchmarkConfig {
  url: string;
  method: string;
  requests: number;
  concurrency: number;
  timeoutMs: number;
  maxRps: number;
  authorized: boolean;
}

export interface Progress {
  requested: number;
  started: number;
  finished: number;
  canceled: number;
  unstarted: number;
  success: number;
  httpErrors: number;
  transportErrors: number;
  truncated: number;
}

export interface LatencyStats {
  samples: number;
  minMs: number | null;
  maxMs: number | null;
  meanMs: number | null;
  p50Ms: number | null;
  p95Ms: number | null;
  p99Ms: number | null;
}

export interface Throughput {
  measuredSeconds: number;
  finished: number;
  finishedPerSecond: number | null;
  successPerSecond: number | null;
  successRatePercent: number | null;
}

export interface ErrorBreakdown {
  transportErrors: number;
  timeouts: number;
  dns: number;
  connect: number;
  tls: number;
  read: number;
  other: number;
}

export interface PerSecondBucket {
  second: number;
  finished: number;
  success: number;
  httpErrors: number;
  transportErrors: number;
  truncated: number;
}

export interface HistogramBucket {
  upperBoundMs: number | null;
  count: number;
}

export interface TraceSummary {
  dns: LatencyStats;
  connect: LatencyStats;
  tls: LatencyStats;
  ttfb: LatencyStats;
}

export interface Summary {
  counts: Progress;
  latencyMs: LatencyStats;
  fullBodyLatencyMs: LatencyStats;
  truncatedLatencyMs: LatencyStats;
  throughput: Throughput;
  statusCounts: Record<string, number>;
  errors: ErrorBreakdown;
  perSecond: PerSecondBucket[];
  histogram: HistogramBucket[];
  trace: TraceSummary;
}

export interface Snapshot {
  runId: string;
  status: RunStatus;
  reason?: string;
  config: BenchmarkConfig;
  startedAt: string;
  finishedAt?: string;
  elapsedMs: number;
  progress: Progress;
  result?: Summary;
}

export interface ApiErrorPayload {
  error: {
    code: string;
    message: string;
    fields?: { field: string; message: string }[];
  };
}

export interface MetricDelta {
  baseline: number | null;
  current: number | null;
  deltaPercent: number | null;
}

export interface Comparison {
  currentRunId: string;
  baselineRunId: string;
  compatible: boolean;
  mismatches?: string[];
  warnings?: string[];
  p95Ms: MetricDelta;
  throughput: MetricDelta;
  note: string;
}

export interface HistoryResponse {
  runs: Snapshot[];
}
