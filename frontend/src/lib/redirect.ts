/**
 * Shared redirect-target validator (finding F1). `next` parameters arrive
 * from the address bar and must never carry a member off-site. The prefix
 * check they replace accepted `/\evil.example` and `/</TAB>evil.example`,
 * which browsers resolve off-site. Validate on the server (page components)
 * and again in the browser before router.push.
 */

const CONTROL_CHARS = /[\u0000-\u001f\u007f]/;

/** Decode one round of percent-encoding so `%5C` is caught like `\`. */
function decodeOnce(input: string): string {
  try {
    return decodeURIComponent(input);
  } catch {
    return input;
  }
}

function hasDangerousCharacters(input: string): boolean {
  if (input.includes("\\") || CONTROL_CHARS.test(input)) return true;
  const decoded = decodeOnce(input);
  return decoded.includes("\\") || CONTROL_CHARS.test(decoded);
}

/**
 * Returns a safe same-origin path for `next`, or the fallback when the
 * value is missing or dangerous. Only plain site-local absolute paths
 * survive: no scheme-relative forms, no backslashes, no control characters
 * raw or encoded, and the parsed URL must stay on this site's origin.
 */
export function safeNextPath(
  input: string | null | undefined,
  origin: string,
  fallback = "/",
): string {
  if (!input) return fallback;
  if (!input.startsWith("/") || input.startsWith("//")) return fallback;
  if (hasDangerousCharacters(input)) return fallback;
  try {
    const parsed = new URL(input, origin);
    if (parsed.origin !== origin) return fallback;
    // Reconstruct from the parsed parts rather than echoing the raw input:
    // what we hand to the router is exactly what the URL parser understood.
    return parsed.pathname + parsed.search + parsed.hash;
  } catch {
    return fallback;
  }
}
