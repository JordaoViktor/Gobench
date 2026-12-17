"use client";

import { Download, RefreshCw, RotateCcw } from "lucide-react";
import { LatencyHistogram, ThroughputChart } from "@/components/charts";
import { SummaryCards } from "@/components/summary-cards";
import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { downloadCsv, downloadJson } from "@/lib/export";
import {
  formatCount,
  formatElapsed,
  formatMs,
  formatSeconds,
  statusLabel,
} from "@/lib/format";
import type { LatencyStats, Snapshot } from "@/lib/types";

interface ResultsPanelProps {
  snapshot: Snapshot;
  running: boolean;
  onSubmit: () => void;
  onReset: () => void;
}

function detailRows(snapshot: Snapshot) {
  const result = snapshot.result;
  if (!result) return [];
  const latency = result.latencyMs;
  return [
    { label: "Min latency", value: formatMs(latency.minMs) },
    { label: "Median latency (p50)", value: formatMs(latency.p50Ms) },
    { label: "Max latency", value: formatMs(latency.maxMs) },
    { label: "Total wall time", value: formatElapsed(snapshot.elapsedMs) },
    { label: "Measured duration", value: formatSeconds(result.throughput.measuredSeconds) },
    { label: "Timeouts", value: formatCount(result.errors.timeouts) },
    { label: "Truncated bodies", value: formatCount(snapshot.progress.truncated) },
    { label: "Response samples", value: formatCount(latency.samples) },
    { label: "Full-body samples", value: formatCount(result.fullBodyLatencyMs.samples) },
    { label: "Truncated samples", value: formatCount(result.truncatedLatencyMs.samples) },
  ];
}

