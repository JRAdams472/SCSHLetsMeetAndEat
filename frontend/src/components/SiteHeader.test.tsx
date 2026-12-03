import { describe, expect, it, vi, beforeEach } from "vitest";
import { render, screen, within } from "@testing-library/react";
import SiteHeader from "./SiteHeader";
import SiteFooter from "./SiteFooter";

vi.mock("next/headers", () => ({
  headers: vi.fn(async () => new Headers({ cookie: "meetandeat_session=test" })),
}));

const fetchMeMock = vi.hoisted(() => vi.fn());
vi.mock("@/lib/api", () => ({
  fetchMe: fetchMeMock,
}));

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: vi.fn(), refresh: vi.fn() }),
}));

describe("SiteHeader", () => {
  beforeEach(() => {
    fetchMeMock.mockReset();
    fetchMeMock.mockResolvedValue(null);
  });

  async function renderHeader(currentPath = "/") {
    render(await SiteHeader({ currentPath }));
  }

  it("shows both brand identities with the community mark first", async () => {
    await renderHeader();
    expect(screen.getByAltText(/Sun City Shadow Hills community logo/)).toBeTruthy();
    const brand = screen.getByRole("link", { name: "Lets Meet and Eat home" });
    expect(brand).toBeTruthy();
    expect(within(brand).getByText("Meet")).toBeTruthy();
    expect(within(brand).getByText("Eat")).toBeTruthy();
    expect(
      screen.getByAltText(/Sun City Shadow Hills community logo/).compareDocumentPosition(brand) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });

  it("uses literal navigation labels", async () => {
    await renderHeader();
    expect(screen.getByRole("link", { name: "Home" })).toBeTruthy();
    expect(screen.getByRole("link", { name: "Calendar" })).toBeTruthy();
  });

  it("marks the current page in navigation", async () => {
    await renderHeader("/calendar");
    const calendar = screen.getByRole("link", { name: "Calendar" });
    expect(calendar.getAttribute("aria-current")).toBe("page");
    const home = screen.getByRole("link", { name: "Home" });
    expect(home.getAttribute("aria-current")).toBeNull();
  });

  it("shows a Sign In link when signed out", async () => {
    await renderHeader();
    expect(screen.getByRole("link", { name: "Sign In" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: /Sign Out/ })).toBeNull();
  });

  it("offers a My Account link when signed in", async () => {
    fetchMeMock.mockResolvedValue({
      user: { id: 1, email: "mary@example.com", display_name: "Mary Smith", role: "member", disabled: false },
      csrfToken: "csrf-test",
    });
    await renderHeader();
    const account = screen.getByRole("link", { name: "My Account" });
    expect(account.getAttribute("href")).toBe("/account/security");
  });

  it("hides the My Account link when signed out", async () => {
    await renderHeader();
    expect(screen.queryByRole("link", { name: "My Account" })).toBeNull();
  });

  it("shows the member name and Sign Out when signed in", async () => {
    fetchMeMock.mockResolvedValue({
      user: { id: 1, email: "mary@example.com", display_name: "Mary Smith", role: "member", disabled: false },
      csrfToken: "csrf-test",
    });
    await renderHeader();
    expect(screen.getByText(/Signed in as Mary Smith/)).toBeTruthy();
    expect(screen.getByRole("button", { name: "Sign Out" })).toBeTruthy();
    expect(screen.queryByRole("link", { name: "Sign In" })).toBeNull();
  });

  it("shows the Admin link for administrators", async () => {
    fetchMeMock.mockResolvedValue({
      user: { id: 1, email: "a@example.com", display_name: "Admin", role: "admin", disabled: false },
      csrfToken: "csrf-test",
    });
    await renderHeader();
    expect(screen.getByRole("link", { name: "Admin" })).toBeTruthy();
  });

  it("shows the Admin link for the superuser", async () => {
    fetchMeMock.mockResolvedValue({
      user: { id: 1, email: "s@example.com", display_name: "Super", role: "superuser", disabled: false },
      csrfToken: "csrf-test",
    });
    await renderHeader();
    expect(screen.getByRole("link", { name: "Admin" })).toBeTruthy();
  });

  it("hides the Admin link from ordinary members", async () => {
    fetchMeMock.mockResolvedValue({
      user: { id: 1, email: "m@example.com", display_name: "Mary", role: "member", disabled: false },
      csrfToken: "csrf-test",
    });
    await renderHeader();
    expect(screen.queryByRole("link", { name: "Admin" })).toBeNull();
  });
});
describe("SiteFooter", () => {
  it("names the club and community", () => {
    render(<SiteFooter />);
    expect(screen.getByText(/Lets Meet & Eat/)).toBeTruthy();
    expect(screen.getByText(/Sun City Shadow Hills/)).toBeTruthy();
  });
});

describe("SiteHeader admin and account navigation", () => {
  async function renderHeader(currentPath = "/") {
    render(await SiteHeader({ currentPath }));
  }

  beforeEach(() => {
    fetchMeMock.mockReset();
    fetchMeMock.mockResolvedValue(null);
  });

  it("shows the Admin link to administrators", async () => {
    fetchMeMock.mockResolvedValue({
      user: { id: 2, email: "mary@example.com", display_name: "Mary Jones", role: "admin", disabled: false },
      csrfToken: "csrf-test",
      mfaVerified: true,
    });
    await renderHeader();
    expect(screen.getByRole("link", { name: "Admin" })).toBeTruthy();
  });

  it("hides the Admin link from ordinary members", async () => {
    fetchMeMock.mockResolvedValue({
      user: { id: 1, email: "dorothy@example.com", display_name: "Dorothy Lane", role: "member", disabled: false },
      csrfToken: "csrf-test",
    });
    await renderHeader();
    expect(screen.queryByRole("link", { name: "Admin" })).toBeNull();
  });

  it("marks My Account as current on the security page", async () => {
    fetchMeMock.mockResolvedValue({
      user: { id: 1, email: "dorothy@example.com", display_name: "Dorothy Lane", role: "member", disabled: false },
      csrfToken: "csrf-test",
    });
    await renderHeader("/account/security");
    const account = screen.getByRole("link", { name: "My Account" });
    expect(account.getAttribute("aria-current")).toBe("page");
  });

  it("marks Admin as current in the admin area", async () => {
    fetchMeMock.mockResolvedValue({
      user: { id: 2, email: "mary@example.com", display_name: "Mary Jones", role: "superuser", disabled: false },
      csrfToken: "csrf-test",
      mfaVerified: true,
    });
    await renderHeader("/admin");
    const admin = screen.getByRole("link", { name: "Admin" });
    expect(admin.getAttribute("aria-current")).toBe("page");
  });

  it("marks Sign In as current on the sign-in page", async () => {
    await renderHeader("/signin");
    const signIn = screen.getByRole("link", { name: "Sign In" });
    expect(signIn.getAttribute("aria-current")).toBe("page");
  });
});
