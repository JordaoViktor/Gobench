import type { ReactNode } from "react";
import { describe, expect, it, vi, beforeEach, afterEach } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { BenchmarkApp } from "@/components/benchmark-app";
import type { Snapshot, Summary } from "@/lib/types";

vi.mock("recharts", () => ({
  ResponsiveContainer: ({ children }: { children: ReactNode }) => <div>{children}</div>,
  BarChart: ({ children }: { children: ReactNode }) => <div data-testid="mock-chart">{children}</div>,
  Bar: () => null,
  XAxis: () => null,
  YAxis: () => null,
  CartesianGrid: () => null,
  Tooltip: () => null,
}));

class MockEventSource {
  static instances: MockEventSource[] = [];
  url: string;
  closed = false;
  onerror: ((event: Event) => void) | null = null;
  private listeners = new Map<string, Set<(event: MessageEvent<string>) => void>>();

  constructor(url: string) {
    this.url = url;
    MockEventSource.instances.push(this);
  }

  addEventListener(name: string, listener: (event: MessageEvent<string>) => void) {
    const set = this.listeners.get(name) ?? new Set();
    set.add(listener);
    this.listeners.set(name, set);
  }

  close() {
    this.closed = true;
  }

  emit(name: string, snapshot: Snapshot) {
    const event = { data: JSON.stringify(snapshot) } as MessageEvent<string>;
    for (const listener of this.listeners.get(name) ?? []) {
      listener(event);
    }
  }

  triggerError() {
    this.onerror?.(new Event("error"));
  }
}

function jsonResponse(body: unknown, status = 200): Response {
  return {
    ok: status >= 200 && status < 300,
    status,
    json: async () => body,
  } as Response;
}

function makeSummary(overrides: Partial<Summary> = {}): Summary {
  const counts = {
    requested: 10,
    started: 10,
    finished: 10,
    canceled: 0,
    unstarted: 0,
    success: 9,
    httpErrors: 1,
    transportErrors: 0,
    truncated: 0,
  };
  return {
    counts,
    latencyMs: {
      samples: 10,
      minMs: 1,
      maxMs: 25,
      meanMs: 12.5,
      p50Ms: 11,
      p95Ms: 20,
      p99Ms: 25,
    },
    fullBodyLatencyMs: {
      samples: 10,
      minMs: 1,
      maxMs: 25,
      meanMs: 12.5,
      p50Ms: 11,
      p95Ms: 20,
      p99Ms: 25,
    },
    truncatedLatencyMs: { samples: 0, minMs: null, maxMs: null, meanMs: null, p50Ms: null, p95Ms: null, p99Ms: null },
    throughput: {
      measuredSeconds: 2,
      finished: 10,
      finishedPerSecond: 5,
      successPerSecond: 4.5,
      successRatePercent: 90,
    },
    statusCounts: { "200": 9, "500": 1 },
    errors: { transportErrors: 0, timeouts: 0, dns: 0, connect: 0, tls: 0, read: 0, other: 0 },
    perSecond: [
      { second: 0, finished: 4, success: 4, httpErrors: 0, transportErrors: 0, truncated: 0 },
      { second: 1, finished: 6, success: 5, httpErrors: 1, transportErrors: 0, truncated: 0 },
    ],
    histogram: [
      { upperBoundMs: 10, count: 4 },
      { upperBoundMs: 25, count: 6 },
    ],
    trace: {
      dns: { samples: 0, minMs: null, maxMs: null, meanMs: null, p50Ms: null, p95Ms: null, p99Ms: null },
      connect: { samples: 1, minMs: 0.4, maxMs: 0.4, meanMs: 0.4, p50Ms: 0.4, p95Ms: 0.4, p99Ms: 0.4 },
      tls: { samples: 0, minMs: null, maxMs: null, meanMs: null, p50Ms: null, p95Ms: null, p99Ms: null },
      ttfb: { samples: 10, minMs: 5, maxMs: 8, meanMs: 6, p50Ms: 5, p95Ms: 8, p99Ms: 8 },
    },
    ...overrides,
  };
}

