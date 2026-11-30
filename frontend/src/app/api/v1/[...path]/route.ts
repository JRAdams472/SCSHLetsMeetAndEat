import type { NextRequest } from "next/server";

/**
 * Same-origin proxy for the Go backend. The browser only ever talks to the
 * frontend origin, so the session cookie stays first-party and there is no
 * CORS surface. Unlike a next.config rewrite — which is frozen at build time
 * — this handler reads API_INTERNAL_URL per request, so the same image works
 * in every environment.
 *
 * Only the headers the API actually uses are forwarded. The client IP is
 * passed along as X-Forwarded-For for the backend's use once trusted-proxy
 * support lands in the hardening phase; today the backend measures rate
 * limits by direct peer.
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

function backendBaseUrl(): string {
  return process.env.API_INTERNAL_URL ?? "http://localhost:8080";
}

async function proxy(request: NextRequest, path: string[]): Promise<Response> {
  const url = `${backendBaseUrl()}/api/v1/${path.map(encodeURIComponent).join("/")}${request.nextUrl.search}`;

  const forwardHeaders = new Headers();
  for (const [name, value] of request.headers.entries()) {
    if (!HOP_BY_HOP.has(name.toLowerCase())) {
      forwardHeaders.set(name, value);
    }
  }
  const clientIp = request.headers.get("x-forwarded-for") ?? "";
  if (clientIp) {
    forwardHeaders.set("x-forwarded-for", clientIp);
  }
  // The backend's same-origin check compares the Origin header against the
  // public host, which is this frontend's host — not the backend's internal
  // one. Forward it explicitly (the inbound Host itself is hop-by-hop).
  const publicHost = request.headers.get("host");
  if (publicHost) {
    forwardHeaders.set("x-forwarded-host", publicHost);
  }

  // Binary-safe: arrayBuffer preserves multipart image uploads byte-for-byte,
  // where text() would mangle anything that is not valid UTF-8.
  const hasBody = request.method !== "GET" && request.method !== "HEAD";
  const body = hasBody ? await request.arrayBuffer() : undefined;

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

  const responseHeaders = new Headers();
  const contentType = upstream.headers.get("content-type");
  if (contentType) {
    responseHeaders.set("content-type", contentType);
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
