import { headers } from "next/headers";

/**
 * The externally visible origin of this deployment, derived from the
 * incoming request. Used by server components for same-origin redirect
 * validation (finding F1).
 */
export async function siteOrigin(): Promise<string> {
  const h = await headers();
  const host = h.get("x-forwarded-host") ?? h.get("host") ?? "localhost";
  const proto = h.get("x-forwarded-proto") ?? "http";
  return `${proto}://${host}`;
}
