import { describe, expect, it } from "vitest";
import { buildCsv, CSV_HEADER, exportFilename } from "@/lib/export";
import type { Snapshot } from "@/lib/types";

function makeSnapshot(overrides: Partial<Snapshot> = {}): Snapshot {
  return {
    runId: "abc123def456",
    status: "completed",
    config: {
      url: "http://localhost:8081/demo/ok",
      method: "GET",
      requests: 2,
      concurrency: 1,
      timeoutMs: 2000,
      maxRps: 20,
      authorized: true,
    },
    startedAt: "2026-01-01T00:00:00Z",
    finishedAt: "2026-01-01T00:00:01Z",
    elapsedMs: 1000,
    progress: {
      requested: 2,
      started: 2,
      finished: 2,
      canceled: 0,
      unstarted: 0,
      success: 1,
      httpErrors: 1,
      transportErrors: 0,
      truncated: 0,
    },
    result: {
      counts: {
        requested: 2,
        started: 2,
        finished: 2,
        canceled: 0,
        unstarted: 0,
        success: 1,
        httpErrors: 1,
        transportErrors: 0,
        truncated: 0,
      },
      latencyMs: {
        samples: 2,
        minMs: 1,
        maxMs: 3,
        meanMs: 2,
        p50Ms: 1.5,
        p95Ms: 3,
        p99Ms: 3,
      },
      fullBodyLatencyMs: {
        samples: 2,
        minMs: 1,
        maxMs: 3,
        meanMs: 2,
        p50Ms: 1.5,
        p95Ms: 3,
        p99Ms: 3,
      },
      truncatedLatencyMs: { samples: 0, minMs: null, maxMs: null, meanMs: null, p50Ms: null, p95Ms: null, p99Ms: null },
      throughput: {
        measuredSeconds: 1,
        finished: 2,
        finishedPerSecond: 2,
        successPerSecond: 1,
        successRatePercent: 50,
      },
      statusCounts: { "500": 1, "200": 1 },
      errors: { transportErrors: 0, timeouts: 0, dns: 0, connect: 0, tls: 0, read: 0, other: 0 },
      perSecond: [],
      histogram: [],
      trace: {
        dns: { samples: 0, minMs: null, maxMs: null, meanMs: null, p50Ms: null, p95Ms: null, p99Ms: null },
        connect: { samples: 0, minMs: null, maxMs: null, meanMs: null, p50Ms: null, p95Ms: null, p99Ms: null },
        tls: { samples: 0, minMs: null, maxMs: null, meanMs: null, p50Ms: null, p95Ms: null, p99Ms: null },
        ttfb: { samples: 0, minMs: null, maxMs: null, meanMs: null, p50Ms: null, p95Ms: null, p99Ms: null },
      },
    },
    ...overrides,
  };
}

describe("buildCsv", () => {
  it("has a stable header and one row", () => {
    const csv = buildCsv(makeSnapshot());
    const lines = csv.trimEnd().split("\n");
    expect(lines).toHaveLength(2);
    expect(lines[0]).toBe(CSV_HEADER.join(","));
    const row = lines[1].split(",");
    expect(row).toHaveLength(CSV_HEADER.length);
    expect(row[0]).toBe("abc123def456");
    expect(row[1]).toBe("completed");
    expect(row[24]).toBe("3");
    expect(row[row.length - 1]).toBe("200=1;500=1");
  });

  it("leaves null metrics empty rather than fabricating zero", () => {
    const snapshot = makeSnapshot();
    snapshot.result = {
      ...snapshot.result!,
      latencyMs: { samples: 0, minMs: null, maxMs: null, meanMs: null, p50Ms: null, p95Ms: null, p99Ms: null },
      throughput: {
        measuredSeconds: 0.5,
        finished: 0,
        finishedPerSecond: 0,
        successPerSecond: 0,
        successRatePercent: null,
      },
    };
    const csv = buildCsv(snapshot);
    const row = csv.trimEnd().split("\n")[1].split(",");
    expect(row[19]).toBe("0");
    expect(row[20]).toBe("");
    expect(row[21]).toBe("");
    expect(row[18]).toBe("");
  });

  it("escapes spreadsheet formula-like text fields and quotes", () => {
    const snapshot = makeSnapshot({ status: "failed", reason: "=SUM(A1:A2)" });
    snapshot.config.url = 'http://example.com/?q=a,b"c';
    const csv = buildCsv(snapshot);
    expect(csv).toContain("'=SUM(A1:A2)");
    expect(csv).toContain('"http://example.com/?q=a,b""c"');
  });

  it("uses a safe filename", () => {
    expect(exportFilename(makeSnapshot({ runId: "a/b:c" }), "csv")).toBe("gobench-abc.csv");
  });
});
