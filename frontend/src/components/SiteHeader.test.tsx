import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import SiteHeader from "./SiteHeader";
import SiteFooter from "./SiteFooter";

describe("SiteHeader", () => {
  it("shows both brand identities", () => {
    render(<SiteHeader currentPath="/" />);
    expect(screen.getByAltText(/Lets Meet & Eat club logo/)).toBeTruthy();
    expect(screen.getByAltText(/Sun City Shadow Hills community logo/)).toBeTruthy();
  });

  it("uses literal navigation labels", () => {
    render(<SiteHeader currentPath="/" />);
    expect(screen.getByRole("link", { name: "Home" })).toBeTruthy();
    expect(screen.getByRole("link", { name: "Calendar" })).toBeTruthy();
  });

  it("marks the current page in navigation", () => {
    render(<SiteHeader currentPath="/calendar" />);
    const calendar = screen.getByRole("link", { name: "Calendar" });
    expect(calendar.getAttribute("aria-current")).toBe("page");
    const home = screen.getByRole("link", { name: "Home" });
    expect(home.getAttribute("aria-current")).toBeNull();
  });
});

describe("SiteFooter", () => {
  it("names the club and community", () => {
    render(<SiteFooter />);
    expect(screen.getByText(/Lets Meet & Eat/)).toBeTruthy();
    expect(screen.getByText(/Sun City Shadow Hills/)).toBeTruthy();
  });
});
