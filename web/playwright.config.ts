import path from "node:path";
import { defineConfig, devices } from "@playwright/test";

const repoRoot = path.resolve(process.cwd(), "..");

export default defineConfig({
  testDir: "./tests/e2e",
  timeout: 60_000,
  expect: { timeout: 15_000 },
  fullyParallel: false,
  workers: 1,
  reporter: [["list"]],
  use: {
    baseURL: "http://127.0.0.1:3100",
    trace: "retain-on-failure",
  },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
  webServer: [
    {
      command: "go run ./cmd/gobench-fixture",
      cwd: repoRoot,
      url: "http://127.0.0.1:8081/healthz",
      timeout: 120_000,
      reuseExistingServer: false,
    },
    {
      command: "go run ./cmd/gobench-api",
      cwd: repoRoot,
      url: "http://127.0.0.1:8080/healthz",
      timeout: 120_000,
      reuseExistingServer: false,
      env: {
        API_ADDR: "127.0.0.1:8080",
        GOBENCH_ALLOW_LOCAL: "true",
        GOBENCH_LOCAL_ORIGINS: "http://localhost:8081,http://127.0.0.1:8081",
        GOBENCH_ALLOWED_ORIGINS:
          "http://127.0.0.1:3100,http://localhost:3100,http://localhost:3000,http://127.0.0.1:3000,http://localhost:8080,http://127.0.0.1:8080",
        GOBENCH_ALLOWED_HOSTS: "localhost,127.0.0.1,::1",
        GOBENCH_DB_PATH: ":memory:",
      },
    },
    {
      command: "npm run dev -- --hostname 127.0.0.1 --port 3100",
      cwd: process.cwd(),
      url: "http://127.0.0.1:3100",
      timeout: 120_000,
      reuseExistingServer: false,
      env: {
        GOBENCH_API_URL: "http://127.0.0.1:8080",
        GOBENCH_DEMO_URL: "http://127.0.0.1:8081/demo/ok",
      },
    },
  ],
});
