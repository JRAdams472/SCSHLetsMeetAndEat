import { describe, expect, it, vi, beforeEach } from "vitest";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import DeleteAccount from "./DeleteAccount";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: vi.fn(), refresh: vi.fn() }),
}));

describe("DeleteAccount", () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it("explains consequences before confirming", () => {
    render(<DeleteAccount csrfToken="token" />);
    fireEvent.click(screen.getByText("I want to delete my account"));
    expect(screen.getByText(/This cannot be undone/)).toBeTruthy();
    expect((screen.getByText("Delete my account permanently") as HTMLButtonElement).disabled).toBe(true);
  });

  it("deletes with the password and posts to DELETE /me", async () => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, json: async () => ({}) });
    vi.stubGlobal("fetch", fetchMock);
    render(<DeleteAccount csrfToken="token" />);
    fireEvent.click(screen.getByText("I want to delete my account"));
    fireEvent.change(screen.getByLabelText(/password/i), { target: { value: "pw" } });
    fireEvent.click(screen.getByText("Delete my account permanently"));
    await waitFor(() => expect(fetchMock).toHaveBeenCalled());
    expect(fetchMock.mock.calls[0][0]).toBe("/api/v1/me");
    expect(fetchMock.mock.calls[0][1].method).toBe("DELETE");
  });

  it("shows the server error when deletion fails", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue({
      ok: false,
      json: async () => ({ error: { message: "that password does not match this account" } }),
    }));
    render(<DeleteAccount csrfToken="token" />);
    fireEvent.click(screen.getByText("I want to delete my account"));
    fireEvent.change(screen.getByLabelText(/password/i), { target: { value: "pw" } });
    fireEvent.click(screen.getByText("Delete my account permanently"));
    await screen.findByText("that password does not match this account");
  });
});
