"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { Activity } from "lucide-react";
import { BaselineCompare } from "@/components/baseline-compare";
import { BenchmarkForm } from "@/components/benchmark-form";
import { ProgressPanel } from "@/components/progress-panel";
import { ResultsPanel } from "@/components/results-panel";
import { ThemeToggle } from "@/components/theme-toggle";
import { Alert } from "@/components/ui/alert";
import { Card, CardContent } from "@/components/ui/card";
import { ApiError, cancelRun, getRun, runEventsUrl, startRun } from "@/lib/api";
import type { Snapshot } from "@/lib/types";
import { DEFAULT_FORM, type FormErrors, type FormState, validateForm } from "@/lib/validation";

const backendFieldMap: Record<string, keyof FormState> = {
  url: "url",
  requests: "requests",
  concurrency: "concurrency",
  timeoutMs: "timeoutSeconds",
  maxRps: "maxRps",
  authorized: "authorized",
};

export function BenchmarkApp({ demoUrl }: { demoUrl: string }) {
  const [form, setForm] = useState<FormState>(DEFAULT_FORM);
  const [fieldErrors, setFieldErrors] = useState<FormErrors>({});
  const [snapshot, setSnapshot] = useState<Snapshot | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [canceling, setCanceling] = useState(false);
  const [requestError, setRequestError] = useState<string | null>(null);
  const [connectionIssue, setConnectionIssue] = useState<string | null>(null);

  const esRef = useRef<EventSource | null>(null);
  const retryRef = useRef<number | null>(null);
  const activeRunRef = useRef<string | null>(null);

  const closeStream = useCallback(() => {
    if (esRef.current) {
      esRef.current.close();
      esRef.current = null;
    }
    if (retryRef.current !== null) {
      window.clearTimeout(retryRef.current);
      retryRef.current = null;
    }
  }, []);

  useEffect(() => closeStream, [closeStream]);

  const recover = useCallback(async (id: string) => {
    try {
      const next = await getRun(id);
      if (activeRunRef.current !== id) return;
      setSnapshot(next);
      setConnectionIssue(null);
      if (next.status !== "running") {
        if (esRef.current) {
          esRef.current.close();
          esRef.current = null;
        }
      }
    } catch {
      if (activeRunRef.current === id) {
        setConnectionIssue("Connection interrupted. Still trying to recover run state…");
      }
    }
  }, []);

  const connect = useCallback(
    (id: string) => {
      closeStream();
      if (typeof EventSource === "undefined") return;
      const es = new EventSource(runEventsUrl(id));
      esRef.current = es;
      const onData = (event: Event) => {
        if (activeRunRef.current !== id) return;
        try {
          const next = JSON.parse((event as MessageEvent<string>).data) as Snapshot;
          setSnapshot(next);
          setConnectionIssue(null);
          if (next.status !== "running") {
            es.close();
            if (esRef.current === es) esRef.current = null;
          }
        } catch {
          // Ignore malformed events; the next snapshot or GET recovery will resync.
        }
      };
      for (const name of ["progress", "completed", "canceled", "failed"]) {
        es.addEventListener(name, onData);
      }
      es.onerror = () => {
        if (activeRunRef.current !== id || esRef.current !== es) return;
        setConnectionIssue("Stream interrupted. Recovering run state…");
        if (retryRef.current !== null) {
          window.clearTimeout(retryRef.current);
        }
        retryRef.current = window.setTimeout(() => {
          retryRef.current = null;
          void recover(id);
        }, 1000);
      };
    },
    [closeStream, recover],
  );

  const handleSubmit = useCallback(async () => {
    if (submitting || snapshot?.status === "running") return;
    setRequestError(null);
    setConnectionIssue(null);
    const { config, errors } = validateForm(form);
    setFieldErrors(errors);
    if (!config) return;

    setSubmitting(true);
    try {
      const created = await startRun(config);
      activeRunRef.current = created.runId;
      setSnapshot(created);
      if (created.status === "running") {
        connect(created.runId);
      } else {
        closeStream();
      }
    } catch (error) {
      if (error instanceof ApiError) {
        if (error.fields && error.fields.length > 0) {
          const mapped: FormErrors = {};
          for (const field of error.fields) {
            const formKey = backendFieldMap[field.field];
            if (formKey) mapped[formKey] = field.message;
          }
          setFieldErrors(mapped);
          if (Object.keys(mapped).length === 0) {
            setRequestError(error.message);
          }
        } else {
          setRequestError(error.message);
        }
      } else {
        setRequestError("Unexpected error while starting the benchmark.");
      }
    } finally {
      setSubmitting(false);
    }
  }, [closeStream, connect, form, snapshot?.status, submitting]);

  const handleCancel = useCallback(async () => {
    const id = activeRunRef.current;
    if (!id || canceling) return;
    setCanceling(true);
    try {
      const updated = await cancelRun(id);
      if (updated.status !== "running") {
        setSnapshot(updated);
        closeStream();
      }
    } catch (error) {
      setRequestError(error instanceof ApiError ? error.message : "Failed to cancel the run.");
    } finally {
      setCanceling(false);
    }
  }, [canceling, closeStream]);

  const handleReset = useCallback(() => {
    closeStream();
    activeRunRef.current = null;
    setSnapshot(null);
    setCanceling(false);
    setConnectionIssue(null);
    setRequestError(null);
    setFieldErrors({});
  }, [closeStream]);

  const handleFormChange = useCallback((next: FormState) => {
    setForm(next);
    setFieldErrors({});
  }, []);

  const handleUseDemo = useCallback(() => {
    setForm((previous) => ({ ...previous, url: demoUrl }));
    setFieldErrors({});
  }, [demoUrl]);

  const running = snapshot?.status === "running";

  return (
    <main className="mx-auto w-full max-w-5xl px-4 py-8 sm:px-6 lg:px-8">
      <header className="mb-8 flex items-start justify-between gap-4">
        <div className="flex items-start gap-3">
          <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-primary text-primary-foreground">
            <Activity className="h-5 w-5" aria-hidden="true" />
          </div>
          <div>
            <h1 className="text-xl font-semibold tracking-tight">GoBench</h1>
            <p className="text-sm text-muted-foreground">
              Local-first HTTP benchmark for endpoints you own or are authorized to test.
            </p>
          </div>
        </div>
        <ThemeToggle />
      </header>

      <div className="space-y-6">
        <BenchmarkForm
          form={form}
          errors={fieldErrors}
          running={running}
          submitting={submitting}
          onChange={handleFormChange}
          onSubmit={() => void handleSubmit()}
          onUseDemo={handleUseDemo}
        />

        {requestError ? (
          <Alert data-testid="request-error">{requestError}</Alert>
        ) : null}

        {snapshot && running ? (
          <ProgressPanel
            snapshot={snapshot}
            canceling={canceling}
            connectionIssue={connectionIssue}
            onCancel={() => void handleCancel()}
          />
        ) : null}

        {snapshot && !running ? (
          <>
            <ResultsPanel
              snapshot={snapshot}
              running={running}
              onSubmit={() => void handleSubmit()}
              onReset={handleReset}
            />
            <BaselineCompare current={snapshot} />
          </>
        ) : null}

        {!snapshot ? (
          <Card>
            <CardContent className="pt-5 text-sm text-muted-foreground" data-testid="empty-state">
              No results yet. Configure an authorized endpoint and run a benchmark. Metrics and charts appear only
              after real requests complete; no sample data is shown.
            </CardContent>
          </Card>
        ) : null}
      </div>

      <footer className="mt-10 border-t border-border pt-4 text-xs text-muted-foreground">
        GoBench measures observed client-side performance from this machine. Results are kept in memory and exported
        locally; no telemetry, accounts, or cloud services are used.
      </footer>
    </main>
  );
}
