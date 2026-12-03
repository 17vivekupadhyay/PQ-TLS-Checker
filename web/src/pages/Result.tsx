import { useEffect, useState, type ReactNode } from "react";
import { ApiError, fetchCheck, type CheckResult } from "../api";
import { HostForm } from "../components/HostForm";
import { normalizeHost } from "../host";
import { navigate } from "../router";
import { VERDICTS, VerdictBadge } from "../verdicts";

type State =
  | { kind: "loading" }
  | { kind: "done"; result: CheckResult }
  | { kind: "error"; error: ApiError };

export function Result({ rawHost }: { rawHost: string }) {
  const norm = normalizeHost(decodeURIComponent(rawHost));
  const host = "host" in norm ? norm.host : null;

  // Canonicalize the URL so shared links look the same (e.g. pasted with https://).
  useEffect(() => {
    if (host && host !== rawHost) navigate(`/check/${host}`, { replace: true });
  }, [host, rawHost]);

  const [state, setState] = useState<State>({ kind: "loading" });
  useEffect(() => {
    if (!host) return;
    document.title = `${host} · PQ TLS Checker`;
    const ctl = new AbortController();
    setState({ kind: "loading" });
    fetchCheck(host, ctl.signal)
      .then((result) => setState({ kind: "done", result }))
      .catch((e) => {
        if (e.name !== "AbortError") setState({ kind: "error", error: e });
      });
    return () => ctl.abort();
  }, [host]);

  return (
    <div className="mx-auto max-w-3xl">
      <div className="mb-8">
        <HostForm key={host ?? rawHost} initial={host ?? decodeURIComponent(rawHost)} compact />
      </div>
      {!host ? (
        <Notice title="That isn't a domain name">{"error" in norm ? norm.error : ""}</Notice>
      ) : state.kind === "loading" ? (
        <Loading host={host} />
      ) : state.kind === "error" ? (
        <ErrorNotice error={state.error} />
      ) : (
        <ResultCard r={state.result} />
      )}
    </div>
  );
}

function Loading({ host }: { host: string }) {
  const [step, setStep] = useState(0);
  useEffect(() => {
    const t = setTimeout(() => setStep(1), 700);
    return () => clearTimeout(t);
  }, []);
  return (
    <div role="status" aria-live="polite" className="flex flex-col items-center gap-4 rounded-xl border border-stone-200 bg-white py-16 dark:border-stone-800 dark:bg-stone-900">
      <svg className="size-8 animate-spin text-emerald-700" viewBox="0 0 24 24" fill="none" aria-hidden="true">
        <circle cx="12" cy="12" r="10" stroke="currentColor" strokeOpacity="0.2" strokeWidth="3" />
        <path d="M22 12a10 10 0 0 0-10-10" stroke="currentColor" strokeWidth="3" strokeLinecap="round" />
      </svg>
      <p className="text-stone-600 dark:text-stone-400">
        {step === 0 ? "Connecting to" : "Negotiating TLS with"} <span className="font-mono text-stone-900 dark:text-stone-100">{host}</span>…
      </p>
    </div>
  );
}

function Notice({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div role="alert" className="rounded-xl border border-stone-300 bg-white p-6 dark:border-stone-700 dark:bg-stone-900">
      <h2 className="font-semibold">{title}</h2>
      <p className="mt-1 text-stone-600 dark:text-stone-400">{children}</p>
    </div>
  );
}

function ErrorNotice({ error }: { error: ApiError }) {
  const titles: Record<string, string> = {
    rate_limited: "Slow down a little",
    invalid_host: "That isn't a domain name",
    blocked_address: "Can't check that one",
    busy: "The checker is busy",
  };
  return <Notice title={titles[error.code] ?? "Something went wrong"}>{error.message}</Notice>;
}

function ageMinutes(iso: string): number {
  return Math.round((Date.now() - new Date(iso).getTime()) / 60000);
}

function ago(iso: string): string {
  const mins = ageMinutes(iso);
  if (mins < 1) return "just now";
  if (mins === 1) return "1 min ago";
  if (mins < 60) return `${mins} min ago`;
  return `${Math.round(mins / 60)} h ago`;
}

function fmtDate(iso: string) {
  return new Date(iso).toLocaleDateString(undefined, { year: "numeric", month: "short", day: "numeric" });
}

