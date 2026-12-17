"use client";

import { AlertTriangle, Gauge, Percent, Timer, TrendingUp, Activity } from "lucide-react";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { formatCount, formatMs, formatPercent, formatRate, formatSeconds } from "@/lib/format";
import type { Summary } from "@/lib/types";

interface SummaryCardsProps {
  summary: Summary;
}

export function SummaryCards({ summary }: SummaryCardsProps) {
  const totalErrors = summary.counts.httpErrors + summary.counts.transportErrors;
  const cards = [
    {
      key: "avg",
      label: "Average latency",
      value: formatMs(summary.latencyMs.meanMs),
      detail: `${formatCount(summary.latencyMs.samples)} response samples`,
      icon: Gauge,
    },
    {
      key: "p95",
      label: "p95 latency",
      value: formatMs(summary.latencyMs.p95Ms),
      detail: "Nearest-rank percentile",
      icon: Timer,
    },
    {
      key: "p99",
      label: "p99 latency",
      value: formatMs(summary.latencyMs.p99Ms),
      detail: "Unstable with small samples",
      icon: Timer,
    },
    {
      key: "rps",
      label: "Requests / second",
      value: formatRate(summary.throughput.finishedPerSecond),
      detail: `${formatCount(summary.throughput.finished)} finished / ${formatSeconds(summary.throughput.measuredSeconds)}`,
      icon: TrendingUp,
    },
    {
      key: "success",
      label: "HTTP success rate",
      value: formatPercent(summary.throughput.successRatePercent),
      detail: `${formatCount(summary.counts.success)} of ${formatCount(summary.throughput.finished)} finished attempts`,
      icon: Percent,
    },
    {
      key: "errors",
      label: "Errors",
      value: formatCount(totalErrors),
      detail: `${formatCount(summary.counts.httpErrors)} HTTP · ${formatCount(summary.counts.transportErrors)} transport`,
      icon: AlertTriangle,
    },
  ];

  return (
    <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3" data-testid="summary-cards">
      {cards.map((card) => {
        const Icon = card.icon ?? Activity;
        return (
          <Card key={card.key} data-testid={`summary-card-${card.key}`}>
            <CardHeader className="flex-row items-center justify-between space-y-0 pb-2">
              <CardTitle className="text-sm font-medium text-muted-foreground">{card.label}</CardTitle>
              <Icon className="h-4 w-4 text-muted-foreground" aria-hidden="true" />
            </CardHeader>
            <CardContent className="space-y-1">
              <p className="text-2xl font-semibold tracking-tight">{card.value}</p>
              <p className="text-xs text-muted-foreground">{card.detail}</p>
            </CardContent>
          </Card>
        );
      })}
    </div>
  );
}
