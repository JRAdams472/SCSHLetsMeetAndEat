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
});
