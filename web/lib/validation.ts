import type { BenchmarkConfig } from "./types";

export interface FormState {
  url: string;
  requests: string;
  concurrency: string;
  timeoutSeconds: string;
  maxRps: string;
  authorized: boolean;
}

export const DEFAULT_FORM: FormState = {
  url: "",
  requests: "100",
  concurrency: "10",
  timeoutSeconds: "5",
  maxRps: "20",
  authorized: false,
};

export type FormErrors = Partial<Record<keyof FormState, string>>;

export interface ValidationResult {
  config: BenchmarkConfig | null;
  errors: FormErrors;
}

function parseInteger(raw: string): number | null {
  const trimmed = raw.trim();
  if (!/^-?\d+$/.test(trimmed)) return null;
  const value = Number(trimmed);
  return Number.isSafeInteger(value) ? value : null;
}

export function validateForm(form: FormState): ValidationResult {
  const errors: FormErrors = {};

  const urlRaw = form.url.trim();
  if (!urlRaw) {
    errors.url = "Endpoint URL is required.";
  } else {
    try {
      const parsed = new URL(urlRaw);
      if (parsed.protocol !== "http:" && parsed.protocol !== "https:") {
        errors.url = "URL must use http or https.";
      } else if (!parsed.hostname) {
        errors.url = "URL must include a host.";
      } else if (parsed.username || parsed.password) {
        errors.url = "URL must not include credentials.";
      } else if (urlRaw.includes("#")) {
        errors.url = "URL must not include a fragment.";
      } else if (urlRaw.length > 2048) {
        errors.url = "URL must be at most 2048 characters.";
      }
    } catch {
      errors.url = "Enter a valid http(s) URL.";
    }
  }

  const requests = parseInteger(form.requests);
  if (requests === null || requests < 1 || requests > 1000) {
    errors.requests = "Requests must be a whole number between 1 and 1,000.";
  }

  const concurrency = parseInteger(form.concurrency);
  if (concurrency === null || concurrency < 1 || concurrency > 20) {
    errors.concurrency = "Concurrency must be a whole number between 1 and 20.";
  } else if (requests !== null && requests >= 1 && concurrency > requests) {
    errors.concurrency = "Concurrency must not exceed the request count.";
  }

  const timeoutRaw = form.timeoutSeconds.trim();
  const timeoutSeconds = timeoutRaw === "" ? NaN : Number(timeoutRaw);
  const timeoutMs = Math.round(timeoutSeconds * 1000);
  if (
    !Number.isFinite(timeoutSeconds) ||
    timeoutSeconds < 1 ||
    timeoutSeconds > 15 ||
    timeoutMs < 1000 ||
    timeoutMs > 15000
  ) {
    errors.timeoutSeconds = "Timeout must be between 1 and 15 seconds.";
  }

  const maxRps = parseInteger(form.maxRps);
  if (maxRps === null || maxRps < 1 || maxRps > 50) {
    errors.maxRps = "Max requests/second must be a whole number between 1 and 50.";
  }

  if (!form.authorized) {
    errors.authorized = "Confirm you are authorized to test this endpoint.";
  }

  if (Object.keys(errors).length > 0) {
    return { config: null, errors };
  }

  return {
    errors,
    config: {
      url: urlRaw,
      method: "GET",
      requests: requests as number,
      concurrency: concurrency as number,
      timeoutMs,
      maxRps: maxRps as number,
      authorized: true,
    },
  };
}
