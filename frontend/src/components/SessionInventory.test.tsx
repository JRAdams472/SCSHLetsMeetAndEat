import { afterEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import SessionInventory, { describeUserAgent } from "./SessionInventory";

const twoSessions = [
  {
    id: "session-current",
    created_at: "2026-02-01T10:00:00Z",
    expires_at: "2026-02-15T10:00:00Z",
    user_agent: "Mozilla/5.0 (Windows NT 10.0) Chrome/120.0",
    current: true,
  },
  {
    id: "session-other",
    created_at: "2026-01-20T10:00:00Z",
    expires_at: "2026-02-03T10:00:00Z",
    user_agent: "Mozilla/5.0 (iPhone) Safari/604.1",
    current: false,
  },
];

function stubSessions(sessions: unknown[]) {
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const fetchMock: any = vi.fn(async (input: string, init?: RequestInit) => {
    if (init?.method === "DELETE" || init?.method === "POST") {
      return { ok: true, status: 200, json: async () => ({}) };
    }
    return { ok: true, status: 200, json: async () => ({ sessions }) };
  });
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

afterEach(() => vi.unstubAllGlobals());

describe("describeUserAgent", () => {
  it("describes common browsers in plain language", () => {
    expect(describeUserAgent("Mozilla/5.0 (Windows NT 10.0) Chrome/120.0")).toBe("Chrome on Windows");
    expect(describeUserAgent("Mozilla/5.0 (iPhone; CPU iPhone OS) Safari/604.1")).toBe("Safari on an iPhone");
    expect(describeUserAgent("Mozilla/5.0 (Macintosh; Mac OS X) Firefox/121.0")).toBe("Firefox on a Mac");
    expect(describeUserAgent("Mozilla/5.0 (Linux; Android 14) Chrome/120.0")).toBe("Chrome on an Android device");
    expect(describeUserAgent(undefined)).toBe("Unknown device");
  });
});

describe("SessionInventory", () => {
  it("lists sessions with the current device marked", async () => {
    stubSessions(twoSessions);
    render(<SessionInventory csrfToken="csrf-tok" />);
    await waitFor(() => expect(screen.getByText(/this device/)).toBeTruthy());
    expect(screen.getByText(/Chrome on Windows/)).toBeTruthy();
    expect(screen.getByText(/Safari on an iPhone/)).toBeTruthy();
  });

  it("signs out an individual other session", async () => {
    const fetchMock = stubSessions(twoSessions);
    render(<SessionInventory csrfToken="csrf-tok" />);
    await waitFor(() => expect(screen.getByText(/this device/)).toBeTruthy());

    fireEvent.click(screen.getByRole("button", { name: "Sign out" }));
    await waitFor(() =>
      expect(fetchMock).toHaveBeenCalledWith(
        "/api/v1/auth/sessions/session-other",
        expect.objectContaining({ method: "DELETE" }),
      ),
    );
    await waitFor(() => expect(screen.getByRole("status").textContent).toMatch(/has been signed out/));
  });

  it("signs out all other devices at once", async () => {
    const fetchMock = stubSessions(twoSessions);
    render(<SessionInventory csrfToken="csrf-tok" />);
    await waitFor(() => expect(screen.getByText(/this device/)).toBeTruthy());

    fireEvent.click(screen.getByRole("button", { name: /Sign out all other devices/ }));
    await waitFor(() =>
      expect(fetchMock).toHaveBeenCalledWith(
        "/api/v1/auth/sign-out-everywhere",
        expect.objectContaining({ method: "POST" }),
      ),
    );
    await waitFor(() => expect(screen.getByRole("status").textContent).toMatch(/Every other device/));
  });

  it("hides the sign-out-everywhere button when there are no other sessions", async () => {
    stubSessions([twoSessions[0]]);
    render(<SessionInventory csrfToken="csrf-tok" />);
    await waitFor(() => expect(screen.getByText(/this device/)).toBeTruthy());
    expect(screen.queryByRole("button", { name: /Sign out all other devices/ })).toBeNull();
    expect(screen.queryByRole("button", { name: "Sign out" })).toBeNull();
  });

  it("surfaces failures in plain language", async () => {
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    const fetchMock: any = vi.fn(async (input: string, init?: RequestInit) => {
      if (init?.method === "DELETE") {
        return { ok: false, status: 500, json: async () => ({}) };
      }
      return { ok: true, status: 200, json: async () => ({ sessions: twoSessions }) };
    });
    vi.stubGlobal("fetch", fetchMock);
    render(<SessionInventory csrfToken="csrf-tok" />);
    await waitFor(() => expect(screen.getByText(/this device/)).toBeTruthy());

    fireEvent.click(screen.getByRole("button", { name: "Sign out" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/did not work/));
  });
});
