import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import UserRow from "./UserRow";

const refreshMock = vi.hoisted(() => vi.fn());
vi.mock("next/navigation", () => ({
  useRouter: () => ({ refresh: refreshMock }),
}));

const member = {
  id: 5,
  email: "member@example.com",
  display_name: "Mary Smith",
  role: "member",
  disabled: false,
};

function renderRow(user = member, currentUserId = 1) {
  return render(
    <table>
      <tbody>
        <UserRow user={user} csrfToken="csrf-test" currentUserId={currentUserId} />
      </tbody>
    </table>,
  );
}

describe("UserRow", () => {
  beforeEach(() => {
    refreshMock.mockReset();
    vi.unstubAllGlobals();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("shows the member's name, email, and active status", () => {
    renderRow();
    expect(screen.getByText("Mary Smith")).toBeDefined();
    expect(screen.getByText("member@example.com")).toBeDefined();
    expect(screen.getByText("Active")).toBeDefined();
  });

  it("asks for confirmation before disabling", () => {
    renderRow();
    fireEvent.click(screen.getByRole("button", { name: "Disable this member" }));
    expect(screen.getByText(/signed out immediately/i)).toBeDefined();
  });

  it("disables a member after confirmation", async () => {
    const fetchMock = vi.fn(async () => ({ ok: true, status: 200, json: async () => ({}) }));
    vi.stubGlobal("fetch", fetchMock);
    renderRow();
    fireEvent.click(screen.getByRole("button", { name: "Disable this member" }));
    fireEvent.click(screen.getByRole("button", { name: "Yes, disable" }));

    await waitFor(() => expect(refreshMock).toHaveBeenCalled());
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/v1/admin/users/5",
      expect.objectContaining({
        method: "PATCH",
        body: JSON.stringify({ disabled: true }),
      }),
    );
  });

  it("can cancel the disable confirmation", () => {
    renderRow();
    fireEvent.click(screen.getByRole("button", { name: "Disable this member" }));
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByText(/signed out immediately/i)).toBeNull();
  });

  it("re-enables a disabled member without confirmation", async () => {
    const fetchMock = vi.fn(async () => ({ ok: true, status: 200, json: async () => ({}) }));
    vi.stubGlobal("fetch", fetchMock);
    renderRow({ ...member, disabled: true });

    expect(screen.getByText(/cannot sign in/i)).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Re-enable this member" }));
    await waitFor(() => expect(refreshMock).toHaveBeenCalled());
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/v1/admin/users/5",
      expect.objectContaining({ body: JSON.stringify({ disabled: false }) }),
    );
  });

  it("never offers controls for the admin's own account", () => {
    renderRow({ ...member, role: "admin" }, 5);
    expect(screen.getByText(/your own account/i)).toBeDefined();
    expect(screen.queryByRole("button", { name: /Disable/ })).toBeNull();
  });

  it("reports a failed update", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => ({ ok: false, status: 500, json: async () => ({}) })));
    renderRow();
    fireEvent.click(screen.getByRole("button", { name: "Disable this member" }));
    fireEvent.click(screen.getByRole("button", { name: "Yes, disable" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/did not go through/));
  });

  it("handles a network failure", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new Error("offline"))));
    renderRow();
    fireEvent.click(screen.getByRole("button", { name: "Disable this member" }));
    fireEvent.click(screen.getByRole("button", { name: "Yes, disable" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/did not go through/));
  });
});
