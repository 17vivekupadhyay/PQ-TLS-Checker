// Client-side cleanup of what people paste. The backend validates again and
// is the source of truth; this only saves a round trip for obvious mistakes.
export function normalizeHost(input: string): { host: string } | { error: string } {
  let s = input.trim();
  if (!s) return { error: "Enter a domain name." };

  s = s.replace(/^[a-z][a-z0-9+.-]*:\/\//i, ""); // scheme
  s = s.replace(/[/?#].*$/, ""); // path, query, fragment
  s = s.replace(/^[^@]*@/, ""); // user@
  if (s.startsWith("[")) return { error: "Enter a domain name, not an IP address." };
  s = s.replace(/:\d*$/, ""); // port
  s = s.replace(/\.$/, "").toLowerCase();

  if (!s) return { error: "Enter a domain name." };
  if (/^[\d.]+$/.test(s) || s.includes(":")) return { error: "Enter a domain name, not an IP address." };
  if (!s.includes(".")) return { error: "Enter a full domain name, such as example.com." };
  if (s.length > 253) return { error: "Domain name is too long." };
  if (/[\s<>"'`\\]/.test(s)) return { error: "That doesn't look like a valid domain name." };
  return { host: s };
}
