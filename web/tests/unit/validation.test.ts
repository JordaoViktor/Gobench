import { describe, expect, it } from "vitest";
import { DEFAULT_FORM, validateForm, type FormState } from "@/lib/validation";

function validForm(overrides: Partial<FormState> = {}): FormState {
  return {
    ...DEFAULT_FORM,
    url: "http://localhost:8081/demo/ok",
    authorized: true,
    ...overrides,
  };
}

describe("validateForm", () => {
  it("accepts defaults with a valid authorized URL", () => {
    const result = validateForm(validForm());
    expect(result.errors).toEqual({});
    expect(result.config).toEqual({
      url: "http://localhost:8081/demo/ok",
      method: "GET",
      requests: 100,
      concurrency: 10,
      timeoutMs: 5000,
      maxRps: 20,
      authorized: true,
    });
  });

  it.each([
    ["missing url", { url: "" }, "url"],
    ["ftp scheme", { url: "ftp://example.com" }, "url"],
    ["credentials", { url: "http://user:pass@example.com" }, "url"],
    ["fragment", { url: "http://example.com/#frag" }, "url"],
    ["malformed", { url: "not a url" }, "url"],
    ["requests 0", { requests: "0" }, "requests"],
    ["requests 1001", { requests: "1001" }, "requests"],
    ["requests decimal", { requests: "1.5" }, "requests"],
    ["concurrency 0", { concurrency: "0" }, "concurrency"],
    ["concurrency 21", { concurrency: "21" }, "concurrency"],
    ["concurrency over requests", { requests: "2", concurrency: "3" }, "concurrency"],
    ["timeout low", { timeoutSeconds: "0.5" }, "timeoutSeconds"],
    ["timeout high", { timeoutSeconds: "16" }, "timeoutSeconds"],
    ["max rps low", { maxRps: "0" }, "maxRps"],
    ["max rps high", { maxRps: "51" }, "maxRps"],
  ])("rejects %s", (_name, overrides, field) => {
    const result = validateForm(validForm(overrides as Partial<FormState>));
    expect(result.config).toBeNull();
    expect(result.errors[field as keyof FormState]).toBeTruthy();
  });

  it("requires authorization confirmation", () => {
    const result = validateForm(validForm({ authorized: false }));
    expect(result.config).toBeNull();
    expect(result.errors.authorized).toContain("authorized");
  });

  it("converts timeout seconds to milliseconds", () => {
    const result = validateForm(validForm({ timeoutSeconds: "2.5" }));
    expect(result.errors).toEqual({});
    expect(result.config?.timeoutMs).toBe(2500);
  });
});
