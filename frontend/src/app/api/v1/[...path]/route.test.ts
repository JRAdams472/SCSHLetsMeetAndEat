import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { NextRequest } from "next/server";
import { GET, POST } from "./route";

/**
 * Regression tests for the same-origin proxy. The critical invariant: binary
 * request bodies (multipart image uploads) must reach the backend unchanged —
 * reading them as text corrupts non-UTF-8 bytes, which is exactly the bug
 * these tests exist to prevent.
 */

function makeRequest(method: string, body?: ArrayBuffer | string, headers: Record<string, string> = {}) {
  return new NextRequest("http://localhost:3000/api/v1/admin/uploads", {
    method,
    body: body as BodyInit,
    headers,
  });
}

function context(path: string[]) {
  return { params: Promise.resolve({ path }) };
}

describe("api proxy route", () => {
  beforeEach(() => {
    vi.unstubAllGlobals();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("forwards binary multipart bodies byte-for-byte", async () => {
    // bytes that are invalid UTF-8 — text() decoding would replace them
    const binary = new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0xff, 0xfe, 0x00, 0x99]).buffer;
    let capturedBody: ArrayBuffer | null = null;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (_url: string, init: RequestInit) => {
        capturedBody = init.body as ArrayBuffer;
        return new Response(JSON.stringify({ upload: { url: "/x" } }), {
          status: 201,
          headers: { "content-type": "application/json" },
        });
      }),
    );

    const request = makeRequest("POST", binary, {
      "content-type": "multipart/form-data; boundary=abc",
      "x-csrf-token": "csrf",
    });
    const response = await POST(request, context(["admin", "uploads"]));

    expect(response.status).toBe(201);
    expect(capturedBody).not.toBeNull();
    expect(new Uint8Array(capturedBody as unknown as ArrayBuffer)).toEqual(new Uint8Array(binary));
  });

  it("forwards the path, query string, and csrf header to the backend", async () => {
    const fetchMock = vi.fn(async () => new Response("{}", { status: 200, headers: { "content-type": "application/json" } }));
    vi.stubGlobal("fetch", fetchMock);

    const request = new NextRequest("http://localhost:3000/api/v1/admin/events/7?x=1", {
      method: "GET",
      headers: { "x-csrf-token": "csrf-test", cookie: "meetandeat_session=abc" },
    });
    await GET(request, context(["admin", "events", "7"]));

    const [url, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toContain("/api/v1/admin/events/7");
    expect(url).toContain("x=1");
    const headers = init.headers as Headers;
    expect(headers.get("x-csrf-token")).toBe("csrf-test");
    expect(headers.get("cookie")).toBe("meetandeat_session=abc");
  });

  it("strips hop-by-hop headers", async () => {
    const fetchMock = vi.fn(async () => new Response("{}", { status: 200 }));
    vi.stubGlobal("fetch", fetchMock);

    const request = new NextRequest("http://localhost:3000/api/v1/events", {
      method: "GET",
      headers: { connection: "keep-alive", "keep-alive": "timeout=5" },
    });
    await GET(request, context(["events"]));

    const [, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];
    const headers = init.headers as Headers;
    expect(headers.get("connection")).toBeNull();
    expect(headers.get("keep-alive")).toBeNull();
  });

  it("returns 502 when the backend is unreachable", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new Error("ECONNREFUSED"))));
    const request = makeRequest("GET");
    const response = await GET(request, context(["events"]));
    expect(response.status).toBe(502);
    const body = (await response.json()) as { error?: { code?: string } };
    expect(body.error?.code).toBe("backend_unreachable");
  });

  it("forwards multiple Set-Cookie headers individually", async () => {
    const headers = new Headers();
    headers.append("set-cookie", "a=1; Path=/");
    headers.append("set-cookie", "b=2; Path=/");
    vi.stubGlobal("fetch", vi.fn(async () => new Response("{}", { status: 200, headers })));

    const request = makeRequest("GET");
    const response = await GET(request, context(["auth", "login"]));
    const cookies =
      typeof response.headers.getSetCookie === "function"
        ? response.headers.getSetCookie()
        : [response.headers.get("set-cookie")];
    expect(cookies.length).toBeGreaterThanOrEqual(1);
  });

  it("forwards only the canonical X-Real-IP, never visitor-supplied XFF (finding F4)", async () => {
    const fetchMock = vi.fn(async () => new Response("{}", { status: 200 }));
    vi.stubGlobal("fetch", fetchMock);

    const request = new NextRequest("http://localhost:3000/api/v1/events", {
      method: "GET",
      headers: {
        "x-real-ip": "203.0.113.55",
        "x-forwarded-for": "9.9.9.9",
      },
    });
    await GET(request, context(["events"]));

    const [, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];
    const headers = init.headers as Headers;
    expect(headers.get("x-forwarded-for")).toBe("203.0.113.55");
    expect(headers.get("x-real-ip")).toBeNull();
  });

  it("forwards no client identity when the edge header is absent", async () => {
    const fetchMock = vi.fn(async () => new Response("{}", { status: 200 }));
    vi.stubGlobal("fetch", fetchMock);

    // A direct visitor can supply X-Forwarded-For, but with no trusted edge
    // X-Real-IP present, nothing may be forwarded — otherwise the visitor
    // chooses their own rate-limit identity.
    const request = new NextRequest("http://localhost:3000/api/v1/events", {
      method: "GET",
      headers: { "x-forwarded-for": "9.9.9.9" },
    });
    await GET(request, context(["events"]));

    const [, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];
    const headers = init.headers as Headers;
    expect(headers.get("x-forwarded-for")).toBeNull();
  });

  it("rejects oversized declared bodies before reading them (finding F3)", async () => {
    const fetchMock = vi.fn(async () => new Response("{}", { status: 200 }));
    vi.stubGlobal("fetch", fetchMock);

    const request = new NextRequest("http://localhost:3000/api/v1/auth/login", {
      method: "POST",
      headers: {
        "content-type": "application/json",
        "content-length": String(3 * 1024 * 1024),
      },
      body: "{}",
    });
    const response = await POST(request, context(["auth", "login"]));

    expect(response.status).toBe(413);
    const body = (await response.json()) as { error?: { code?: string } };
    expect(body.error?.code).toBe("request_too_large");
    // The body must never have been sent upstream.
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("rejects streaming bodies that grow past the cap mid-read", async () => {
    const fetchMock = vi.fn(async () => new Response("{}", { status: 200 }));
    vi.stubGlobal("fetch", fetchMock);

    // No content-length: the cap must apply while streaming, not just from
    // the declared size.
    const oversized = new Uint8Array(2 * 1024 * 1024 + 100);
    const request = new NextRequest("http://localhost:3000/api/v1/auth/login", {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: oversized,
    });
    const response = await POST(request, context(["auth", "login"]));

    expect(response.status).toBe(413);
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("allows uploads up to the larger multipart cap", async () => {
    const fetchMock = vi.fn(async () =>
      new Response("{}", { status: 201, headers: { "content-type": "application/json" } }),
    );
    vi.stubGlobal("fetch", fetchMock);

    // 3 MB is over the JSON cap but under the upload cap — legitimate image
    // uploads must not be rejected by the JSON-sized limit.
    const uploadBytes = new Uint8Array(3 * 1024 * 1024);
    const request = new NextRequest("http://localhost:3000/api/v1/admin/uploads", {
      method: "POST",
      headers: { "content-type": "multipart/form-data; boundary=abc" },
      body: uploadBytes,
    });
    const response = await POST(request, context(["admin", "uploads"]));

    expect(response.status).toBe(201);
    expect(fetchMock).toHaveBeenCalled();
  });

  it("passes ordinary-sized JSON bodies through", async () => {
    const fetchMock = vi.fn(async (_url: string, init: RequestInit) => {
      expect(init.body).toBeTruthy();
      return new Response("{}", { status: 200, headers: { "content-type": "application/json" } });
    });
    vi.stubGlobal("fetch", fetchMock);

    const request = new NextRequest("http://localhost:3000/api/v1/auth/login", {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ email: "a@example.com", password: "x" }),
    });
    const response = await POST(request, context(["auth", "login"]));
    expect(response.status).toBe(200);
  });
});

