import { useEffect, type ReactNode } from "react";
import { SOURCE_URL } from "../config";
import { VERDICTS, VerdictBadge } from "../verdicts";
import type { Verdict } from "../api";

const VERDICT_RULES: [Verdict, string][] = [
  ["pq_ready", "Offered X25519MLKEM768 alongside classical groups, the server chose X25519MLKEM768."],
  ["supported_not_preferred", "A PQ-only handshake succeeds, but the server picks a classical group when given the choice."],
  ["classical_only", "TLS 1.3 works, but the PQ-only handshake fails."],
  ["no_tls13", "The server negotiates TLS 1.2. The hybrid groups only exist in TLS 1.3."],
  ["breaks_on_pq_hello", "The browser-like handshake fails but a classical-only one works: the larger ClientHello is likely being dropped."],
  ["unreachable", "DNS failure, timeout, refused connection, or an address the checker won't connect to."],
];

const EXAMPLE = `{
  "host": "example.com",
  "checkedAt": "2026-12-05T15:04:05Z",
  "cached": false,
  "verdict": "pq_ready",
  "negotiated": {
    "probe": "browser",
    "tlsVersion": "TLS 1.3",
    "group": "X25519MLKEM768",
    "groupId": 4588,
    "cipherSuite": "TLS_AES_128_GCM_SHA256",
    "handshakeMs": 142
  },
  "pqOnlyProbe": { "ok": true, "skipped": true },
  "certificate": {
    "valid": true,
    "keyType": "ECDSA",
    "keyDetail": "P-256",
    "signatureAlgorithm": "ECDSA-SHA256",
    "subject": "example.com",
    "issuer": "Example CA",
    "notAfter": "2027-02-01T00:00:00Z"
  }
}`;

function H2({ children }: { children: ReactNode }) {
  return <h2 className="mt-12 mb-3 text-xl font-semibold tracking-tight">{children}</h2>;
}

function Code({ children }: { children: ReactNode }) {
  return <code className="rounded bg-stone-200/70 px-1 py-0.5 font-mono text-[0.9em] dark:bg-stone-800">{children}</code>;
}

export function About() {
  useEffect(() => {
    document.title = "About · PQ TLS Checker";
  }, []);
  return (
    <article className="mx-auto max-w-3xl leading-relaxed text-stone-700 dark:text-stone-300">
      <h1 className="text-3xl font-bold tracking-tight text-stone-900 dark:text-stone-100">About this checker</h1>

      <H2>What it measures</H2>
      <p>
        When your browser opens an HTTPS connection, the first thing it does is agree on a shared secret with the server: the{" "}
        <em>key exchange</em>. Current browsers offer <Code>X25519MLKEM768</Code>, a hybrid that combines classical X25519 with
        ML-KEM-768, the post-quantum key encapsulation mechanism standardized by NIST in FIPS 203. Its TLS codepoint is 4588
        (0x11EC), and it is specified in{" "}
        <a className="underline" href="https://www.rfc-editor.org/rfc/rfc10024">
          RFC 10024
        </a>
        .
      </p>
      <p className="mt-3">
        The checker makes up to three TLS handshakes to port 443 and stops after each one. It never sends an HTTP request.
      </p>
      <ol className="mt-3 list-decimal space-y-1 pl-6">
        <li>
          <strong>Browser-like:</strong> TLS 1.2–1.3, offering X25519MLKEM768, X25519 and P-256. Records what the server actually picks.
        </li>
        <li>
          <strong>PQ-only:</strong> TLS 1.3, offering only X25519MLKEM768. Proves support even when the server prefers something else.
        </li>
        <li>
          <strong>Classical fallback:</strong> only if the first handshake fails. TLS 1.3 with X25519 and P-256.
        </li>
      </ol>

      <H2>Verdicts</H2>
      <dl className="space-y-3">
        {VERDICT_RULES.map(([v, rule]) => (
          <div key={v} className="grid gap-1 sm:grid-cols-[15rem_1fr] sm:gap-4">
            <dt>
              <VerdictBadge verdict={v} size="sm" />
            </dt>
            <dd className="text-sm">{rule}</dd>
          </div>
        ))}
      </dl>

      <H2>What it doesn't measure</H2>
      <p>
        Authentication. The server proves who it is with a certificate, and those are still RSA or ECDSA almost everywhere. Even a{" "}
        {VERDICTS.pq_ready.label} site is not fully post-quantum: its traffic is protected against future decryption, but its
        identity is still vouched for with classical signatures. The checker also doesn't scan for vulnerabilities or audit
        compliance. The certificate chain is checked and shown, but separately from the verdict.
      </p>

      <H2>Why it matters now</H2>
      <p>
        An attacker can record encrypted traffic today and keep it until a large enough quantum computer can break the classical
        key exchange: "harvest now, decrypt later." Hybrid key exchange closes that window for new connections, because breaking it
        requires breaking both X25519 and ML-KEM.
      </p>

      <H2>API</H2>
      <p>
        The frontend uses the same public JSON API. Results are cached for an hour per domain, and each network is limited to 10
        checks a minute.
      </p>
      <div className="mt-4 space-y-4 text-sm">
        <div>
          <p className="font-mono font-semibold">GET /api/check?host=example.com</p>
          <p className="mt-1">
            One check result. An unreachable site is a normal <Code>200</Code> with verdict <Code>unreachable</Code>. Errors:{" "}
            <Code>400 invalid_host</Code>, <Code>403 blocked_address</Code>, <Code>429 rate_limited</Code>.
          </p>
        </div>
        <pre className="overflow-x-auto rounded-lg bg-stone-900 p-4 font-mono text-xs text-stone-100">{EXAMPLE}</pre>
        <p>
          <Code>verdict</Code> is one of {Object.keys(VERDICTS).map((v, i) => (<span key={v}>{i > 0 && ", "}<Code>{v}</Code></span>))}.
          Errors look like <Code>{`{"error": {"code": "invalid_host", "message": "…"}}`}</Code>.
        </p>
        <div>
          <p className="font-mono font-semibold">GET /api/report</p>
          <p className="mt-1">
            The latest Canadian scan: scan date, Go version, method note, and one check result per site. <Code>503</Code> if no
            report exists yet.
          </p>
        </div>
        <div>
          <p className="font-mono font-semibold">GET /healthz</p>
          <p className="mt-1">
            Returns <Code>ok</Code>.
          </p>
        </div>
      </div>

      {SOURCE_URL && (
        <>
          <H2>Source</H2>
          <p>
            The code, including the probe and its tests, is on{" "}
            <a className="underline" href={SOURCE_URL}>
              GitHub
            </a>
            .
          </p>
        </>
      )}
    </article>
  );
}
