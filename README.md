# PQ TLS Checker

Type a domain and find out, in a couple of seconds, whether its TLS supports hybrid post-quantum key exchange (`X25519MLKEM768`). A second page shows a dated scan of 50 major Canadian sites, grouped by sector.

> The name is a placeholder. "pqcheck" and "pqready" are already taken by existing tools.

## How the check works

Each check makes up to three TLS handshakes to port 443 and stops after the handshake. It never sends an HTTP request.

| Probe | Versions | Groups offered | Purpose |
|---|---|---|---|
| **B** browser-like | TLS 1.2–1.3 | X25519MLKEM768, X25519, P-256 | What the server actually picks, plus version, cipher and certificate |
| **A** PQ-only | TLS 1.3 | X25519MLKEM768 | Proves support even if the server prefers classical. Skipped when B already got the hybrid or only TLS 1.2 |
| **C** classical fallback | TLS 1.3 | X25519, P-256 | Only if B connected but the handshake failed |

| Verdict | Condition |
|---|---|
| `pq_ready` | B negotiated X25519MLKEM768 (codepoint 4588, 0x11EC) |
| `supported_not_preferred` | A succeeded, B picked a classical group |
| `classical_only` | A failed, B negotiated TLS 1.3 with a classical group |
| `no_tls13` | B negotiated TLS 1.2 |
| `breaks_on_pq_hello` | B failed, C succeeded: something chokes on the larger ClientHello |
| `unreachable` | DNS failure, timeout, refused, or blocked address |

Probes run with `InsecureSkipVerify` so a bad certificate still gets a key-exchange result. The chain is then checked on its own with `x509.Certificate.Verify` and reported as `certificate.valid`.

This measures **key exchange only**. Certificates are still RSA or ECDSA almost everywhere, so even a green site isn't fully post-quantum.

## Layout

```
cmd/server/          HTTP server (API + embedded frontend)
cmd/scan/            batch scanner: data/sites.csv -> data/report.json
internal/probe/      the three handshakes and verdict logic (no HTTP code)
internal/netguard/   hostname validation and dial-time address blocking
internal/cache/      1-hour TTL cache with per-host request coalescing
web/                 Vite + React + TypeScript + Tailwind; also a Go package that embeds web/dist/app
data/                sites.csv and the latest report.json
```

## Running locally

Needs Go 1.26+ (for `ConnectionState.CurveID` and the newer hybrid constants) and Node LTS.

```bash
cd web && npm ci && npm run build && cd ..
go run ./cmd/server          # http://localhost:8080
```

For frontend work, run the Go server and `npm run dev` in `web/` side by side; Vite proxies `/api` to port 8080.

## API

| Endpoint | Returns | Errors |
|---|---|---|
| `GET /api/check?host=example.com` | One check result | `400 invalid_host`, `403 blocked_address`, `429 rate_limited`, `503 busy` |
| `GET /api/report` | Contents of `data/report.json` | `503 no_report` |
| `GET /healthz` | `ok` | |

An unreachable site is a `200` with verdict `unreachable`. Only caller mistakes get a 4xx. Error bodies look like `{"error": {"code": "invalid_host", "message": "…"}}`.

## Abuse prevention

The server connects wherever a stranger points it, so SSRF is the main risk:

- **Domain names only.** IP literals, ports, `user@`, schemes and paths are rejected. IDNs are converted to punycode.
- **Dial-time address check.** A `net.Dialer` `Control` function inspects the IP actually being dialed and rejects loopback, private, link-local (including `169.254.169.254`), multicast, unspecified, CGNAT, benchmarking, reserved, and IPv6 forms that embed IPv4 (NAT64, 6to4, Teredo). IPv4-mapped IPv6 is unmapped first. Because the check runs per dial, DNS rebinding doesn't get around it.
- **Port 443 only**, enforced in the same `Control` function.
- **Timeouts:** 4 s per handshake attempt (connect included), 8 s per check.
- **Limits:** 10 checks/minute per client IP (burst 5), 20 checks in flight server-wide. Cached results don't count against the limit.
- **One burst per site per hour:** results are cached for an hour, and concurrent checks of the same host share one probe.

Set `CLIENT_IP_HEADER` to your host's own client-IP header (for example `Fly-Client-IP`). `X-Forwarded-For` is never trusted. Logs record the domain, verdict and time; client IPs exist only in the rate limiter's memory, and idle entries are dropped after 5 minutes.

## Canadian report

```bash
go run ./cmd/scan                                         # writes data/report.json
go run ./cmd/scan -out /tmp/day2.json -compare data/report.json   # second day: list changed verdicts
```

At most 4 checks run in parallel, starting 1 second apart. Hostnames in `sites.csv` are where each site's home page lands after redirects (often `www.`). Scan on two different days and rerun anything whose verdict differs before publishing: CDN edges can vary.

## Tests

```bash
go test ./...                              # unit + loopback integration tests
go test -tags live ./internal/probe/       # live: cloudflare.com should be pq_ready
```

- Verdict logic is a pure function with a table test covering all six verdicts.
- Hostname validation and the address guard are table-tested, including `::1`, `fe80::1`, `fc00::1`, `169.254.169.254` and `::ffff:127.0.0.1`.
- Integration tests start local TLS servers and check every verdict, including a server that supports the hybrid but prefers X25519, and a listener that drops large ClientHellos. They inject an allow-all dialer, since the real guard blocks loopback.

## Deploying

### Netlify

`netlify.toml` builds the frontend, publishes `web/dist/app`, and deploys `netlify/functions/check`, a Go function wrapping the same `probe.Check`. Connect the GitHub repo in Netlify and leave the build settings empty so `netlify.toml` is used.

Because functions keep no memory between requests, two things work differently from `cmd/server`:

- **Cache:** results are cached for an hour at Netlify's CDN (`Netlify-CDN-Cache-Control`), keyed by `?host=`. Other spellings of a host are redirected to the canonical one so they share the entry.
- **Rate limit:** 10 requests/minute per IP, set on the `/api/check` redirect rule.

Checks run from Netlify's function region (US East by default; Montreal `yul` on paid plans). Netlify runs Go only in Lambda compatibility mode, which it stops accepting on **July 1, 2027**. Move to a container host (below) before then.

### Container hosts

One Docker image (Node build → Go build → distroless). Use a container host with a Toronto region, not a serverless function platform: the cache and rate limiter live in memory.

```bash
fly launch --region yyz      # then set CLIENT_IP_HEADER=Fly-Client-IP
fly deploy
```

Google Cloud Run (`northamerica-northeast2`) and Render also work with the same Dockerfile.