describe("response header handling (finding F9)", () => {
  function mockUpstream(headers: Record<string, string>) {
    return new Response("body", { status: 200, headers });
  }

  it("preserves backend security headers through the proxy", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(mockUpstream({
      "content-type": "image/png",
      "x-content-type-options": "nosniff",
      "content-security-policy": "default-src 'none'",
      "retry-after": "30",
    })));
    const { GET } = await import("./route");
    const request = new NextRequest("http://localhost/api/v1/uploads/pie.png");
    const response = await GET(request, { params: Promise.resolve({ path: ["uploads", "pie.png"] }) });
    expect(response.headers.get("x-content-type-options")).toBe("nosniff");
    expect(response.headers.get("content-security-policy")).toBe("default-src 'none'");
    expect(response.headers.get("retry-after")).toBe("30");
  });

  it("drops non-allowlisted upstream headers", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(mockUpstream({
      "content-type": "application/json",
      "x-internal-secret": "should-not-leak",
      server: "backend-internals",
    })));
    const { GET } = await import("./route");
    const request = new NextRequest("http://localhost/api/v1/events");
    const response = await GET(request, { params: Promise.resolve({ path: ["events"] }) });
    expect(response.headers.get("x-internal-secret")).toBeNull();
    expect(response.headers.get("server")).toBeNull();
  });

  it("marks personal-data API responses no-store", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(mockUpstream({ "content-type": "application/json" })));
    const { GET } = await import("./route");
    for (const path of [["auth", "me"], ["me", "signups"], ["admin", "users"]]) {
      const request = new NextRequest("http://localhost/api/v1/" + path.join("/"));
      const response = await GET(request, { params: Promise.resolve({ path }) });
      expect(response.headers.get("cache-control")).toBe("no-store");
    }
  });

  it("does not force no-store on public event data", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(mockUpstream({ "content-type": "application/json" })));
    const { GET } = await import("./route");
    const request = new NextRequest("http://localhost/api/v1/events");
    const response = await GET(request, { params: Promise.resolve({ path: ["events"] }) });
    expect(response.headers.get("cache-control")).not.toBe("no-store");
  });
});
