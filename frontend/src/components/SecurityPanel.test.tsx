import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import SecurityPanel from "./SecurityPanel";

const enrollMock = vi.hoisted(() => vi.fn(async () => undefined));
const verifyMock = vi.hoisted(() => vi.fn(async () => undefined));
const removeMock = vi.hoisted(() => vi.fn(async () => undefined));
vi.mock("@/lib/passkeys", () => ({
  enrollPasskey: enrollMock,
  verifyPasskey: verifyMock,
  removePasskey: removeMock,
  passkeysSupported: () => true,
}));

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: vi.fn(), refresh: vi.fn() }),
}));

function stubSessionAndKeys(passkeys: unknown[]) {
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const fetchMock: any = vi.fn(async () => ({ ok: true, json: async () => ({ passkeys }) }));
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

beforeEach(() => {
  enrollMock.mockClear();
  verifyMock.mockClear();
});
afterEach(() => vi.unstubAllGlobals());

describe("SecurityPanel", () => {
  it("offers setup when no passkeys exist and enrolls on click", async () => {
    stubSessionAndKeys([]);
    render(<SecurityPanel csrfToken="csrf-tok" />);
    await waitFor(() => expect(screen.getByText(/No passkeys yet/)).toBeTruthy());
    fireEvent.click(screen.getByRole("button", { name: /Set up my passkey/ }));
    await waitFor(() => expect(enrollMock).toHaveBeenCalledWith("csrf-tok", "passkey 1"));
    await waitFor(() => expect(screen.getByRole("status").textContent).toMatch(/passkey is set up/));
  });

  it("lists existing passkeys and runs the verify ceremony", async () => {
    stubSessionAndKeys([{ id: 5, label: "laptop", created_at: "2026-01-01T00:00:00Z", last_used_at: null }]);
    render(<SecurityPanel csrfToken="csrf-tok" />);
    await waitFor(() => expect(screen.getByText(/laptop/)).toBeTruthy());
    expect(screen.getByRole("button", { name: /Add another passkey/ })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /Verify my passkey now/ }));
    await waitFor(() => expect(verifyMock).toHaveBeenCalledWith("csrf-tok"));
    await waitFor(() => expect(screen.getByRole("status").textContent).toMatch(/admin area is unlocked/));
  });

  it("surfaces ceremony failures in plain language", async () => {
    verifyMock.mockRejectedValueOnce(new Error("the passkey verification failed"));
    stubSessionAndKeys([{ id: 5, label: "laptop", created_at: "2026-01-01T00:00:00Z", last_used_at: null }]);
    render(<SecurityPanel csrfToken="csrf-tok" />);
    await waitFor(() => expect(screen.getByText(/laptop/)).toBeTruthy());
    fireEvent.click(screen.getByRole("button", { name: /Verify my passkey now/ }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/verification failed/));
  });

  it("asks signed-out visitors to sign in", async () => {
    render(<SecurityPanel csrfToken={null} />);
    await waitFor(() => expect(screen.getByText(/sign in/)).toBeTruthy());
    expect(screen.getByRole("link", { name: /sign in/ })).toBeTruthy();
  });

  it("removes a passkey after confirmation", async () => {
    stubSessionAndKeys([{ id: 5, label: "laptop key", created_at: "2025-01-01T00:00:00Z", last_used_at: null }]);
    vi.stubGlobal("confirm", vi.fn(() => true));
    render(<SecurityPanel csrfToken="csrf-tok" />);
    await waitFor(() => expect(screen.getByText(/laptop key/)).toBeTruthy());
    fireEvent.click(screen.getByRole("button", { name: "Remove" }));
    await waitFor(() => expect(removeMock).toHaveBeenCalledWith("csrf-tok", 5));
    await waitFor(() => expect(screen.getByText(/was removed/)).toBeTruthy());
  });

  it("does not remove a passkey when the confirmation is declined", async () => {
    stubSessionAndKeys([{ id: 5, label: "laptop key", created_at: "2025-01-01T00:00:00Z", last_used_at: null }]);
    vi.stubGlobal("confirm", vi.fn(() => false));
    render(<SecurityPanel csrfToken="csrf-tok" />);
    await waitFor(() => expect(screen.getByText(/laptop key/)).toBeTruthy());
    fireEvent.click(screen.getByRole("button", { name: "Remove" }));
    expect(removeMock).not.toHaveBeenCalled();
  });
});

