"use client";

import {
  Bar,
  BarChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { formatCount, histogramLabel } from "@/lib/format";
import type { Summary } from "@/lib/types";

export function LatencyHistogram({ summary }: { summary: Summary }) {
  const data = summary.histogram.map((bucket) => ({
    label: histogramLabel(bucket.upperBoundMs),
    count: bucket.count,
  }));

  return (
    <figure className="min-w-0 space-y-3">
      <figcaption>
        <span className="block text-sm font-medium">Latency histogram</span>
        <span className="block text-xs text-muted-foreground">
          Completed response samples (including non-2xx) grouped by latency upper bound.
        </span>
      </figcaption>
      <div className="h-[220px] w-full min-w-0" aria-hidden="true">
        <ResponsiveContainer width="100%" height="100%">
          <BarChart data={data} margin={{ top: 8, right: 8, left: -16, bottom: 8 }}>
            <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" vertical={false} />
            <XAxis dataKey="label" tick={{ fontSize: 10 }} interval={0} angle={-25} textAnchor="end" height={56} />
            <YAxis allowDecimals={false} tick={{ fontSize: 11 }} />
            <Tooltip
              formatter={(value) => [formatCount(Number(value)), "Samples"]}
              contentStyle={{
                background: "var(--card)",
                border: "1px solid var(--border)",
                borderRadius: "0.5rem",
                color: "var(--card-foreground)",
              }}
            />
            <Bar dataKey="count" name="Samples" fill="var(--primary)" radius={[4, 4, 0, 0]} isAnimationActive={false} />
          </BarChart>
        </ResponsiveContainer>
      </div>
      <table className="sr-only">
        <caption>Latency histogram data</caption>
        <thead>
          <tr>
            <th scope="col">Upper bound</th>
            <th scope="col">Samples</th>
          </tr>
        </thead>
        <tbody>
          {data.map((row) => (
            <tr key={row.label}>
              <td>{row.label}</td>
              <td>{row.count}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </figure>
  );
}

export function ThroughputChart({ summary }: { summary: Summary }) {
  const data = summary.perSecond.map((bucket) => ({
    label: `${bucket.second}s`,
    finished: bucket.finished,
    success: bucket.success,
    httpErrors: bucket.httpErrors,
    transportErrors: bucket.transportErrors,
    truncated: bucket.truncated,
  }));

  return (
    <figure className="min-w-0 space-y-3">
      <figcaption>
        <span className="block text-sm font-medium">Throughput per second</span>
        <span className="block text-xs text-muted-foreground">
          Finished attempts grouped by completion second offset.
        </span>
      </figcaption>
      <div className="h-[220px] w-full min-w-0" aria-hidden="true">
        <ResponsiveContainer width="100%" height="100%">
          <BarChart data={data} margin={{ top: 8, right: 8, left: -16, bottom: 8 }}>
            <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" vertical={false} />
            <XAxis dataKey="label" tick={{ fontSize: 10 }} interval={0} height={32} />
            <YAxis allowDecimals={false} tick={{ fontSize: 11 }} />
            <Tooltip
              formatter={(value, name) => [formatCount(Number(value)), String(name)]}
              contentStyle={{
                background: "var(--card)",
                border: "1px solid var(--border)",
                borderRadius: "0.5rem",
                color: "var(--card-foreground)",
              }}
            />
            <Bar dataKey="success" name="Success" stackId="outcomes" fill="var(--primary)" isAnimationActive={false} />
            <Bar dataKey="httpErrors" name="HTTP errors" stackId="outcomes" fill="#d97706" isAnimationActive={false} />
            <Bar
              dataKey="transportErrors"
              name="Transport errors"
              stackId="outcomes"
              fill="var(--destructive)"
              isAnimationActive={false}
            />
            <Bar
              dataKey="truncated"
              name="Truncated"
              stackId="outcomes"
              fill="#7c3aed"
              radius={[4, 4, 0, 0]}
              isAnimationActive={false}
            />
          </BarChart>
        </ResponsiveContainer>
      </div>
      <table className="sr-only">
        <caption>Throughput per second data</caption>
        <thead>
          <tr>
            <th scope="col">Second</th>
            <th scope="col">Finished</th>
            <th scope="col">Success</th>
            <th scope="col">HTTP errors</th>
            <th scope="col">Transport errors</th>
            <th scope="col">Truncated</th>
          </tr>
        </thead>
        <tbody>
          {data.map((row) => (
            <tr key={row.label}>
              <td>{row.label}</td>
              <td>{row.finished}</td>
              <td>{row.success}</td>
              <td>{row.httpErrors}</td>
              <td>{row.transportErrors}</td>
              <td>{row.truncated}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </figure>
  );
}
