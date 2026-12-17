"use client";

import { Activity, ChevronDown, Loader2, Play, ShieldCheck } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import type { FormErrors, FormState } from "@/lib/validation";

interface BenchmarkFormProps {
  form: FormState;
  errors: FormErrors;
  running: boolean;
  submitting: boolean;
  onChange: (next: FormState) => void;
  onSubmit: () => void;
  onUseDemo: () => void;
}

function errorProps(errors: FormErrors, field: keyof FormState) {
  const message = errors[field];
  if (!message) return {};
  return {
    "aria-invalid": true,
    "aria-describedby": `${String(field)}-error`,
  } as const;
}

function FieldError({ field, errors }: { field: keyof FormState; errors: FormErrors }) {
  const message = errors[field];
  if (!message) return null;
  return (
    <p id={`${String(field)}-error`} className="text-xs font-medium text-destructive">
      {message}
    </p>
  );
}

export function BenchmarkForm({
  form,
  errors,
  running,
  submitting,
  onChange,
  onSubmit,
  onUseDemo,
}: BenchmarkFormProps) {
  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          <Activity className="h-4 w-4 text-primary" aria-hidden="true" />
          Benchmark configuration
        </CardTitle>
        <CardDescription>
          Send bounded GET requests from this machine to an endpoint you own or are authorized to test.
        </CardDescription>
      </CardHeader>
      <CardContent>
        <form
          onSubmit={(event) => {
            event.preventDefault();
            onSubmit();
          }}
          noValidate
          className="space-y-5"
        >
          <div className="space-y-2">
            <Label htmlFor="url">Endpoint URL</Label>
            <div className="flex flex-col gap-2 sm:flex-row">
              <Input
                id="url"
                name="url"
                type="url"
                inputMode="url"
                autoComplete="off"
                spellCheck={false}
                placeholder="http://localhost:8081/demo/ok"
                value={form.url}
                onChange={(event) => onChange({ ...form, url: event.target.value })}
                {...errorProps(errors, "url")}
              />
              <Button type="button" variant="outline" onClick={onUseDemo} className="sm:shrink-0">
                Use demo endpoint
              </Button>
            </div>
            <FieldError field="url" errors={errors} />
          </div>

          <div className="grid gap-4 sm:grid-cols-3">
            <div className="space-y-2">
              <Label htmlFor="method">Method</Label>
              <Input id="method" name="method" value="GET" readOnly disabled aria-describedby="method-note" />
              <p id="method-note" className="text-xs text-muted-foreground">
                GET only in this MVP.
              </p>
            </div>
            <div className="space-y-2">
              <Label htmlFor="requests">Requests</Label>
              <Input
                id="requests"
                name="requests"
                type="number"
                min={1}
                max={1000}
                step={1}
                value={form.requests}
                onChange={(event) => onChange({ ...form, requests: event.target.value })}
                {...errorProps(errors, "requests")}
              />
              <FieldError field="requests" errors={errors} />
            </div>
            <div className="space-y-2">
              <Label htmlFor="concurrency">Concurrency</Label>
              <Input
                id="concurrency"
                name="concurrency"
                type="number"
                min={1}
                max={20}
                step={1}
                value={form.concurrency}
                onChange={(event) => onChange({ ...form, concurrency: event.target.value })}
                {...errorProps(errors, "concurrency")}
              />
              <FieldError field="concurrency" errors={errors} />
            </div>
          </div>

          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="timeout-seconds">Timeout (seconds)</Label>
              <Input
                id="timeout-seconds"
                name="timeoutSeconds"
                type="number"
                min={1}
                max={15}
                step={0.5}
                value={form.timeoutSeconds}
                onChange={(event) => onChange({ ...form, timeoutSeconds: event.target.value })}
                {...errorProps(errors, "timeoutSeconds")}
              />
              <FieldError field="timeoutSeconds" errors={errors} />
            </div>
            <div className="flex items-end">
              <p className="text-xs text-muted-foreground">
                Per-request timeout. Timeouts are counted separately and excluded from latency percentiles.
              </p>
            </div>
          </div>

          <details className="rounded-lg border border-border bg-muted/30 px-4 py-3">
            <summary className="flex cursor-pointer list-none items-center justify-between text-sm font-medium">
              Advanced options
              <ChevronDown className="h-4 w-4 text-muted-foreground" aria-hidden="true" />
            </summary>
            <div className="mt-4 grid gap-4 sm:grid-cols-2">
              <div className="space-y-2">
                <Label htmlFor="max-rps">Max requests/second</Label>
                <Input
                  id="max-rps"
                  name="maxRps"
                  type="number"
                  min={1}
                  max={50}
                  step={1}
                  value={form.maxRps}
                  onChange={(event) => onChange({ ...form, maxRps: event.target.value })}
                  {...errorProps(errors, "maxRps")}
                />
                <FieldError field="maxRps" errors={errors} />
              </div>
              <div className="flex items-end">
                <p className="text-xs text-muted-foreground">
                  Global start-rate cap shared by all workers. One active run is allowed at a time.
                </p>
              </div>
            </div>
          </details>

          <div className="space-y-2">
            <div className="flex items-start gap-3">
              <Checkbox
                id="authorized"
                checked={form.authorized}
                onCheckedChange={(checked) => onChange({ ...form, authorized: checked === true })}
                aria-describedby="authorized-note"
                aria-invalid={errors.authorized ? true : undefined}
              />
              <div className="space-y-1">
                <Label htmlFor="authorized" className="cursor-pointer">
                  I am authorized to test this endpoint
                </Label>
                <p id="authorized-note" className="text-xs text-muted-foreground">
                  Only test endpoints you own or have explicit permission to test. Even GET requests can have side
                  effects; use a test environment.
                </p>
              </div>
            </div>
            <FieldError field="authorized" errors={errors} />
          </div>

          <div className="flex flex-col gap-3 rounded-lg border border-border bg-muted/40 p-4 text-xs text-muted-foreground sm:flex-row sm:items-center sm:justify-between">
            <span className="flex items-center gap-2">
              <ShieldCheck className="h-4 w-4 text-primary" aria-hidden="true" />
              Requests run locally from this GoBench process. No accounts, telemetry, or cloud services.
            </span>
            <span>Observed client-side performance only.</span>
          </div>

          <Button type="submit" size="lg" disabled={running || submitting} className="w-full sm:w-auto">
            {submitting ? (
              <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />
            ) : (
              <Play className="h-4 w-4" aria-hidden="true" />
            )}
            {submitting ? "Starting…" : "Run benchmark"}
          </Button>
        </form>
      </CardContent>
    </Card>
  );
}
