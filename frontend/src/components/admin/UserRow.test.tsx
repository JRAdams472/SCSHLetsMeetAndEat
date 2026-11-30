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

function renderRow(user = member, currentUserId = 1, currentUserRole = "admin") {
  return render(
    <table>
      <tbody>
        <UserRow
          user={user}
          csrfToken="csrf-test"
          currentUserId={currentUserId}
          currentUserRole={currentUserRole}
        />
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

describe("UserRow role management", () => {
  beforeEach(() => {
    refreshMock.mockReset();
    vi.unstubAllGlobals();
  });

  it("hides appointment controls from ordinary admins", () => {
    renderRow(member, 1, "admin");
    expect(screen.queryByRole("button", { name: "Make administrator" })).toBeNull();
  });

  it("hides disable controls for privileged accounts when the viewer is an admin", () => {
    renderRow({ ...member, role: "admin" }, 1, "admin");
    expect(screen.queryByRole("button", { name: "Disable this member" })).toBeNull();
  });

  it("still lets admins disable ordinary members", () => {
    renderRow(member, 1, "admin");
    expect(screen.getByRole("button", { name: "Disable this member" })).toBeDefined();
  });

  it("offers promotion to superusers and requires attestation", async () => {
    const fetchMock = vi.fn(async () => ({ ok: true, status: 200, json: async () => ({}) }));
    vi.stubGlobal("fetch", fetchMock);
    renderRow(member, 1, "superuser");

    fireEvent.click(screen.getByRole("button", { name: "Make administrator" }));
    expect(screen.getByText(/how you verified their identity/i)).toBeDefined();

    // The confirm button stays disabled until an attestation method is chosen.
    const confirm = screen.getByRole("button", { name: "Yes, make them an administrator" });
    expect((confirm as HTMLButtonElement).disabled).toBe(true);

    fireEvent.click(screen.getByLabelText(/In person/));
    expect((confirm as HTMLButtonElement).disabled).toBe(false);
    fireEvent.click(confirm);

    await waitFor(() => expect(refreshMock).toHaveBeenCalled());
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/v1/admin/users/5/role",
      expect.objectContaining({
        method: "POST",
        body: JSON.stringify({ role: "admin", attestation_method: "in-person" }),
      }),
    );
  });

  it("can cancel a promotion", () => {
    renderRow(member, 1, "superuser");
    fireEvent.click(screen.getByRole("button", { name: "Make administrator" }));
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByText(/how you verified their identity/i)).toBeNull();
  });

  it("offers demotion for administrators and confirms without attestation", async () => {
    const fetchMock = vi.fn(async () => ({ ok: true, status: 200, json: async () => ({}) }));
    vi.stubGlobal("fetch", fetchMock);
    renderRow({ ...member, role: "admin" }, 1, "superuser");

    fireEvent.click(screen.getByRole("button", { name: "Remove administrator" }));
    fireEvent.click(screen.getByRole("button", { name: "Yes, remove administrator" }));

    await waitFor(() => expect(refreshMock).toHaveBeenCalled());
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/v1/admin/users/5/role",
      expect.objectContaining({
        method: "POST",
        body: JSON.stringify({ role: "member" }),
      }),
    );
  });

  it("never offers appointment controls for other superusers", () => {
    renderRow({ ...member, role: "superuser" }, 1, "superuser");
    expect(screen.queryByRole("button", { name: "Make administrator" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Remove administrator" })).toBeNull();
  });

  it("shows the superuser badge", () => {
    renderRow({ ...member, role: "superuser" }, 1, "superuser");
    expect(screen.getByText("Superuser")).toBeDefined();
  });

  it("asks for confirmation before deleting an account", () => {
    renderRow();
    fireEvent.click(screen.getByRole("button", { name: "Delete account" }));
    expect(screen.getByText(/cannot be undone/i)).toBeDefined();
  });

  it("deletes a member account after confirmation", async () => {
    const fetchMock = vi.fn(async () => ({ ok: true, status: 200, json: async () => ({}) }));
    vi.stubGlobal("fetch", fetchMock);
    renderRow();
    fireEvent.click(screen.getByRole("button", { name: "Delete account" }));
    fireEvent.click(screen.getByRole("button", { name: "Yes, delete permanently" }));
    await waitFor(() => expect(fetchMock).toHaveBeenCalled());
    const call = fetchMock.mock.calls[0] as unknown as [string, RequestInit];
    expect(call[0]).toBe("/api/v1/admin/users/5");
    expect(call[1].method).toBe("DELETE");
  });

  it("does not offer deletion for a superuser account", () => {
    renderRow({ ...member, role: "superuser" }, 1, "superuser");
    expect(screen.queryByRole("button", { name: "Delete account" })).toBeNull();
  });

  it("does not let an ordinary admin delete another admin", () => {
    renderRow({ ...member, role: "admin" }, 1, "admin");
    expect(screen.queryByRole("button", { name: "Delete account" })).toBeNull();
  });

  it("lets a superuser delete an admin account", () => {
    renderRow({ ...member, role: "admin" }, 1, "superuser");
    expect(screen.getByRole("button", { name: "Delete account" })).toBeDefined();
  });

});
