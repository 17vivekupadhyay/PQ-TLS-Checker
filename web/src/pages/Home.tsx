import { HostForm } from "../components/HostForm";
import { Link } from "../router";

const EXAMPLES = ["cloudflare.com", "github.com", "www.canada.ca"];

export function Home() {
  return (
    <div className="mx-auto max-w-2xl pt-8 sm:pt-16">
      <h1 className="text-3xl font-bold tracking-tight text-balance sm:text-5xl">
        Does this site use post-quantum key exchange?
      </h1>
      <p className="mt-4 text-lg text-stone-600 dark:text-stone-400">
        Enter a domain. In a couple of seconds you'll see whether its TLS negotiates the hybrid X25519MLKEM768 key exchange
        that current browsers offer.
      </p>
      <div className="mt-8">
        <HostForm autoFocus />
      </div>
      <p className="mt-4 text-sm text-stone-500">
        Try{" "}
        {EXAMPLES.map((d, i) => (
          <span key={d}>
            {i > 0 && (i === EXAMPLES.length - 1 ? ", or " : ", ")}
            <Link to={`/check/${d}`} className="font-mono text-emerald-800 underline decoration-emerald-800/30 underline-offset-2 hover:decoration-emerald-800 dark:text-emerald-400">
              {d}
            </Link>
          </span>
        ))}
        .
      </p>
      <div className="mt-16 grid gap-6 border-t border-stone-200 pt-8 text-sm text-stone-600 sm:grid-cols-3 dark:border-stone-800 dark:text-stone-400">
        <div>
          <h2 className="font-semibold text-stone-900 dark:text-stone-100">Handshake only</h2>
          <p className="mt-1">Up to three TLS handshakes to port 443. No page is requested.</p>
        </div>
        <div>
          <h2 className="font-semibold text-stone-900 dark:text-stone-100">Key exchange, not certificates</h2>
          <p className="mt-1">Certificates are still RSA or ECDSA almost everywhere. A green result covers encryption, not authentication.</p>
        </div>
        <div>
          <h2 className="font-semibold text-stone-900 dark:text-stone-100">How Canada is doing</h2>
          <p className="mt-1">
            See the{" "}
            <Link to="/report" className="underline">
              scan of 50 major Canadian sites
            </Link>{" "}
            by sector.
          </p>
        </div>
      </div>
    </div>
  );
}
