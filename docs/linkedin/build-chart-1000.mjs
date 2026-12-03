// Builds chart-1000.html (static SVG, no scripts) from data/canada-1000-report.json
// and data/canada-1000-categories.csv (made by categorize.py).
// Laid out at 600×600 CSS px; render at 2× for a crisp 1200×1200 PNG:
//   node docs/linkedin/build-chart-1000.mjs
//   "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" --headless --hide-scrollbars \
//     --force-device-scale-factor=2 --window-size=600,600 \
//     --screenshot="$PWD/docs/linkedin/pq-tls-canada-1000.png" "file://$PWD/docs/linkedin/chart-1000.html"
import { readFileSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const root = join(here, "../..");
const report = JSON.parse(readFileSync(join(root, "data/canada-1000-report.json"), "utf8"));
const category = new Map(
  readFileSync(join(root, "data/canada-1000-categories.csv"), "utf8")
    .trim().split(/\r?\n/).slice(1) // Python's csv module writes \r\n
    .map((l) => { const [domain, , cat] = l.split(","); return [domain, cat]; }),
);

const agg = new Map();
let allN = 0, allPQ = 0, unreachable = 0;
for (const s of report.sites) {
  const v = s.result.verdict;
  if (v === "unreachable") { unreachable++; continue; }
  const c = category.get(s.domain);
  if (!c) throw new Error(`no category for ${s.domain}`);
  const e = agg.get(c) ?? { n: 0, pq: 0 };
  e.n++; allN++;
  if (v === "pq_ready") { e.pq++; allPQ++; }
  agg.set(c, e);
}
const data = [...agg].map(([name, e]) => ({ name, ...e, pct: (100 * e.pq) / e.n })).sort((a, b) => b.pct - a.pct);
const avg = (100 * allPQ) / allN;
const headlinePct = (100 * allPQ) / report.sites.length;
const scanDate = new Date(report.scanDate).toLocaleDateString("en-CA", { year: "numeric", month: "long", day: "numeric", timeZone: "UTC" });

// Geometry (CSS px).
const W = 512, labelW = 210, valueW = 44, plotL = labelW, plotR = W - valueW, plotW = plotR - plotL;
const top = 30, rowH = 46, barH = 22, r = 4, plotB = top + rowH * data.length, H = plotB + 26;
const x = (p) => plotL + (plotW * p) / 100;
const f = (v) => +v.toFixed(1);
const esc = (s) => s.replace(/&/g, "&amp;");

let svg = "";
for (const p of [0, 25, 50, 75, 100]) {
  svg += `<line x1="${f(x(p))}" x2="${f(x(p))}" y1="${top}" y2="${plotB}" class="grid${p === 0 ? " base" : ""}"/>`;
  svg += `<text x="${f(x(p))}" y="${plotB + 18}" class="tick" text-anchor="middle">${p}%</text>`;
}
data.forEach((d, i) => {
  const cy = top + rowH * i + rowH / 2, y0 = cy - barH / 2, xe = f(x(d.pct));
  svg += `<text x="0" y="${cy - 7}" dominant-baseline="central" class="cat">${esc(d.name)}</text>`;
  svg += `<text x="0" y="${cy + 10}" dominant-baseline="central" class="count">${d.pq} of ${d.n} sites</text>`;
  // Bar: square at the baseline, 4px rounded data end.
  svg += `<path d="M${plotL},${y0} H${f(xe - r)} Q${xe},${y0} ${xe},${y0 + r} V${y0 + barH - r} Q${xe},${y0 + barH} ${f(xe - r)},${y0 + barH} H${plotL} Z" class="bar"/>`;
  svg += `<text x="${f(xe + 7)}" y="${cy}" dominant-baseline="central" class="val">${Math.round(d.pct)}%</text>`;
});
// Reference line: the average across all reachable sites.
const xa = f(x(avg));
svg += `<line x1="${xa}" x2="${xa}" y1="${top - 6}" y2="${plotB}" class="ref"/>`;
svg += `<text x="${xa}" y="${top - 12}" class="ref-label" text-anchor="middle">All sites: ${Math.round(avg)}%</text>`;

const html = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>Post-quantum key exchange by type of site</title>
<style>
  .viz-root { color-scheme: light; --surface-1:#fcfcfb; --text-primary:#0b0b0b; --text-secondary:#52514e; --text-muted:#6f6e69; --grid:#e6e5e1; --axis:#c9c8c2; --series-1:#2a78d6; }
  * { box-sizing:border-box; margin:0; }
  html, body { width:600px; height:600px; }
  body { font-family: ui-sans-serif, system-ui, -apple-system, "Segoe UI", Roboto, sans-serif; -webkit-font-smoothing:antialiased; }
  .viz-root { width:600px; height:600px; padding:40px 44px 34px; background:var(--surface-1); color:var(--text-primary); display:flex; flex-direction:column; }
  .eyebrow { font-size:12px; font-weight:600; color:var(--text-secondary); }
  h1 { margin-top:8px; font-size:26px; line-height:1.2; font-weight:700; letter-spacing:-0.01em; }
  .sub { margin-top:6px; font-size:13.5px; line-height:1.4; color:var(--text-secondary); }
  svg { margin-top:20px; overflow:visible; }
  svg text { font-family:inherit; }
  .grid { stroke:var(--grid); stroke-width:1; } .grid.base { stroke:var(--axis); }
  .tick { font-size:10.5px; fill:var(--text-muted); font-variant-numeric:tabular-nums; }
  .bar { fill:var(--series-1); }
  .cat { font-size:13px; font-weight:500; fill:var(--text-primary); }
  .count { font-size:11px; fill:var(--text-secondary); }
  .val { font-size:13px; font-weight:650; fill:var(--text-primary); }
  .ref { stroke:var(--text-secondary); stroke-width:1.5; }
  .ref-label { font-size:11px; font-weight:600; fill:var(--text-secondary); }
  footer { margin-top:auto; font-size:10px; line-height:1.45; color:var(--text-secondary); }
</style></head>
<body><div class="viz-root">
  <div class="eyebrow">Post-quantum TLS in Canada · scanned ${scanDate}</div>
  <h1>Private sector leads, public sector lags</h1>
  <p class="sub">Of the 1,000 most-visited Canadian websites, ${headlinePct.toFixed(1)}% negotiate hybrid post-quantum key exchange (X25519MLKEM768). By type of site:</p>
  <svg width="${W}" height="${H}" role="img" aria-label="${data.map((d) => `${esc(d.name)} ${d.pq} of ${d.n}`).join(", ")}">${svg}</svg>
  <footer>Sites: top Canadian domains in the Tranco popularity list, types assigned by hand; ${unreachable} unreachable sites excluded from percentages. Method: up to three TLS handshakes per site, no HTTP requests. Measures key exchange only.</footer>
</div></body></html>
`;
writeFileSync(join(here, "chart-1000.html"), html);
console.log(`avg ${avg.toFixed(1)}% of reachable, ${headlinePct.toFixed(1)}% of all;`, data.map((d) => `${d.name} ${d.pq}/${d.n}`).join(", "));
