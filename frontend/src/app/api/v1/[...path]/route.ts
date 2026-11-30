import type { NextRequest } from "next/server";

/**
 * Same-origin proxy for the Go backend. The browser only ever talks to the
 * frontend origin, so the session cookie stays first-party and there is no
 * CORS surface. Unlike a next.config rewrite — which is frozen at build time
 * — this handler reads API_INTERNAL_URL per request, so the same image works
 * in every environment.
 *
 * Client-IP forwarding (finding F4): only the canonical X-Real-IP written by
 * the trusted edge proxy (Caddy) is forwarded, never a visitor-supplied
 * X-Forwarded-For — the visitor controls that header, so copying it would
 * let them choose a fresh rate-limit identity per request. When no trusted
 * edge is present (local development), nothing is forwarded and the backend
 * keys on the direct peer.
 *
 * Body size (finding F3): request bodies are capped BEFORE buffering, so a
 * multi-gigabyte POST cannot exhaust frontend memory ahead of the backend's
 * own limits. Oversized bodies are rejected with 413.
 */

const HOP_BY_HOP = new Set([
  "connection",
  "keep-alive",
  "proxy-authenticate",
  "proxy-authorization",
  "te",
  "trailer",
  "transfer-encoding",
  "upgrade",
  "host",
  "content-length",
]);

/**
 * Caps mirror the backend's own limits with headroom for multipart framing,
 * so borderline uploads still reach the backend's friendlier validation
 * errors instead of a bare proxy rejection.
 */
const JSON_BODY_CAP_BYTES = 2 * 1024 * 1024;
const UPLOAD_BODY_CAP_BYTES = 8 * 1024 * 1024;

function backendBaseUrl(): string {
  return process.env.API_INTERNAL_URL ?? "http://localhost:8080";
}

function bodyCapFor(path: string[]): number {
  return path[0] === "admin" && path[1] === "uploads"
    ? UPLOAD_BODY_CAP_BYTES
    : JSON_BODY_CAP_BYTES;
}

/**
 * Reads the request body with a hard byte cap. Returns null when the body
 * exceeds the cap — the stream is cancelled so the bytes are never fully
 * materialized in memory.
 */
async function readBodyCapped(request: NextRequest, cap: number): Promise<ArrayBuffer | null> {
  const declared = request.headers.get("content-length");
  if (declared !== null) {
    const length = Number.parseInt(declared, 10);
    if (Number.isFinite(length) && length > cap) {
      return null;
    }
  }
  if (!request.body) {
    return new ArrayBuffer(0);
  }
  const reader = request.body.getReader();
  const chunks: Uint8Array[] = [];
  let total = 0;
  try {
    for (;;) {
      const { done, value } = await reader.read();
      if (done) {
        break;
      }
      total += value.byteLength;
      if (total > cap) {
        await reader.cancel();
        return null;
      }
      chunks.push(value);
    }
  } finally {
    reader.releaseLock();
  }
  const body = new Uint8Array(total);
  let offset = 0;
  for (const chunk of chunks) {
    body.set(chunk, offset);
    offset += chunk.byteLength;
  }
  return body.buffer as ArrayBuffer;
}

function tooLargeResponse(): Response {
  return Response.json(
    { error: { code: "request_too_large", message: "that request is too large" } },
    { status: 413 },
  );
}

async function proxy(request: NextRequest, path: string[]): Promise<Response> {
  const url = `${backendBaseUrl()}/api/v1/${path.map(encodeURIComponent).join("/")}${request.nextUrl.search}`;

  const forwardHeaders = new Headers();
  for (const [name, value] of request.headers.entries()) {
    if (!HOP_BY_HOP.has(name.toLowerCase())) {
      forwardHeaders.set(name, value);
    }
  }
  forwardHeaders.delete("x-forwarded-for");
  forwardHeaders.delete("x-real-ip");
  // Only the edge-written canonical client IP is forwarded. A visitor can
  // supply their own X-Forwarded-For, but they cannot supply X-Real-IP that
  // survives the edge, because Caddy overwrites it on every request.
  const realIp = request.headers.get("x-real-ip");
  if (realIp) {
    forwardHeaders.set("x-forwarded-for", realIp);
  }
  // The backend's same-origin check compares the Origin header against the
  // public host, which is this frontend's host — not the backend's internal
  // one. Forward it explicitly (the inbound Host itself is hop-by-hop).
  const publicHost = request.headers.get("host");
  if (publicHost) {
    forwardHeaders.set("x-forwarded-host", publicHost);
  }

  const hasBody = request.method !== "GET" && request.method !== "HEAD";
  let body: ArrayBuffer | undefined;
  if (hasBody) {
    const capped = await readBodyCapped(request, bodyCapFor(path));
    if (capped === null) {
      return tooLargeResponse();
    }
    body = capped;
  }

  let upstream: Response;
  try {
    upstream = await fetch(url, {
      method: request.method,
      headers: forwardHeaders,
      body,
      cache: "no-store",
    });
  } catch {
    return Response.json(
      { error: { code: "backend_unreachable", message: "the server could not be reached" } },
      { status: 502 },
    );
  }

  /**
   * Response-header allowlist (finding F9): only headers the backend is
   * known to set deliberately survive the hop. In particular the backend's
   * security headers on upload responses — nosniff, the strict upload CSP —
   * and its client directives — Retry-After on throttled requests,
   * Cache-Control on any private response — must reach the browser. An
   * upstream header outside this list is dropped, which keeps hop-by-hop and
   * accidental backend internals from leaking to visitors.
   */
  const RESPONSE_ALLOWLIST = [
    "content-type",
    "cache-control",
    "retry-after",
    "x-content-type-options",
    "content-security-policy",
    "content-security-policy-report-only",
    "content-disposition",
    "etag",
    "last-modified",
  ];
  const responseHeaders = new Headers();
  for (const name of RESPONSE_ALLOWLIST) {
    const value = upstream.headers.get(name);
    if (value) {
      responseHeaders.set(name, value);
    }
  }
  // Personal-data endpoints are never cacheable, whether or not the backend
  // remembered to say so — auth state, a member's own data, and admin
  // rosters must never be replayed from a shared or browser cache.
  const personal = path[0] === "auth" || path[0] === "me" || path[0] === "admin";
  if (personal) {
    responseHeaders.set("cache-control", "no-store");
  }
  // Node's undici exposes getSetCookie for multi-value headers; forward each
  // Set-Cookie individually so the session cookie survives the proxy hop.
  const setCookies =
    typeof upstream.headers.getSetCookie === "function"
      ? upstream.headers.getSetCookie()
      : [upstream.headers.get("set-cookie")].filter((v): v is string => v !== null);
  for (const cookie of setCookies) {
    responseHeaders.append("set-cookie", cookie);
  }

  return new Response(upstream.body, {
    status: upstream.status,
    headers: responseHeaders,
  });
}

type RouteContext = { params: Promise<{ path: string[] }> };

export async function GET(request: NextRequest, context: RouteContext) {
  return proxy(request, (await context.params).path);
}

export async function POST(request: NextRequest, context: RouteContext) {
  return proxy(request, (await context.params).path);
}

export async function PUT(request: NextRequest, context: RouteContext) {
  return proxy(request, (await context.params).path);
}

export async function PATCH(request: NextRequest, context: RouteContext) {
  return proxy(request, (await context.params).path);
}

export async function DELETE(request: NextRequest, context: RouteContext) {
  return proxy(request, (await context.params).path);
}
