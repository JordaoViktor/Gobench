"use client";

import { Loader2, Square } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { formatCount, formatElapsed } from "@/lib/format";
import type { Snapshot } from "@/lib/types";

interface ProgressPanelProps {
  snapshot: Snapshot;
  canceling: boolean;
  connectionIssue: string | null;
  onCancel: () => void;
}

export function ProgressPanel({ snapshot, canceling, connectionIssue, onCancel }: ProgressPanelProps) {
  const progress = snapshot.progress;
  const total = Math.max(progress.requested, 1);
  const completed = progress.finished;
  const percent = Math.min(100, Math.round((completed / total) * 100));

  return (
    <Card aria-live="polite">
      <CardHeader className="flex-row items-center justify-between space-y-0">
        <CardTitle className="flex items-center gap-2">
          <Loader2 className="h-4 w-4 animate-spin text-primary" aria-hidden="true" />
          Running benchmark
        </CardTitle>
        <Button type="button" variant="outline" size="sm" onClick={onCancel} disabled={canceling}>
          <Square className="h-3.5 w-3.5" aria-hidden="true" />
          {canceling ? "Canceling…" : "Cancel"}
        </Button>
      </CardHeader>
      <CardContent className="space-y-3">
        <div
          role="progressbar"
          aria-label="Benchmark progress"
          aria-valuemin={0}
          aria-valuemax={progress.requested}
          aria-valuenow={completed}
          aria-valuetext={`${completed} of ${progress.requested} attempts finished`}
          className="h-2.5 w-full overflow-hidden rounded-full bg-muted"
        >
          <div
            className="h-full rounded-full bg-primary transition-[width] duration-200"
            style={{ width: `${percent}%` }}
          />
        </div>
        <div className="flex flex-wrap items-center justify-between gap-2 text-sm">
          <span data-testid="progress-count">
            Completed {formatCount(completed)} / {formatCount(progress.requested)}
          </span>
          <span className="text-muted-foreground">Elapsed {formatElapsed(snapshot.elapsedMs)}</span>
        </div>
        <div className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground">
          <span>Started {formatCount(progress.started)}</span>
          <span>Success {formatCount(progress.success)}</span>
          <span>HTTP errors {formatCount(progress.httpErrors)}</span>
          <span>Transport errors {formatCount(progress.transportErrors)}</span>
          {progress.canceled > 0 ? <span>Canceled {formatCount(progress.canceled)}</span> : null}
        </div>
        {connectionIssue ? (
          <p className="text-xs font-medium text-yellow-700 dark:text-yellow-300">{connectionIssue}</p>
        ) : null}
      </CardContent>
    </Card>
  );
}
