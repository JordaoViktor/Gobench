import type { Snapshot } from "./types";

export const CSV_HEADER = [
  "runId",
  "status",
  "reason",
  "url",
  "method",
  "requests",
  "started",
  "finished",
  "success",
  "httpErrors",
  "transportErrors",
  "truncated",
  "canceled",
  "unstarted",
  "elapsedMs",
  "measuredSeconds",
  "finishedPerSecond",
  "successPerSecond",
  "successRatePercent",
  "latencySamples",
  "minMs",
  "p50Ms",
  "p95Ms",
  "p99Ms",
  "maxMs",
  "meanMs",
  "fullBodySamples",
  "truncatedSamples",
  "timeouts",
  "dnsErrors",
  "connectErrors",
  "tlsErrors",
  "readErrors",
  "otherErrors",
  "statusCounts",
] as const;

function csvCell(value: string | number | null | undefined, numeric = false): string {
  if (value === null || value === undefined) return "";
  if (typeof value === "number") return String(value);
  let text = value;
  if (!numeric && /^[=+\-@\t\r]/.test(text)) {
    text = `'${text}`;
  }
  if (/[",\r\n]/.test(text)) {
    return `"${text.replace(/"/g, '""')}"`;
  }
  return text;
}

export function buildCsv(snapshot: Snapshot): string {
  const result = snapshot.result;
  const counts = snapshot.progress;
  const row = [
    csvCell(snapshot.runId),
    csvCell(snapshot.status),
    csvCell(snapshot.reason ?? ""),
    csvCell(snapshot.config.url),
    csvCell(snapshot.config.method),
    csvCell(snapshot.config.requests, true),
    csvCell(counts.started, true),
    csvCell(counts.finished, true),
    csvCell(counts.success, true),
    csvCell(counts.httpErrors, true),
    csvCell(counts.transportErrors, true),
    csvCell(counts.truncated, true),
    csvCell(counts.canceled, true),
    csvCell(counts.unstarted, true),
    csvCell(snapshot.elapsedMs, true),
    csvCell(result?.throughput.measuredSeconds ?? "", true),
    csvCell(result?.throughput.finishedPerSecond ?? "", true),
    csvCell(result?.throughput.successPerSecond ?? "", true),
    csvCell(result?.throughput.successRatePercent ?? "", true),
    csvCell(result?.latencyMs.samples ?? "", true),
    csvCell(result?.latencyMs.minMs ?? "", true),
    csvCell(result?.latencyMs.p50Ms ?? "", true),
    csvCell(result?.latencyMs.p95Ms ?? "", true),
    csvCell(result?.latencyMs.p99Ms ?? "", true),
    csvCell(result?.latencyMs.maxMs ?? "", true),
    csvCell(result?.latencyMs.meanMs ?? "", true),
    csvCell(result?.fullBodyLatencyMs.samples ?? "", true),
    csvCell(result?.truncatedLatencyMs.samples ?? "", true),
    csvCell(result?.errors.timeouts ?? "", true),
    csvCell(result?.errors.dns ?? "", true),
    csvCell(result?.errors.connect ?? "", true),
    csvCell(result?.errors.tls ?? "", true),
    csvCell(result?.errors.read ?? "", true),
    csvCell(result?.errors.other ?? "", true),
    csvCell(
      Object.entries(result?.statusCounts ?? {})
        .sort(([a], [b]) => a.localeCompare(b))
        .map(([code, count]) => `${code}=${count}`)
        .join(";"),
    ),
  ];
  return `${CSV_HEADER.join(",")}\n${row.join(",")}\n`;
}

function safeFilenamePart(value: string): string {
  return value.replace(/[^a-zA-Z0-9_-]/g, "").slice(0, 32) || "run";
}

export function exportFilename(snapshot: Snapshot, extension: string): string {
  return `gobench-${safeFilenamePart(snapshot.runId)}.${extension}`;
}

export function triggerDownload(filename: string, content: string, mimeType: string): void {
  const blob = new Blob([content], { type: mimeType });
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = filename;
  document.body.appendChild(link);
  link.click();
  link.remove();
  URL.revokeObjectURL(url);
}

export function downloadJson(snapshot: Snapshot): void {
  triggerDownload(exportFilename(snapshot, "json"), JSON.stringify(snapshot, null, 2), "application/json");
}

export function downloadCsv(snapshot: Snapshot): void {
  triggerDownload(exportFilename(snapshot, "csv"), buildCsv(snapshot), "text/csv;charset=utf-8");
}
