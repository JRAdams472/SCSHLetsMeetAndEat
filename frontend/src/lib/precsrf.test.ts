import { afterEach, describe, expect, it, vi } from "vitest";
import { fetchPreSessionCSRF, preSessionFetch } from "./precsrf";

afterEach(() => vi.unstubAllGlobals());

describe("fetchPreSessionCSRF", () => {
  it("returns the token from the endpoint", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => ({ ok: true, json: async () => ({ csrf_token: "tok-1" }) })));
    expect(await fetchPreSessionCSRF()).toBe("tok-1");
  });

  it("throws when the endpoint fails or the token is missing", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => ({ ok: false, json: async () => ({}) })));
    await expect(fetchPreSessionCSRF()).rejects.toThrow();
    vi.unstubAllGlobals();
    vi.stubGlobal("fetch", vi.fn(async () => ({ ok: true, json: async () => ({}) })));
    await expect(fetchPreSessionCSRF()).rejects.toThrow();
  });
});

describe("preSessionFetch", () => {
  it("echoes the token in the double-submit header", async () => {
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    const fetchMock: any = vi.fn(async (url: string) => {
      if (url === "/api/v1/auth/csrf-token") {
        return { ok: true, json: async () => ({ csrf_token: "pair-token" }) };
      }
      return { ok: true, status: 200, json: async () => ({}) };
    });
    vi.stubGlobal("fetch", fetchMock);
    await preSessionFetch("/api/v1/auth/login", { email: "x" });
    const login = fetchMock.mock.calls.find((c: unknown[]) => c[0] === "/api/v1/auth/login");
    expect((login?.[1] as RequestInit).headers).toMatchObject({
      "Content-Type": "application/json",
      "X-CSRF-Token": "pair-token",
    });
  });
});
