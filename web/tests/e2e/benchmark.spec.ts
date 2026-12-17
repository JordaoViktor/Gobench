import { readFile } from "node:fs/promises";
import { expect, test } from "@playwright/test";

test("runs a real local benchmark, shows results, and exports JSON/CSV", async ({ page }) => {
  await page.goto("/");
  await expect(page.getByTestId("empty-state")).toBeVisible();
  await expect(page.getByTestId("summary-cards")).toHaveCount(0);

  await page.getByRole("button", { name: /use demo endpoint/i }).click();
  await expect(page.getByLabel(/endpoint url/i)).toHaveValue("http://127.0.0.1:8081/demo/ok");

  await page.getByLabel(/^requests$/i).fill("20");
  await page.getByLabel(/^concurrency$/i).fill("4");
  await page.getByRole("checkbox", { name: /authorized/i }).check();
  await page.getByRole("button", { name: /run benchmark/i }).click();

  await expect(page.getByRole("progressbar", { name: /benchmark progress/i })).toBeVisible();
  await expect(page.getByRole("button", { name: /run benchmark/i })).toBeDisabled();

  await expect(page.getByTestId("run-status")).toHaveText("Completed", { timeout: 20_000 });
  await expect(page.getByTestId("summary-cards")).toBeVisible();
  await expect(page.getByTestId("summary-card-avg")).toContainText(/\d+(\.\d+)? (ms|s)/);
  await expect(page.getByTestId("summary-card-avg")).toContainText("20 response samples");
  await expect(page.getByTestId("summary-card-success")).toContainText("100.0%");
  await expect(page.getByText("Latency histogram", { exact: true })).toBeVisible();
  await expect(page.getByText("Throughput per second", { exact: true })).toBeVisible();
  await expect(page.getByRole("table", { name: /http status counts/i })).toContainText("200");

  const jsonDownloadPromise = page.waitForEvent("download");
  await page.getByTestId("export-json").click();
  const jsonDownload = await jsonDownloadPromise;
  expect(jsonDownload.suggestedFilename()).toMatch(/^gobench-[a-z0-9]+\.json$/);
  const jsonPath = await jsonDownload.path();
  const jsonContent = JSON.parse(await readFile(jsonPath, "utf8")) as {
    status: string;
    result: { counts: { requested: number; success: number; finished: number } };
  };
  expect(jsonContent.status).toBe("completed");
  expect(jsonContent.result.counts.requested).toBe(20);
  expect(jsonContent.result.counts.success).toBe(20);
  expect(jsonContent.result.counts.finished).toBe(20);

  const csvDownloadPromise = page.waitForEvent("download");
  await page.getByTestId("export-csv").click();
  const csvDownload = await csvDownloadPromise;
  expect(csvDownload.suggestedFilename()).toMatch(/^gobench-[a-z0-9]+\.csv$/);
  const csvPath = await csvDownload.path();
  const csvContent = await readFile(csvPath, "utf8");
  const lines = csvContent.trimEnd().split("\n");
  expect(lines).toHaveLength(2);
  expect(lines[0]).toContain("runId,status,reason,url,method");
  expect(lines[1]).toContain(",completed,");
  expect(lines[1]).toContain("http://127.0.0.1:8081/demo/ok");

  // Run again with identical parameters, then compare against the first run.
  await page.getByRole("button", { name: /run again/i }).click();
  await expect(page.getByRole("progressbar", { name: /benchmark progress/i })).toBeVisible();
  await expect(page.getByTestId("run-status")).toHaveText("Completed", { timeout: 20_000 });
  const baselineSelect = page.getByLabel(/baseline run/i);
  await expect(baselineSelect).toBeVisible();
  await expect
    .poll(async () => baselineSelect.locator("option").count())
    .toBeGreaterThan(1);
  await baselineSelect.selectOption({ index: 1 });
  await page.getByRole("button", { name: /^compare$/i }).click();
  const comparison = page.getByTestId("comparison-result");
  await expect(comparison).toBeVisible();
  await expect(comparison).toContainText("p95 latency");
  await expect(comparison).toContainText("Throughput");
  await expect(comparison).toContainText(/[+-]\d+\.\d+%/);
});

test("cancels a running benchmark and displays partial outcome", async ({ page }) => {
  await page.goto("/");
  await page.getByLabel(/endpoint url/i).fill("http://127.0.0.1:8081/demo/slow?ms=400");
  await page.getByLabel(/^requests$/i).fill("10");
  await page.getByLabel(/^concurrency$/i).fill("2");
  await page.getByLabel(/timeout \(seconds\)/i).fill("5");
  await page.getByText("Advanced options").click();
  await page.getByLabel(/max requests\/second/i).fill("5");
  await page.getByRole("checkbox", { name: /authorized/i }).check();
  await page.getByRole("button", { name: /run benchmark/i }).click();

  await expect(page.getByRole("button", { name: /^cancel$/i })).toBeVisible();
  await page.getByRole("button", { name: /^cancel$/i }).click();

  await expect(page.getByTestId("run-status")).toHaveText("Canceled", { timeout: 20_000 });
  await expect(page.getByTestId("canceled-banner")).toContainText(/showing partial results/i);
  await expect(page.getByTestId("canceled-banner")).toContainText(/never started/i);
});

test("supports keyboard navigation through the form", async ({ page }) => {
  await page.goto("/");

  await page.keyboard.press("Tab");
  await expect(page.getByRole("button", { name: /switch to (dark|light) theme/i })).toBeFocused();

  await page.keyboard.press("Tab");
  const urlInput = page.getByLabel(/endpoint url/i);
  await expect(urlInput).toBeFocused();
  await page.keyboard.type("http://127.0.0.1:8081/demo/ok");

  await page.keyboard.press("Enter");
  await expect(page.getByText(/confirm you are authorized/i)).toBeVisible();

  let focusedCheckbox = false;
  for (let i = 0; i < 20; i++) {
    await page.keyboard.press("Tab");
    const id = await page.evaluate(() => document.activeElement?.id ?? "");
    if (id === "authorized") {
      focusedCheckbox = true;
      break;
    }
  }
  expect(focusedCheckbox).toBe(true);
  await page.keyboard.press("Space");
  await expect(page.getByRole("checkbox", { name: /authorized/i })).toBeChecked();

  await page.getByLabel(/^requests$/i).fill("5");
  await page.getByLabel(/^concurrency$/i).fill("2");
  let focusedRunButton = false;
  for (let i = 0; i < 12; i++) {
    await page.keyboard.press("Tab");
    const text = await page.evaluate(() => document.activeElement?.textContent ?? "");
    if (/run benchmark/i.test(text)) {
      focusedRunButton = true;
      break;
    }
  }
  expect(focusedRunButton).toBe(true);
  await page.keyboard.press("Enter");

  await expect(page.getByTestId("run-status")).toHaveText("Completed", { timeout: 20_000 });
  await expect(page.getByTestId("summary-card-success")).toContainText("100.0%");
});
