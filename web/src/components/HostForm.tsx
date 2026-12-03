import { useState, type FormEvent } from "react";
import { normalizeHost } from "../host";
import { navigate } from "../router";

export function HostForm({ initial = "", autoFocus = false, compact = false }: { initial?: string; autoFocus?: boolean; compact?: boolean }) {
  const [value, setValue] = useState(initial);
  const [error, setError] = useState<string | null>(null);

  function submit(e: FormEvent) {
    e.preventDefault();
    const r = normalizeHost(value);
    if ("error" in r) {
      setError(r.error);
      return;
    }
    setError(null);
    setValue(r.host);
    navigate(`/check/${r.host}`);
  }

  return (
    <form onSubmit={submit} noValidate className="w-full">
      <label htmlFor="host" className="sr-only">
        Domain name
      </label>
      <div className="flex gap-2">
        <input
          id="host"
          type="text"
          inputMode="url"
          autoComplete="off"
          autoCapitalize="off"
          spellCheck={false}
          autoFocus={autoFocus}
          placeholder="example.com"
          value={value}
          onChange={(e) => {
            setValue(e.target.value);
            if (error) setError(null);
          }}
          aria-invalid={error ? true : undefined}
          aria-describedby={error ? "host-error" : undefined}
          className={`min-w-0 flex-1 rounded-lg border bg-white px-4 font-mono text-stone-900 placeholder:text-stone-400 focus:outline-none focus:ring-2 focus:ring-emerald-600 dark:bg-stone-900 dark:text-stone-100 ${
            compact ? "py-2 text-sm" : "py-3 text-lg"
          } ${error ? "border-rose-500" : "border-stone-300 dark:border-stone-700"}`}
        />
        <button
          type="submit"
          className={`rounded-lg bg-emerald-700 font-semibold text-white hover:bg-emerald-800 focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-600 focus-visible:ring-offset-2 ${
            compact ? "px-4 text-sm" : "px-6 text-lg"
          }`}
        >
          Check
        </button>
      </div>
      {error && (
        <p id="host-error" role="alert" className="mt-2 text-sm text-rose-700 dark:text-rose-400">
          {error}
        </p>
      )}
    </form>
  );
}
