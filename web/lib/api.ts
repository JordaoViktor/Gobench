import type { Snapshot } from "./types";

export class ApiError extends Error {
  status: number;
  code: string;
  fields?: { field: string; message: string }[];

  constructor(message: string, status = 0, code = "error", fields?: { field: string; message: string }[]) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.fields = fields;
  }
}

async function parseError(res: Response): Promise<ApiError> {
  try {
    const body = (await res.json()) as { error?: { code?: string; message?: string; fields?: { field: string; message: string }[] } };
    if (body.error) {
      return new ApiError(
        body.error.message ?? `Request failed with status ${res.status}`,
        res.status,
        body.error.code ?? "error",
        body.error.fields,
      );
    }
  } catch {
    // fall through
  }
  return new ApiError(`Request failed with status ${res.status}`, res.status, "error");
}

export async function startRun(config: import("./types").BenchmarkConfig): Promise<Snapshot> {
  let res: Response;
  try {
    res = await fetch("/api/v1/runs", {
      method: "POST",
      headers: { "Content-Type": "application/json", Accept: "application/json" },
      body: JSON.stringify(config),
    });
  } catch {
    throw new ApiError("Cannot reach the GoBench API. Is it running?", 0, "network_error");
  }
  if (!res.ok) throw await parseError(res);
  return (await res.json()) as Snapshot;
}

export async function cancelRun(id: string): Promise<Snapshot> {
  let res: Response;
  try {
    res = await fetch(`/api/v1/runs/${encodeURIComponent(id)}/cancel`, {
      method: "POST",
      headers: { "Content-Type": "application/json", Accept: "application/json" },
      body: "{}",
    });
  } catch {
    throw new ApiError("Cannot reach the GoBench API. Is it running?", 0, "network_error");
  }
  if (!res.ok) throw await parseError(res);
  return (await res.json()) as Snapshot;
}

export async function getRun(id: string): Promise<Snapshot> {
  let res: Response;
  try {
    res = await fetch(`/api/v1/runs/${encodeURIComponent(id)}`, {
      method: "GET",
      headers: { Accept: "application/json" },
      cache: "no-store",
    });
  } catch {
    throw new ApiError("Cannot reach the GoBench API. Is it running?", 0, "network_error");
  }
  if (!res.ok) throw await parseError(res);
  return (await res.json()) as Snapshot;
}

export function runEventsUrl(id: string): string {
  return `/api/v1/runs/${encodeURIComponent(id)}/events`;
}

export async function getHistory(limit = 20): Promise<Snapshot[]> {
  let res: Response;
  try {
    res = await fetch(`/api/v1/history?limit=${limit}`, {
      method: "GET",
      headers: { Accept: "application/json" },
      cache: "no-store",
    });
  } catch {
    throw new ApiError("Cannot reach the GoBench API. Is it running?", 0, "network_error");
  }
  if (!res.ok) throw await parseError(res);
  const body = (await res.json()) as import("./types").HistoryResponse;
  return body.runs ?? [];
}

export async function compareRuns(currentRunId: string, baselineRunId: string): Promise<import("./types").Comparison> {
  let res: Response;
  try {
    res = await fetch(
      `/api/v1/runs/${encodeURIComponent(currentRunId)}/compare?baseline=${encodeURIComponent(baselineRunId)}`,
      {
        method: "GET",
        headers: { Accept: "application/json" },
        cache: "no-store",
      },
    );
  } catch {
    throw new ApiError("Cannot reach the GoBench API. Is it running?", 0, "network_error");
  }
  if (!res.ok) throw await parseError(res);
  return (await res.json()) as import("./types").Comparison;
}
