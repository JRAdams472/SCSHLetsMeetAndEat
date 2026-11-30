import { afterEach, describe, expect, it, vi } from "vitest";
import { enrollPasskey, passkeysSupported, verifyPasskey } from "./passkeys";

function b64url(bytes: number[]): string {
  let binary = "";
  for (const b of bytes) {
    binary += String.fromCharCode(b);
  }
  return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

function stubCredential(id: number[], isCreate: boolean) {
  const buffer = (bytes: number[]) => new Uint8Array(bytes).buffer;
  return {
    id: "cred-id",
    type: "public-key",
    rawId: buffer(id),
    response: isCreate
      ? { clientDataJSON: buffer([1]), attestationObject: buffer([2]) }
      : { clientDataJSON: buffer([1]), authenticatorData: buffer([2]), signature: buffer([3]), userHandle: buffer([4]) },
  };
}

function stubServer() {
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const fetchMock: any = vi.fn(async (url: string) => {
    if (url.includes("/begin")) {
      return {
        ok: true,
        json: async () => ({
          publicKey: {
            challenge: b64url([9, 9]),
            user: { id: b64url([1]), name: "a@b.c", displayName: "A" },
            excludeCredentials: [{ id: b64url([5]), type: "public-key" }],
            allowCredentials: [{ id: b64url([6]), type: "public-key" }],
          },
        }),
      };
    }
    return { ok: true, status: 200, json: async () => ({ status: "ok" }) };
  });
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("passkeysSupported", () => {
  it("reflects browser capability", () => {
    expect(typeof passkeysSupported()).toBe("boolean");
  });
});

describe("enrollPasskey", () => {
  it("runs the create ceremony and posts the encoded credential", async () => {
    const fetchMock = stubServer();
    const createMock = vi.fn(async () => stubCredential([7, 7], true));
    vi.stubGlobal("navigator", { credentials: { create: createMock, get: vi.fn() } });

    await enrollPasskey("csrf-tok", "my key");
    expect(createMock).toHaveBeenCalled();
    // The challenge must arrive as an ArrayBuffer for the browser API.
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    const options = (createMock.mock.calls[0] as any[])[0].publicKey;
    expect(options.challenge).toBeInstanceOf(ArrayBuffer);

    const finish = fetchMock.mock.calls.find((c: unknown[]) => (c[0] as string).includes("register/finish"));
    expect(finish).toBeTruthy();
    expect((finish?.[1] as RequestInit).headers).toMatchObject({ "X-Passkey-Label": "my key" });
    const body = JSON.parse((finish?.[1] as RequestInit).body as string);
    expect(body.response.attestationObject).toBeTruthy();
    expect(body.response.clientDataJSON).toBeTruthy();
  });

  it("throws when the begin endpoint fails or the ceremony is cancelled", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => ({ ok: false, json: async () => ({}) })));
    await expect(enrollPasskey("t", "x")).rejects.toThrow(/start passkey setup/);

    vi.unstubAllGlobals();
    stubServer();
    vi.stubGlobal("navigator", { credentials: { create: vi.fn(async () => null), get: vi.fn() } });
    await expect(enrollPasskey("t", "x")).rejects.toThrow(/cancelled/);
  });

  it("throws when the finish endpoint rejects", async () => {
     
    vi.stubGlobal("fetch", vi.fn(async (url: string) => {
      if ((url as string).includes("/begin")) {
        return { ok: true, json: async () => ({ publicKey: { challenge: b64url([1]), user: { id: b64url([1]) } } }) };
      }
      return { ok: false, status: 400, json: async () => ({}) };
    }) as never);
    vi.stubGlobal("navigator", { credentials: { create: vi.fn(async () => stubCredential([7], true)), get: vi.fn() } });
    await expect(enrollPasskey("t", "x")).rejects.toThrow(/could not be registered/);
  });
});

describe("verifyPasskey", () => {
  it("runs the get ceremony and posts the assertion", async () => {
    const fetchMock = stubServer();
    const getMock = vi.fn(async () => stubCredential([8], false));
    vi.stubGlobal("navigator", { credentials: { create: vi.fn(), get: getMock } });

    await verifyPasskey("csrf-tok");
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    const options = (getMock.mock.calls[0] as any[])[0].publicKey;
    expect(options.challenge).toBeInstanceOf(ArrayBuffer);
    expect(options.allowCredentials[0].id).toBeInstanceOf(ArrayBuffer);

    const finish = fetchMock.mock.calls.find((c: unknown[]) => (c[0] as string).includes("assert/finish"));
    const body = JSON.parse((finish?.[1] as RequestInit).body as string);
    expect(body.response.signature).toBeTruthy();
    expect(body.response.authenticatorData).toBeTruthy();
  });

  it("throws with no passkey, cancellation, or failure", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => ({ ok: false, json: async () => ({}) })));
    await expect(verifyPasskey("t")).rejects.toThrow(/no passkey/);

    vi.unstubAllGlobals();
    stubServer();
    vi.stubGlobal("navigator", { credentials: { create: vi.fn(), get: vi.fn(async () => null) } });
    await expect(verifyPasskey("t")).rejects.toThrow(/cancelled/);

    vi.unstubAllGlobals();
     
    vi.stubGlobal("fetch", vi.fn(async (url: string) => {
      if ((url as string).includes("/begin")) {
        return { ok: true, json: async () => ({ publicKey: { challenge: b64url([1]) } }) };
      }
      return { ok: false, status: 401, json: async () => ({}) };
    }) as never);
    vi.stubGlobal("navigator", { credentials: { create: vi.fn(), get: vi.fn(async () => stubCredential([8], false)) } });
    await expect(verifyPasskey("t")).rejects.toThrow(/verification failed/);
  });
});
