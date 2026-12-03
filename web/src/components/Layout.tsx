import type { ReactNode } from "react";
import { APP_NAME, SOURCE_URL } from "../config";
import { Link, usePath } from "../router";

const NAV = [
  { to: "/", label: "Check" },
  { to: "/report", label: "Canadian report" },
  { to: "/about", label: "About & API" },
];

export function Layout({ children }: { children: ReactNode }) {
  const path = usePath();
  const active = (to: string) => (to === "/" ? path === "/" || path.startsWith("/check/") : path.startsWith(to));
  return (
    <div className="flex min-h-screen flex-col">
      <header className="border-b border-stone-200 dark:border-stone-800">
        <div className="mx-auto flex max-w-5xl flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3">
          <Link to="/" className="flex items-center gap-2 font-semibold tracking-tight">
            <img src="/favicon.svg" alt="" className="size-6" />
            {APP_NAME}
          </Link>
          <nav className="flex gap-1 text-sm">
            {NAV.map((n) => (
              <Link
                key={n.to}
                to={n.to}
                aria-current={active(n.to) ? "page" : undefined}
                className={`rounded-md px-3 py-1.5 ${
                  active(n.to)
                    ? "bg-stone-200 font-medium text-stone-900 dark:bg-stone-800 dark:text-stone-100"
                    : "text-stone-600 hover:text-stone-900 dark:text-stone-400 dark:hover:text-stone-100"
                }`}
              >
                {n.label}
              </Link>
            ))}
          </nav>
        </div>
      </header>
      <main className="mx-auto w-full max-w-5xl flex-1 px-4 py-10">{children}</main>
      <footer className="border-t border-stone-200 py-6 text-center text-sm text-stone-500 dark:border-stone-800">
        Measures TLS key exchange only. Not a security audit.
        {SOURCE_URL && (
          <>
            {" · "}
            <a href={SOURCE_URL} className="underline hover:text-stone-800 dark:hover:text-stone-200">
              Source
            </a>
          </>
        )}
      </footer>
    </div>
  );
}