export function ResultsPanel({ snapshot, running, onSubmit, onReset }: ResultsPanelProps) {
  const result = snapshot.result;
  const counts = snapshot.progress;
  const tone =
    snapshot.status === "completed"
      ? "success"
      : snapshot.status === "canceled"
        ? "warning"
        : "destructive";
  const totalErrors = counts.httpErrors + counts.transportErrors;
  const statusEntries = Object.entries(result?.statusCounts ?? {}).sort(([a], [b]) =>
    a.localeCompare(b, undefined, { numeric: true }),
  );
  const statusTotal = statusEntries.reduce((sum, [, count]) => sum + count, 0);
  const hasResponses = (result?.latencyMs.samples ?? 0) > 0;
  const hasPerSecond = (result?.perSecond.length ?? 0) > 0;

  return (
    <section className="space-y-4" aria-labelledby="results-heading">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div className="flex flex-wrap items-center gap-2">
          <h2 id="results-heading" className="text-lg font-semibold tracking-tight">
            Run result
          </h2>
          <Badge tone={tone} data-testid="run-status">
            {statusLabel(snapshot.status)}
          </Badge>
          <span className="text-xs text-muted-foreground">Run ID {snapshot.runId.slice(0, 12)}…</span>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => downloadJson(snapshot)}
            data-testid="export-json"
          >
            <Download className="h-3.5 w-3.5" aria-hidden="true" />
            Export JSON
          </Button>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => downloadCsv(snapshot)}
            data-testid="export-csv"
          >
            <Download className="h-3.5 w-3.5" aria-hidden="true" />
            Export CSV
          </Button>
          <Button type="button" variant="secondary" size="sm" onClick={onSubmit} disabled={running}>
            <RefreshCw className="h-3.5 w-3.5" aria-hidden="true" />
            Run again
          </Button>
          <Button type="button" variant="ghost" size="sm" onClick={onReset} data-testid="reset-run">
            <RotateCcw className="h-3.5 w-3.5" aria-hidden="true" />
            Reset
          </Button>
        </div>
      </div>

      {snapshot.status === "canceled" ? (
        <Alert tone="warning" data-testid="canceled-banner">
          Run canceled. Showing partial results: {formatCount(counts.finished)} finished attempts,{" "}
          {formatCount(counts.canceled)} canceled in-flight attempts, and {formatCount(counts.unstarted)} attempts never
          started.
        </Alert>
      ) : null}
      {snapshot.status === "failed" ? (
        <Alert tone="destructive" data-testid="failed-banner">
          Run failed{snapshot.reason ? ` (${snapshot.reason})` : ""}. Showing whatever partial results were recorded; no
          missing data is synthesized.
        </Alert>
      ) : null}
      {snapshot.status === "completed" && totalErrors > 0 ? (
        <Alert tone="warning" data-testid="errors-banner">
          Completed with {formatCount(totalErrors)} HTTP or transport error{totalErrors === 1 ? "" : "s"}. Target HTTP
          and network failures are measured outcomes, not engine failures.
        </Alert>
      ) : null}

      {result ? (
        <>
          <SummaryCards summary={result} />

          <Card>
            <CardHeader>
              <CardTitle>Detailed metrics</CardTitle>
              <CardDescription>
                Exact denominator: {formatCount(result.throughput.finished)} finished attempts in{" "}
                {formatSeconds(result.throughput.measuredSeconds)} measured wall time.
              </CardDescription>
            </CardHeader>
            <CardContent className="space-y-6">
              <dl className="grid gap-3 sm:grid-cols-2 lg:grid-cols-5">
                {detailRows(snapshot).map((row) => (
                  <div key={row.label} className="rounded-lg border border-border bg-muted/30 px-3 py-2">
                    <dt className="text-xs text-muted-foreground">{row.label}</dt>
                    <dd className="text-sm font-medium">{row.value}</dd>
                  </div>
                ))}
              </dl>

              <div className="space-y-3">
                <h3 className="text-sm font-medium">Network phase timings</h3>
                <dl className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
                  {(
                    [
                      { label: "DNS lookup", stats: result.trace.dns },
                      { label: "TCP connect", stats: result.trace.connect },
                      { label: "TLS handshake", stats: result.trace.tls },
                      { label: "Time to first byte", stats: result.trace.ttfb },
                    ] as { label: string; stats: LatencyStats }[]
                  ).map(({ label, stats }) => (
                    <div key={label} className="rounded-lg border border-border bg-muted/30 px-3 py-2">
                      <dt className="text-xs text-muted-foreground">{label}</dt>
                      <dd className="text-sm font-medium">
                        {stats.samples === 0 ? "—" : `p50 ${formatMs(stats.p50Ms)} · p95 ${formatMs(stats.p95Ms)}`}
                      </dd>
                      <dd className="text-xs text-muted-foreground">
                        {stats.samples === 0
                          ? "not observed (reused connection or not applicable)"
                          : `${formatCount(stats.samples)} sample${stats.samples === 1 ? "" : "s"}`}
                      </dd>
                    </div>
                  ))}
                </dl>
                <p className="text-xs text-muted-foreground">
                  Optional httptrace phases. Reused keep-alive connections skip DNS/connect/TLS; plain HTTP has no TLS
                  phase. Missing values are shown as —, not zero.
                </p>
              </div>

              <div className="grid gap-6 lg:grid-cols-2">
                <div className="space-y-3">
                  <h3 className="text-sm font-medium">HTTP status distribution</h3>
                  {statusEntries.length === 0 ? (
                    <p className="text-sm text-muted-foreground">No HTTP responses were received.</p>
                  ) : (
                    <table className="w-full text-sm">
                      <caption className="sr-only">HTTP status counts</caption>
                      <thead>
                        <tr className="border-b border-border text-left text-xs text-muted-foreground">
                          <th scope="col" className="py-1.5 font-medium">
                            Status
                          </th>
                          <th scope="col" className="py-1.5 font-medium">
                            Count
                          </th>
                          <th scope="col" className="py-1.5 font-medium">
                            Share
                          </th>
                        </tr>
                      </thead>
                      <tbody>
                        {statusEntries.map(([code, count]) => {
                          const share = statusTotal > 0 ? (count / statusTotal) * 100 : 0;
                          return (
                            <tr key={code} className="border-b border-border/60 last:border-0">
                              <td className="py-2 font-mono text-xs">{code}</td>
                              <td className="py-2">{formatCount(count)}</td>
                              <td className="py-2">
                                <div className="flex items-center gap-2">
                                  <div className="h-2 w-24 overflow-hidden rounded-full bg-muted">
                                    <div className="h-full rounded-full bg-primary" style={{ width: `${share}%` }} />
                                  </div>
                                  <span className="text-xs text-muted-foreground">{share.toFixed(1)}%</span>
                                </div>
                              </td>
                            </tr>
                          );
                        })}
                      </tbody>
                    </table>
                  )}
                </div>

                <div className="space-y-3">
                  <h3 className="text-sm font-medium">Error breakdown</h3>
                  {result.errors.transportErrors === 0 ? (
                    <p className="text-sm text-muted-foreground">No transport or read errors.</p>
                  ) : (
                    <dl className="grid grid-cols-2 gap-2 text-sm">
                      {[
                        ["Transport errors", result.errors.transportErrors],
                        ["Timeouts", result.errors.timeouts],
                        ["DNS", result.errors.dns],
                        ["Connect", result.errors.connect],
                        ["TLS", result.errors.tls],
                        ["Read", result.errors.read],
                        ["Other", result.errors.other],
                        ["HTTP errors", counts.httpErrors],
                      ].map(([label, value]) => (
                        <div key={String(label)} className="flex items-center justify-between rounded border border-border/70 px-2.5 py-1.5">
                          <dt className="text-xs text-muted-foreground">{label}</dt>
                          <dd className="text-xs font-medium">{formatCount(Number(value))}</dd>
                        </div>
                      ))}
                    </dl>
                  )}
                </div>
              </div>

              <p className="text-xs leading-relaxed text-muted-foreground">
                Latency percentiles use nearest-rank on completed bounded responses, including non-2xx responses, and
                exclude transport failures, timeouts, and canceled requests. Timeouts are reported separately; excluding
                them can bias latency downward. Bodies over 1 MiB are truncated and reported separately from full-body
                latency. Throughput is finished attempts divided by measured wall seconds. Configured concurrency is not
                a count of simultaneous users, and observed requests/second is not server capacity.
              </p>
            </CardContent>
          </Card>

          <div className="grid gap-4 lg:grid-cols-2">
            <Card>
              <CardContent className="pt-5">
                {hasResponses ? (
                  <LatencyHistogram summary={result} />
                ) : (
                  <div className="space-y-1">
                    <h3 className="text-sm font-medium">Latency histogram</h3>
                    <p className="text-sm text-muted-foreground">No response samples were recorded for this run.</p>
                  </div>
                )}
              </CardContent>
            </Card>
            <Card>
              <CardContent className="pt-5">
                {hasPerSecond ? (
                  <ThroughputChart summary={result} />
                ) : (
                  <div className="space-y-1">
                    <h3 className="text-sm font-medium">Throughput per second</h3>
                    <p className="text-sm text-muted-foreground">No finished attempts were recorded for this run.</p>
                  </div>
                )}
              </CardContent>
            </Card>
          </div>
        </>
      ) : (
        <Card>
          <CardContent className="pt-5 text-sm text-muted-foreground">
            No summary is available for this run. Counts recorded so far: {formatCount(counts.finished)} finished,{" "}
            {formatCount(counts.canceled)} canceled, {formatCount(counts.unstarted)} unstarted.
          </CardContent>
        </Card>
      )}
    </section>
  );
}
