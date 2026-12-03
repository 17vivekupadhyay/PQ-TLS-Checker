import type { CheckResult, Verdict } from "./api";

interface VerdictMeta {
  label: string;
  badge: string; // badge colour classes
  accent: string; // card border
  icon: (cls: string) => React.ReactNode;
  sentence: (r: CheckResult) => string;
}

const svg = (cls: string, d: React.ReactNode) => (
  <svg viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" className={cls} aria-hidden="true">
    {d}
  </svg>
);

export const VERDICTS: Record<Verdict, VerdictMeta> = {
  pq_ready: {
    label: "PQ-ready",
    badge: "bg-emerald-100 text-emerald-900 ring-emerald-300 dark:bg-emerald-950 dark:text-emerald-200 dark:ring-emerald-800",
    accent: "border-t-emerald-600",
    icon: (c) => svg(c, <path d="M5 10.5l3.2 3.2L15 6.5" />),
    sentence: (r) =>
      `${r.host} negotiated hybrid post-quantum key exchange (X25519MLKEM768) when offered it alongside classical options, the way a current browser would.`,
  },
  supported_not_preferred: {
    label: "Supported, not preferred",
    badge: "bg-amber-100 text-amber-900 ring-amber-300 dark:bg-amber-950 dark:text-amber-200 dark:ring-amber-800",
    accent: "border-t-amber-500",
    icon: (c) => svg(c, <><circle cx="10" cy="10" r="6.5" /><path d="M10 3.5v13" /><path d="M10 3.5a6.5 6.5 0 0 1 0 13z" fill="currentColor" /></>),
    sentence: (r) =>
      `${r.host} accepts X25519MLKEM768, but chose classical key exchange (${r.negotiated?.group ?? "a classical group"}) when a browser-like client also offered classical options.`,
  },
  classical_only: {
    label: "Classical only",
    badge: "bg-stone-200 text-stone-800 ring-stone-300 dark:bg-stone-800 dark:text-stone-200 dark:ring-stone-700",
    accent: "border-t-stone-400",
    icon: (c) => svg(c, <path d="M5 10h10" />),
    sentence: (r) =>
      `${r.host} uses TLS 1.3 with classical key exchange (${r.negotiated?.group ?? "a classical group"}) and did not accept X25519MLKEM768.`,
  },
  no_tls13: {
    label: "No TLS 1.3",
    badge: "bg-rose-100 text-rose-900 ring-rose-300 dark:bg-rose-950 dark:text-rose-200 dark:ring-rose-800",
    accent: "border-t-rose-600",
    icon: (c) => svg(c, <path d="M6 6l8 8M14 6l-8 8" />),
    sentence: (r) =>
      `${r.host} negotiated ${r.negotiated?.tlsVersion ?? "an older TLS version"}. The hybrid post-quantum groups are only defined for TLS 1.3, so this site can't use them yet.`,
  },
  breaks_on_pq_hello: {
    label: "Breaks on PQ ClientHello",
    badge: "bg-rose-100 text-rose-900 ring-rose-300 dark:bg-rose-950 dark:text-rose-200 dark:ring-rose-800",
    accent: "border-t-rose-600",
    icon: (c) => svg(c, <><path d="M10 3l7.5 13h-15z" /><path d="M10 8.5v3.5M10 14.5v.01" /></>),
    sentence: (r) =>
      `${r.host} failed when offered the larger post-quantum ClientHello but worked with a classical one. The server, or a middlebox in front of it, likely can't handle the bigger message. Browsers that send ML-KEM key shares may see failures or retries here.`,
  },
  unreachable: {
    label: "Unreachable",
    badge: "bg-white text-stone-700 ring-stone-300 dark:bg-stone-900 dark:text-stone-300 dark:ring-stone-700",
    accent: "border-t-stone-300 dark:border-t-stone-700",
    icon: (c) => svg(c, <><circle cx="10" cy="10" r="6.5" /><path d="M8 8a2 2 0 1 1 2.5 1.9c-.3.1-.5.4-.5.7v.6M10 13.5v.01" /></>),
    sentence: (r) => `Couldn't complete a TLS handshake with ${r.host}. ${r.failure?.message ?? ""}`.trim(),
  },
};

export function VerdictBadge({ verdict, size = "md" }: { verdict: Verdict; size?: "sm" | "md" | "lg" }) {
  const m = VERDICTS[verdict];
  const sizes = {
    sm: "text-xs px-2 py-0.5 gap-1",
    md: "text-sm px-2.5 py-1 gap-1.5",
    lg: "text-base px-3.5 py-1.5 gap-2",
  }[size];
  const icon = size === "lg" ? "size-5" : size === "md" ? "size-4" : "size-3.5";
  return (
    <span className={`inline-flex items-center whitespace-nowrap rounded-full font-semibold ring-1 ring-inset ${m.badge} ${sizes}`}>
      {m.icon(icon)}
      {m.label}
    </span>
  );
}