function ResultCard({ r }: { r: CheckResult }) {
  const meta = VERDICTS[r.verdict];
  const [copied, setCopied] = useState(false);
  const n = r.negotiated;
  const c = r.certificate;

  async function copy() {
    try {
      await navigator.clipboard.writeText(window.location.href);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      /* clipboard unavailable; the URL bar still works */
    }
  }

  const rows: [string, ReactNode][] = [];
  if (n) {
    rows.push(["TLS version", n.tlsVersion]);
    rows.push([
      "Key exchange group",
      n.group ? (
        <>
          {n.group} <span className="text-stone-500">(0x{n.groupId.toString(16).toUpperCase().padStart(4, "0")})</span>
        </>
      ) : (
        "n/a (RSA key transport)"
      ),
    ]);
    rows.push(["Cipher suite", n.cipherSuite]);
  }
  if (r.pqOnlyProbe && r.verdict !== "no_tls13") {
    rows.push([
      "PQ-only handshake",
      r.pqOnlyProbe.skipped ? (r.pqOnlyProbe.ok ? "Accepted (implied by the browser-like handshake)" : "Not tried") : r.pqOnlyProbe.ok ? "Accepted" : "Rejected",
    ]);
  }
  if (c) {
    rows.push(["Certificate key", [c.keyType, c.keyDetail].filter(Boolean).join(" ")]);
    rows.push(["Certificate signature", c.signatureAlgorithm]);
    rows.push(["Issuer", c.issuer]);
    rows.push(["Expires", fmtDate(c.notAfter)]);
    rows.push([
      "Certificate chain",
      c.valid ? (
        "Valid"
      ) : (
        <>
          Not valid <span className="block text-xs break-words text-stone-500">{c.validationError}</span>
        </>
      ),
    ]);
  }
  if (n) rows.push(["Handshake time", `${n.handshakeMs} ms`]);
  if (r.failure) rows.push(["Failure", `${r.failure.reason.replace(/_/g, " ")} during ${r.failure.stage}`]);

  return (
    <article className={`rounded-xl border border-t-4 border-stone-200 bg-white shadow-sm dark:border-stone-800 dark:bg-stone-900 ${meta.accent}`}>
      <div className="p-6 sm:p-8">
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div className="min-w-0">
            <h1 className="font-mono text-2xl font-semibold break-all sm:text-3xl">{r.host}</h1>
            <p className="mt-1 text-sm text-stone-500">
              {/* On Netlify the CDN serves cached results with cached=false, so go by age too. */}
              Checked {ago(r.checkedAt)}
              {(r.cached || ageMinutes(r.checkedAt) >= 1) && " (cached for up to an hour)"}
            </p>
          </div>
          <VerdictBadge verdict={r.verdict} size="lg" />
        </div>
        <p className="mt-6 text-lg text-pretty">{meta.sentence(r)}</p>
        {n?.probe === "classical_fallback" && (
          <p className="mt-2 text-sm text-stone-500">Details below come from the classical fallback handshake.</p>
        )}
      </div>

      {rows.length > 0 && (
        <dl className="divide-y divide-stone-100 border-t border-stone-200 dark:divide-stone-800 dark:border-stone-800">
          {rows.map(([k, v]) => (
            <div key={k} className="grid grid-cols-1 gap-1 px-6 py-3 sm:grid-cols-[13rem_1fr] sm:px-8">
              <dt className="text-sm text-stone-500">{k}</dt>
              <dd className="font-mono text-sm break-words">{v}</dd>
            </div>
          ))}
        </dl>
      )}

      <div className="flex flex-wrap items-center justify-between gap-4 border-t border-stone-200 bg-stone-50 px-6 py-4 text-sm sm:px-8 dark:border-stone-800 dark:bg-stone-900/60">
        <p className="max-w-xl text-stone-600 dark:text-stone-400">
          This measures key exchange only.
          {c ? ` The certificate still uses ${c.keyType}, so authentication is classical,` : " Authentication is classical"} as it is on almost every site today.
        </p>
        <button
          type="button"
          onClick={copy}
          className="rounded-md border border-stone-300 bg-white px-3 py-1.5 font-medium hover:bg-stone-100 dark:border-stone-700 dark:bg-stone-800 dark:hover:bg-stone-700"
        >
          <span aria-live="polite">{copied ? "Link copied" : "Copy link"}</span>
        </button>
      </div>
    </article>
  );
}
