import { useEffect, useMemo, useState } from "react";
import { ApiError, fetchReport, type Report as ReportData, type Verdict } from "../api";
import { CONTACT_URL } from "../config";
import { Link } from "../router";
import { VERDICTS, VerdictBadge } from "../verdicts";

const SECTOR_NOUN: Record<string, string> = {
  Banks: "banks",
  Telecom: "telecoms",
  Government: "government sites",
  Universities: "universities",
  Retail: "retailers",
};

// Order used when sorting by verdict: most adopted first.
const VERDICT_ORDER: Verdict[] = ["pq_ready", "supported_not_preferred", "classical_only", "no_tls13", "breaks_on_pq_hello", "unreachable"];

type SortKey = "name" | "sector" | "verdict" | "group" | "tls";

export function Report() {
  const [data, setData] = useState<ReportData | null>(null);
  const [error, setError] = useState<ApiError | null>(null);
  const [sort, setSort] = useState<{ key: SortKey; asc: boolean }>({ key: "sector", asc: true });

  useEffect(() => {
    document.title = "Canadian report · PQ TLS Checker";
    const ctl = new AbortController();
    fetchReport(ctl.signal)
      .then(setData)
      .catch((e) => e.name !== "AbortError" && setError(e));
    return () => ctl.abort();
  }, []);

  const sectors = useMemo(() => {
    if (!data) return [];
    const m = new Map<string, { total: number; ready: number; supported: number }>();
    for (const s of data.sites) {
      const e = m.get(s.sector) ?? { total: 0, ready: 0, supported: 0 };
      if (s.result.verdict === "unreachable") {
        m.set(s.sector, e);
        continue; // can't say either way
      }
      e.total++;
      if (s.result.verdict === "pq_ready") e.ready++;
      if (s.result.verdict === "supported_not_preferred") e.supported++;
      m.set(s.sector, e);
    }
    return [...m.entries()].map(([sector, v]) => ({ sector, ...v, pct: v.total ? Math.round((100 * v.ready) / v.total) : 0 }));
  }, [data]);

  const rows = useMemo(() => {
    if (!data) return [];
    const val = (s: ReportData["sites"][number]): string | number => {
      switch (sort.key) {
        case "name":
          return s.name.toLowerCase();
        case "sector":
          return `${s.sector} ${s.name.toLowerCase()}`;
        case "verdict":
          return VERDICT_ORDER.indexOf(s.result.verdict);
        case "group":
          return s.result.negotiated?.group ?? "~";
        case "tls":
          return s.result.negotiated?.tlsVersion ?? "~";
      }
    };
    return [...data.sites].sort((a, b) => {
      const x = val(a), y = val(b);
      const c = x < y ? -1 : x > y ? 1 : a.name.localeCompare(b.name);
      return sort.asc ? c : -c;
    });
  }, [data, sort]);

  if (error) {
    return (
      <div className="mx-auto max-w-2xl rounded-xl border border-stone-300 bg-white p-6 dark:border-stone-700 dark:bg-stone-900">
        <h1 className="font-semibold">No report yet</h1>
        <p className="mt-1 text-stone-600 dark:text-stone-400">{error.message}</p>
      </div>
    );
  }
  if (!data) {
    return <p className="text-center text-stone-500" role="status">Loading report…</p>;
  }

  const total = sectors.reduce((a, s) => a + s.total, 0);
  const ready = sectors.reduce((a, s) => a + s.ready, 0);
  const scanDate = new Date(data.scanDate).toLocaleDateString(undefined, { year: "numeric", month: "long", day: "numeric" });

  const header = (key: SortKey, label: string) => (
    <th scope="col" aria-sort={sort.key === key ? (sort.asc ? "ascending" : "descending") : "none"} className="px-3 py-2 text-left font-medium">
      <button
        type="button"
        className="inline-flex items-center gap-1 hover:text-stone-900 dark:hover:text-stone-100"
        onClick={() => setSort((s) => ({ key, asc: s.key === key ? !s.asc : true }))}
      >
        {label}
        <span aria-hidden="true" className="text-xs">{sort.key === key ? (sort.asc ? "▲" : "▼") : "↕"}</span>
      </button>
    </th>
  );

  return (
    <div>
      <p className="text-sm font-medium tracking-wide text-emerald-800 uppercase dark:text-emerald-400">Scanned {scanDate}</p>
      <h1 className="mt-2 text-3xl font-bold tracking-tight sm:text-4xl">Post-quantum key exchange on major Canadian sites</h1>
      <p className="mt-3 max-w-2xl text-lg text-stone-600 dark:text-stone-400">
        {ready} of {total} sites negotiate hybrid post-quantum key exchange when a browser offers it.
      </p>

      <section aria-label="Adoption by sector" className="mt-8 grid gap-4 sm:grid-cols-2 lg:grid-cols-5">
        {sectors.map((s) => (
          <div key={s.sector} className="rounded-xl border border-stone-200 bg-white p-4 dark:border-stone-800 dark:bg-stone-900">
            <h2 className="text-sm text-stone-500">{s.sector}</h2>
            <p className="mt-1 text-3xl font-semibold tabular-nums">{s.pct}%</p>
            <div className="mt-2 h-1.5 overflow-hidden rounded-full bg-stone-200 dark:bg-stone-800" role="presentation">
              <div className="h-full rounded-full bg-emerald-600" style={{ width: `${s.pct}%` }} />
            </div>
            <p className="mt-2 text-sm text-stone-600 dark:text-stone-400">
              {s.ready} of {s.total} {SECTOR_NOUN[s.sector] ?? `${s.sector.toLowerCase()} sites`} support it
              {s.supported > 0 && `; ${s.supported} more accept it but prefer classical`}
            </p>
          </div>
        ))}
      </section>

      <div className="mt-10 overflow-x-auto rounded-xl border border-stone-200 bg-white dark:border-stone-800 dark:bg-stone-900">
        <table className="w-full text-sm">
          <caption className="sr-only">All sites, sortable</caption>
          <thead className="border-b border-stone-200 text-stone-600 dark:border-stone-800 dark:text-stone-400">
            <tr>
              {header("name", "Site")}
              {header("sector", "Sector")}
              {header("verdict", "Result")}
              {header("group", "Key exchange")}
              {header("tls", "TLS")}
            </tr>
          </thead>
          <tbody className="divide-y divide-stone-100 dark:divide-stone-800">
            {rows.map((s) => (
              <tr key={s.domain}>
                <td className="px-3 py-2">
                  <Link to={`/check/${s.domain}`} className="font-medium hover:underline">
                    {s.name}
                  </Link>
                  <div className="font-mono text-xs text-stone-500">{s.domain}</div>
                </td>
                <td className="px-3 py-2 text-stone-600 dark:text-stone-400">{s.sector}</td>
                <td className="px-3 py-2">
                  <VerdictBadge verdict={s.result.verdict} size="sm" />
                </td>
                <td className="px-3 py-2 font-mono text-xs">{s.result.negotiated?.group || "–"}</td>
                <td className="px-3 py-2 font-mono text-xs whitespace-nowrap">{s.result.negotiated?.tlsVersion ?? "–"}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <div className="mt-6 max-w-3xl space-y-2 text-sm text-stone-600 dark:text-stone-400">
        <p>
          <strong className="font-medium text-stone-800 dark:text-stone-200">Method.</strong> {data.method} Sector percentages count{" "}
          {VERDICTS.pq_ready.label} sites only; unreachable sites are left out. Built with {data.goVersion}.
        </p>
        <p>
          Classical key exchange is today's norm; it is not a vulnerability on its own. Results can vary between CDN edges.{" "}
          {CONTACT_URL ? (
            <>
              Run a site listed here and see something wrong?{" "}
              <a href={CONTACT_URL} className="underline">
                Let us know
              </a>{" "}
              and we'll rescan.
            </>
          ) : (
            "Site owners who spot an error can ask for a rescan."
          )}
        </p>
      </div>
    </div>
  );
}
