/**
 * Pre-session CSRF (finding F5): the sign-in, registration, and recovery
 * forms have no session yet, so the server issues a double-submit token pair.
 * The cookie is set by the GET; the token value must be echoed back in the
 * X-CSRF-Token header. A cross-site attacker cannot read the cookie, so they
 * cannot produce the matching header.
 */
export async function fetchPreSessionCSRF(): Promise<string> {
  const response = await fetch("/api/v1/auth/csrf-token", { cache: "no-store" });
  if (!response.ok) {
    throw new Error("could not prepare the form");
  }
  const body = (await response.json()) as { csrf_token?: string };
  if (!body.csrf_token) {
    throw new Error("could not prepare the form");
  }
  return body.csrf_token;
}

export async function preSessionFetch(path: string, payload: unknown): Promise<Response> {
  const token = await fetchPreSessionCSRF();
  return fetch(path, {
    method: "POST",
    headers: { "Content-Type": "application/json", "X-CSRF-Token": token },
    body: JSON.stringify(payload),
  });
}
