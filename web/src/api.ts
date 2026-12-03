export type Verdict =
  | "pq_ready"
  | "supported_not_preferred"
  | "classical_only"
  | "no_tls13"
  | "breaks_on_pq_hello"
  | "unreachable";

export interface ProbeStatus {
  ok: boolean;
  skipped?: boolean;
  reason?: string;
}

export interface CheckResult {
  host: string;
  checkedAt: string;
  cached: boolean;
  verdict: Verdict;
  negotiated?: {
    probe: "browser" | "classical_fallback";
    tlsVersion: string;
    group: string;
    groupId: number;
    cipherSuite: string;
    handshakeMs: number;
  };
  pqOnlyProbe?: ProbeStatus;
  classicalFallbackProbe?: ProbeStatus;
  certificate?: {
    valid: boolean;
    validationError?: string;
    keyType: string;
    keyDetail?: string;
    signatureAlgorithm: string;
    subject?: string;
    issuer: string;
    notAfter: string;
  };
  failure?: { stage: "connect" | "handshake"; reason: string; message: string };
}

export interface Report {
  scanDate: string;
  goVersion: string;
  method: string;
  sites: { domain: string; name: string; sector: string; result: CheckResult }[];
}

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
  ) {
    super(message);
  }
}

async function getJSON<T>(url: string, signal?: AbortSignal): Promise<T> {
  let res: Response;
  try {
    res = await fetch(url, { signal, headers: { Accept: "application/json" } });
  } catch (e) {
    if ((e as Error).name === "AbortError") throw e;
    throw new ApiError(0, "network", "Couldn't reach the checker. Check your connection and try again.");
  }
  const body = await res.json().catch(() => null);
  if (!res.ok) {
    const err = body?.error;
    // A host's own rate limiter (e.g. Netlify's) answers 429 without our JSON body.
    if (res.status === 429 && !err) {
      throw new ApiError(429, "rate_limited", "Too many checks from your network. Try again in a minute.");
    }
    throw new ApiError(res.status, err?.code ?? "error", err?.message ?? `Request failed (${res.status}).`);
  }
  return body as T;
}

export const fetchCheck = (host: string, signal?: AbortSignal) =>
  getJSON<CheckResult>(`/api/check?host=${encodeURIComponent(host)}`, signal);

export const fetchReport = (signal?: AbortSignal) => getJSON<Report>("/api/report", signal);