function makeRunningSnapshot(id = "run-1"): Snapshot {
  return {
    runId: id,
    status: "running",
    config: {
      url: "http://localhost:8081/demo/ok",
      method: "GET",
      requests: 10,
      concurrency: 2,
      timeoutMs: 5000,
      maxRps: 20,
      authorized: true,
    },
    startedAt: "2026-01-01T00:00:00Z",
    elapsedMs: 400,
    progress: {
      requested: 10,
      started: 2,
      finished: 0,
      canceled: 0,
      unstarted: 8,
      success: 0,
      httpErrors: 0,
      transportErrors: 0,
      truncated: 0,
    },
  };
}

function makeCompletedSnapshot(id = "run-1"): Snapshot {
  const summary = makeSummary();
  return {
    ...makeRunningSnapshot(id),
    status: "completed",
    finishedAt: "2026-01-01T00:00:02Z",
    elapsedMs: 2000,
    progress: summary.counts,
    result: summary,
  };
}

async function fillValidForm(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole("button", { name: /use demo endpoint/i }));
  await user.click(screen.getByRole("checkbox", { name: /authorized/i }));
}

describe("BenchmarkApp", () => {
  const fetchMock = vi.fn();

  beforeEach(() => {
    MockEventSource.instances = [];
    vi.stubGlobal("fetch", fetchMock);
    vi.stubGlobal("EventSource", MockEventSource);
    fetchMock.mockReset();
    fetchMock.mockResolvedValue(jsonResponse({ runs: [] }, 200));
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("shows an empty state without synthetic metrics or charts", () => {
    render(<BenchmarkApp demoUrl="http://localhost:8081/demo/ok" />);
    expect(screen.getByTestId("empty-state")).toBeInTheDocument();
    expect(screen.queryByTestId("summary-cards")).not.toBeInTheDocument();
    expect(screen.queryByText("Latency histogram")).not.toBeInTheDocument();
    expect(screen.queryByText(/ms/)).not.toBeInTheDocument();
  });

  it("validates the form before calling the API", async () => {
    const user = userEvent.setup();
    render(<BenchmarkApp demoUrl="http://localhost:8081/demo/ok" />);
    await user.click(screen.getByRole("button", { name: /run benchmark/i }));

    expect(fetchMock).not.toHaveBeenCalled();
    expect(screen.getByText(/endpoint url is required/i)).toBeInTheDocument();
    expect(screen.getByText(/confirm you are authorized/i)).toBeInTheDocument();

    await user.type(screen.getByLabelText(/^requests$/i), "1001");
    await user.click(screen.getByRole("button", { name: /run benchmark/i }));
    expect(screen.getByText(/requests must be a whole number between 1 and 1,000/i)).toBeInTheDocument();
  });

  it("runs a benchmark, streams progress and renders real metrics and exports", async () => {
    const user = userEvent.setup();
    fetchMock.mockResolvedValueOnce(jsonResponse(makeRunningSnapshot(), 202));
    const clicked: HTMLAnchorElement[] = [];
    vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (this: HTMLAnchorElement) {
      clicked.push(this);
    });
    const createObjectURL = vi.fn(() => "blob:gobench");
    const revokeObjectURL = vi.fn();
    Object.defineProperty(URL, "createObjectURL", { value: createObjectURL, configurable: true });
    Object.defineProperty(URL, "revokeObjectURL", { value: revokeObjectURL, configurable: true });

    render(<BenchmarkApp demoUrl="http://localhost:8081/demo/ok" />);
    await fillValidForm(user);
    await user.clear(screen.getByLabelText(/^requests/i));
    await user.type(screen.getByLabelText(/^requests/i), "10");
    await user.clear(screen.getByLabelText(/^concurrency/i));
    await user.type(screen.getByLabelText(/^concurrency/i), "2");
    await user.click(screen.getByRole("button", { name: /run benchmark/i }));

    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1));
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe("/api/v1/runs");
    expect(init.method).toBe("POST");
    expect(JSON.parse(String(init.body))).toEqual({
      url: "http://localhost:8081/demo/ok",
      method: "GET",
      requests: 10,
      concurrency: 2,
      timeoutMs: 5000,
      maxRps: 20,
      authorized: true,
    });

    expect(MockEventSource.instances).toHaveLength(1);
    const es = MockEventSource.instances[0];
    expect(es.url).toBe("/api/v1/runs/run-1/events");

    const running = makeRunningSnapshot();
    running.progress.finished = 4;
    running.progress.started = 5;
    running.progress.success = 4;
    running.progress.unstarted = 5;
    running.elapsedMs = 1200;
    es.emit("progress", running);

    expect(await screen.findByTestId("progress-count")).toHaveTextContent("Completed 4 / 10");
    expect(screen.getByText(/elapsed 1.20 s/i)).toBeInTheDocument();
    expect(screen.getByRole("progressbar")).toHaveAttribute("aria-valuenow", "4");

    es.emit("completed", makeCompletedSnapshot());
    expect(es.closed).toBe(true);
    expect(await screen.findByTestId("summary-cards")).toBeInTheDocument();

    const avg = screen.getByTestId("summary-card-avg");
    expect(within(avg).getByText("12.5 ms")).toBeInTheDocument();
    expect(within(screen.getByTestId("summary-card-p95")).getByText("20.0 ms")).toBeInTheDocument();
    expect(within(screen.getByTestId("summary-card-rps")).getByText("5.0 req/s")).toBeInTheDocument();
    expect(within(screen.getByTestId("summary-card-success")).getByText("90.0%")).toBeInTheDocument();
    expect(within(screen.getByTestId("summary-card-errors")).getByText("1")).toBeInTheDocument();
    expect(screen.getByTestId("run-status")).toHaveTextContent("Completed");
    expect(screen.getByTestId("errors-banner")).toHaveTextContent(/completed with 1 http or transport error/i);
    expect(screen.getByText("Latency histogram")).toBeInTheDocument();
    expect(screen.getByText("Throughput per second")).toBeInTheDocument();
    expect(screen.getByRole("table", { name: /http status counts/i })).toBeInTheDocument();
    expect(screen.getByText("Network phase timings")).toBeInTheDocument();
    expect(screen.getByText("p50 5.00 ms · p95 8.00 ms")).toBeInTheDocument();
    expect(screen.getAllByText(/not observed/i).length).toBeGreaterThan(0);
    expect(screen.getByTestId("no-baseline")).toBeInTheDocument();

    await user.click(screen.getByTestId("export-json"));
    await user.click(screen.getByTestId("export-csv"));
    expect(createObjectURL).toHaveBeenCalledTimes(2);
    expect(clicked.map((a) => a.download)).toEqual(["gobench-run-1.json", "gobench-run-1.csv"]);

    await user.click(screen.getByTestId("reset-run"));
    expect(screen.getByTestId("empty-state")).toBeInTheDocument();
    expect(screen.getByLabelText(/endpoint url/i)).toHaveValue("http://localhost:8081/demo/ok");
  });

  it("cancels an active run and clearly displays the canceled partial outcome", async () => {
    const user = userEvent.setup();
    fetchMock
      .mockResolvedValueOnce(jsonResponse(makeRunningSnapshot(), 202))
      .mockResolvedValueOnce(jsonResponse(makeRunningSnapshot(), 200));

    render(<BenchmarkApp demoUrl="http://localhost:8081/demo/ok" />);
    await fillValidForm(user);
    await user.click(screen.getByRole("button", { name: /run benchmark/i }));
    await waitFor(() => expect(MockEventSource.instances).toHaveLength(1));

    const cancelButton = await screen.findByRole("button", { name: /^cancel$/i });
    await user.click(cancelButton);

    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2));
    const [url, init] = fetchMock.mock.calls[1] as [string, RequestInit];
    expect(url).toBe("/api/v1/runs/run-1/cancel");
    expect(init.method).toBe("POST");

    const es = MockEventSource.instances[0];
    const canceled: Snapshot = {
      ...makeRunningSnapshot(),
      status: "canceled",
      reason: "canceled",
      progress: {
        requested: 10,
        started: 3,
        finished: 1,
        canceled: 2,
        unstarted: 7,
        success: 1,
        httpErrors: 0,
        transportErrors: 0,
        truncated: 0,
      },
    };
    es.emit("canceled", canceled);

    expect(await screen.findByTestId("run-status")).toHaveTextContent("Canceled");
    expect(screen.getByTestId("canceled-banner")).toHaveTextContent(/showing partial results/i);
    expect(screen.queryByTestId("summary-cards")).not.toBeInTheDocument();
    expect(es.closed).toBe(true);
  });

  it("shows an API error state and maps field errors", async () => {
    const user = userEvent.setup();
    fetchMock.mockResolvedValueOnce(
      jsonResponse(
        {
          error: {
            code: "run_active",
            message: "another benchmark run is already active",
          },
        },
        409,
      ),
    );

    render(<BenchmarkApp demoUrl="http://localhost:8081/demo/ok" />);
    await fillValidForm(user);
    await user.click(screen.getByRole("button", { name: /run benchmark/i }));

    expect(await screen.findByTestId("request-error")).toHaveTextContent(/already active/i);
    expect(screen.queryByTestId("summary-cards")).not.toBeInTheDocument();
    expect(screen.getByTestId("empty-state")).toBeInTheDocument();
  });

  it("compares the current run against a compatible baseline from history", async () => {
    const user = userEvent.setup();
    const completed = makeCompletedSnapshot("run-1");
    const baseline: Snapshot = {
      ...makeCompletedSnapshot("run-0"),
      startedAt: "2025-12-31T23:00:00Z",
      result: makeSummary({
        latencyMs: { ...makeSummary().latencyMs, p95Ms: 10, meanMs: 8 },
        throughput: { ...makeSummary().throughput, finishedPerSecond: 10 },
      }),
    };
    const comparison = {
      currentRunId: "run-1",
      baselineRunId: "run-0",
      compatible: true,
      p95Ms: { baseline: 10, current: 20, deltaPercent: 100 },
      throughput: { baseline: 10, current: 5, deltaPercent: -50 },
      note: "Comparison is descriptive only.",
    };
    fetchMock.mockImplementation(async (url: string) => {
      if (url === "/api/v1/runs") return jsonResponse(makeRunningSnapshot("run-1"), 202);
      if (url === "/api/v1/history?limit=20") return jsonResponse({ runs: [completed, baseline] }, 200);
      if (url === "/api/v1/runs/run-1/compare?baseline=run-0") return jsonResponse(comparison, 200);
      throw new Error(`unexpected fetch ${url}`);
    });

    render(<BenchmarkApp demoUrl="http://localhost:8081/demo/ok" />);
    await fillValidForm(user);
    await user.click(screen.getByRole("button", { name: /run benchmark/i }));
    await waitFor(() => expect(MockEventSource.instances).toHaveLength(1));
    MockEventSource.instances[0].emit("completed", completed);

    const select = await screen.findByLabelText(/baseline run/i);
    await waitFor(() => expect(within(select).getAllByRole("option").length).toBeGreaterThan(1));
    await user.selectOptions(select, "run-0");
    await user.click(screen.getByRole("button", { name: /^compare$/i }));

    const result = await screen.findByTestId("comparison-result");
    expect(within(result).getByText("10.0 ms → 20.0 ms")).toBeInTheDocument();
    expect(within(result).getByText("+100.0%")).toBeInTheDocument();
    expect(within(result).getByText("10.0 req/s → 5.0 req/s")).toBeInTheDocument();
    expect(within(result).getByText("-50.0%")).toBeInTheDocument();
    expect(within(result).getByText(/descriptive only/i)).toBeInTheDocument();
  });

  it("recovers run state with GET after an SSE disconnect", async () => {
    const user = userEvent.setup();
    fetchMock
      .mockResolvedValueOnce(jsonResponse(makeRunningSnapshot(), 202))
      .mockResolvedValueOnce(jsonResponse(makeCompletedSnapshot(), 200));

    render(<BenchmarkApp demoUrl="http://localhost:8081/demo/ok" />);
    await fillValidForm(user);
    await user.click(screen.getByRole("button", { name: /run benchmark/i }));
    await waitFor(() => expect(MockEventSource.instances).toHaveLength(1));

    const es = MockEventSource.instances[0];
    es.triggerError();
    expect(await screen.findByText(/recovering run state/i)).toBeInTheDocument();

    await waitFor(
      () =>
        expect(
          fetchMock.mock.calls.some(([url]) => url === "/api/v1/runs/run-1"),
        ).toBe(true),
      { timeout: 2500 },
    );
    expect(fetchMock.mock.calls[1][0]).toBe("/api/v1/runs/run-1");
    expect(await screen.findByTestId("summary-cards")).toBeInTheDocument();
    expect(es.closed).toBe(true);
  });
});
