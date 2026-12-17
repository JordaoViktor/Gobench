"use client";

import { useEffect, useMemo, useState } from "react";
import { ArrowDownRight, ArrowUpRight, GitCompareArrows, Minus } from "lucide-react";
import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { ApiError, compareRuns, getHistory } from "@/lib/api";
import { formatMs, formatRate, statusLabel } from "@/lib/format";
import type { Comparison, MetricDelta, Snapshot } from "@/lib/types";

function sanitizedUrlKey(raw: string): string {
  try {
    const u = new URL(raw);
    return `${u.protocol}//${u.host}${u.pathname}`;
  } catch {
    return raw;
  }
}

function sameParameters(a: Snapshot, b: Snapshot): boolean {
  return (
    a.config.method === b.config.method &&
    a.config.requests === b.config.requests &&
    a.config.concurrency === b.config.concurrency &&
    a.config.timeoutMs === b.config.timeoutMs &&
    a.config.maxRps === b.config.maxRps &&
    sanitizedUrlKey(a.config.url) === sanitizedUrlKey(b.config.url)
  );
}

function runTimestamp(snapshot: Snapshot): string {
  const parsed = new Date(snapshot.startedAt);
  if (Number.isNaN(parsed.getTime())) return snapshot.startedAt;
  return `${parsed.toISOString().slice(0, 19).replace("T", " ")} UTC`;
}

function formatDelta(delta: number | null, higherIsBetter: boolean) {
  if (delta === null) return { text: "—", tone: "muted" as const, icon: Minus };
  const text = `${delta > 0 ? "+" : ""}${delta.toFixed(1)}%`;
  if (Math.abs(delta) < 0.05) return { text, tone: "muted" as const, icon: Minus };
  const improved = higherIsBetter ? delta > 0 : delta < 0;
  return {
    text,
    tone: improved ? ("good" as const) : ("bad" as const),
    icon: delta > 0 ? ArrowUpRight : ArrowDownRight,
  };
}

function DeltaRow({
  label,
  delta,
  format,
  higherIsBetter,
}: {
  label: string;
  delta: MetricDelta;
  format: (value: number) => string;
  higherIsBetter: boolean;
}) {
  const change = formatDelta(delta.deltaPercent, higherIsBetter);
  const Icon = change.icon;
  return (
    <div className="flex items-center justify-between rounded-lg border border-border bg-muted/30 px-3 py-2">
      <div>
        <p className="text-xs text-muted-foreground">{label}</p>
        <p className="text-sm font-medium">
          {format(delta.baseline ?? NaN)} → {format(delta.current ?? NaN)}
        </p>
      </div>
      <Badge
        tone={change.tone === "good" ? "success" : change.tone === "bad" ? "destructive" : "secondary"}
        className="gap-1"
      >
        <Icon className="h-3 w-3" aria-hidden="true" />
        {change.text}
      </Badge>
    </div>
  );
}

export function BaselineCompare({ current }: { current: Snapshot }) {
  const [history, setHistory] = useState<Snapshot[]>([]);
  const [historyError, setHistoryError] = useState<string | null>(null);
  const [baselineId, setBaselineId] = useState("");
  const [comparison, setComparison] = useState<Comparison | null>(null);
  const [loading, setLoading] = useState(false);
  const [compareError, setCompareError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    async function load() {
      try {
        const runs = await getHistory(20);
        if (cancelled) return;
        setHistory(runs);
        setHistoryError(null);
      } catch (error) {
        if (cancelled) return;
        setHistoryError(error instanceof ApiError ? error.message : "Could not load run history.");
      }
    }
    void load();
    return () => {
      cancelled = true;
    };
  }, [current.runId]);

  const candidates = useMemo(
    () => history.filter((run) => run.runId !== current.runId && sameParameters(run, current)),
    [history, current],
  );

  async function handleCompare() {
    if (!baselineId || loading) return;
    setLoading(true);
    setCompareError(null);
    try {
      const result = await compareRuns(current.runId, baselineId);
      setComparison(result);
    } catch (error) {
      setComparison(null);
      setCompareError(error instanceof ApiError ? error.message : "Could not compare runs.");
    } finally {
      setLoading(false);
    }
  }

  return (
    <Card data-testid="baseline-compare">
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          <GitCompareArrows className="h-4 w-4 text-primary" aria-hidden="true" />
          Baseline comparison
        </CardTitle>
        <CardDescription>
          Compare this run against a previous local run with identical parameters. Changes are descriptive, not
          statistical proof; environment and target state vary.
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {historyError ? <Alert tone="warning">{historyError}</Alert> : null}
        {candidates.length === 0 ? (
          <p className="text-sm text-muted-foreground" data-testid="no-baseline">
            No previous run with identical parameters was found. Run the same benchmark again to enable comparison.
          </p>
        ) : (
          <div className="flex flex-col gap-2 sm:flex-row sm:items-end">
            <div className="flex-1 space-y-2">
              <label htmlFor="baseline-run" className="text-sm font-medium">
                Baseline run
              </label>
              <select
                id="baseline-run"
                value={baselineId}
                onChange={(event) => {
                  setBaselineId(event.target.value);
                  setComparison(null);
                }}
                className="flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 text-sm shadow-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                <option value="">Select a previous run…</option>
                {candidates.map((run) => (
                  <option key={run.runId} value={run.runId}>
                    {runTimestamp(run)} — {statusLabel(run.status)} — p95 {formatMs(run.result?.latencyMs.p95Ms)} —{" "}
                    {formatRate(run.result?.throughput.finishedPerSecond)}
                  </option>
                ))}
              </select>
            </div>
            <Button type="button" variant="outline" onClick={() => void handleCompare()} disabled={!baselineId || loading}>
              {loading ? "Comparing…" : "Compare"}
            </Button>
          </div>
        )}

        {compareError ? <Alert>{compareError}</Alert> : null}

        {comparison ? (
          <div className="space-y-3" data-testid="comparison-result">
            {!comparison.compatible ? (
              <Alert tone="warning">
                Runs are not directly comparable. Mismatched parameters: {comparison.mismatches?.join(", ") ?? "unknown"}
                .
              </Alert>
            ) : null}
            {comparison.warnings?.map((warning) => (
              <Alert key={warning} tone="warning">
                {warning}
              </Alert>
            ))}
            <div className="grid gap-3 sm:grid-cols-2">
              <DeltaRow label="p95 latency (lower is better)" delta={comparison.p95Ms} format={formatMs} higherIsBetter={false} />
              <DeltaRow
                label="Throughput, finished req/s (higher is better)"
                delta={comparison.throughput}
                format={formatRate}
                higherIsBetter
              />
            </div>
            <p className="text-xs leading-relaxed text-muted-foreground">{comparison.note}</p>
          </div>
        ) : null}
      </CardContent>
    </Card>
  );
}
