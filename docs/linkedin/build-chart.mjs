// Builds column-chart.html (static SVG, no scripts) from data/report.json.
// Laid out at 600×600 CSS px; render at 2× for a crisp 1200×1200 PNG:
//   node docs/linkedin/build-chart.mjs
//   "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" --headless --hide-scrollbars \
//     --force-device-scale-factor=2 --window-size=600,600 \
//     --screenshot="$PWD/docs/linkedin/pq-tls-canada-columns.png" "file://$PWD/docs/linkedin/column-chart.html"
import { readFileSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const report = JSON.parse(readFileSync(join(here, "../../data/report.json"), "utf8"));

const bySector = new Map();
for (const s of report.sites) {
  const e = bySector.get(s.sector) ?? { n: 0, total: 0 };
  if (s.result.verdict !== "unreachable") e.total++;
  if (s.result.verdict === "pq_ready") e.n++;
  bySector.set(s.sector, e);
}
const data = [...bySector]
  .map(([name, { n, total }]) => ({ name, n, total, pct: (100 * n) / total }))
  .sort((a, b) => b.pct - a.pct || a.name.localeCompare(b.name));

const scanDate = new Date(report.scanDate).toLocaleDateString("en-CA", { year: "numeric", month: "long", day: "numeric", timeZone: "UTC" });

// Geometry (CSS px).
const W = 512, H = 372;
const axisW = 40, plotL = axisW, plotR = W, plotT = 24, plotB = 318;
const slot = (plotR - plotL) / data.length, barW = 24, r = 4;
const y = (p) => plotB - ((plotB - plotT) * p) / 100;
const f = (v) => +v.toFixed(1);

let svg = "";
for (const p of [0, 25, 50, 75, 100]) {
  svg += `<line x1="${plotL}" x2="${plotR}" y1="${f(y(p))}" y2="${f(y(p))}" class="grid${p === 0 ? " base" : ""}"/>`;
  svg += `<text x="${axisW - 8}" y="${f(y(p))}" class="tick" text-anchor="end" dominant-baseline="central">${p}%</text>`;
}
data.forEach((d, i) => {
  const cx = plotL + slot * i + slot / 2, x0 = f(cx - barW / 2), x1 = f(cx + barW / 2), yt = f(y(d.pct));
  // Column: 4px rounded data end at the top, square at the baseline.
  svg += `<path d="M${x0},${plotB} V${f(yt + r)} Q${x0},${yt} ${f(x0 + r)},${yt} H${f(x1 - r)} Q${x1},${yt} ${x1},${f(yt + r)} V${plotB} Z" class="bar"/>`;
  svg += `<text x="${f(cx)}" y="${f(yt - 9)}" class="val" text-anchor="middle">${Math.round(d.pct)}%</text>`;
  svg += `<text x="${f(cx)}" y="${plotB + 22}" class="cat" text-anchor="middle">${d.name}</text>`;
  svg += `<text x="${f(cx)}" y="${plotB + 40}" class="count" text-anchor="middle">${d.n} of ${d.total} sites</text>`;
});

const html = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>Post-quantum key exchange by sector</title>
<style>
  .viz-root { color-scheme: light; --surface-1:#fcfcfb; --text-primary:#0b0b0b; --text-secondary:#52514e; --text-muted:#6f6e69; --grid:#e6e5e1; --axis:#c9c8c2; --series-1:#2a78d6; }
  * { box-sizing:border-box; margin:0; }
  html, body { width:600px; height:600px; }
  body { font-family: ui-sans-serif, system-ui, -apple-system, "Segoe UI", Roboto, sans-serif; -webkit-font-smoothing:antialiased; }
  .viz-root { width:600px; height:600px; padding:44px; background:var(--surface-1); color:var(--text-primary); display:flex; flex-direction:column; }
  .eyebrow { font-size:12px; font-weight:600; color:var(--text-secondary); }
  h1 { margin-top:10px; font-size:26px; line-height:1.2; font-weight:700; letter-spacing:-0.01em; }
  .sub { margin-top:6px; font-size:13.5px; line-height:1.4; color:var(--text-secondary); }
  svg { margin-top:26px; overflow:visible; }
  svg text { font-family:inherit; }
  .grid { stroke:var(--grid); stroke-width:1; } .grid.base { stroke:var(--axis); }
  .tick { font-size:11px; fill:var(--text-muted); font-variant-numeric:tabular-nums; }
  .bar { fill:var(--series-1); }
  .val { font-size:15px; font-weight:650; fill:var(--text-primary); }
  .cat { font-size:13.5px; font-weight:500; fill:var(--text-primary); }
  .count { font-size:11.5px; fill:var(--text-secondary); }
  footer { margin-top:auto; font-size:10.5px; line-height:1.45; color:var(--text-secondary); }
</style></head>
<body><div class="viz-root">
  <div class="eyebrow">Post-quantum TLS in Canada · scanned ${scanDate}</div>
  <h1>Banks lead, universities trail</h1>
  <p class="sub">Share of major Canadian sites that negotiate hybrid post-quantum key exchange (X25519MLKEM768), by sector</p>
  <svg width="${W}" height="${H}" role="img" aria-label="${data.map((d) => `${d.name} ${d.n} of ${d.total}`).join(", ")}">${svg}</svg>
  <footer>Up to three TLS handshakes per site, no HTTP requests. Measures key exchange only; certificates are still classical almost everywhere.</footer>
</div></body></html>
`;
writeFileSync(join(here, "column-chart.html"), html);
console.log(data.map((d) => `${d.name} ${d.n}/${d.total}`).join(", "));
