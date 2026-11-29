import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import NextEventCard from "./NextEventCard";
import type { ClubEvent } from "@/lib/events";

const event: ClubEvent = {
  id: "demo-x",
  title: "Italian Night at the clubhouse",
  startsAt: "2026-12-24T18:00:00",
  endsAt: "2026-12-24T20:00:00",
  location: "Montecito Clubhouse",
  host: "Lets Meet & Eat club",
  capacity: 30,
  signupCount: 12,
};

describe("NextEventCard", () => {
  it("shows the event facts first: title, when, where, host, availability", () => {
    render(<NextEventCard event={event} />);
    expect(screen.getByRole("heading", { name: /Italian Night/ })).toBeTruthy();
    expect(screen.getByText(/When:/)).toBeTruthy();
    expect(screen.getByText(/December 24, 2026/)).toBeTruthy();
    expect(screen.getByText(/Montecito Clubhouse/)).toBeTruthy();
    expect(screen.getByText(/12 of 30 spots filled/)).toBeTruthy();
  });

  it("links to the event detail page", () => {
    render(<NextEventCard event={event} />);
    const links = screen.getAllByRole("link", { name: /See event details/i });
    expect((links[0] as HTMLAnchorElement).href).toContain("/events/demo-x");
  });

  it("marks full events as full", () => {
    render(<NextEventCard event={{ ...event, signupCount: 30 }} />);
    expect(screen.getByText(/Full. All 30 spots are filled/)).toBeTruthy();
  });

  it("disables the sign-up placeholder honestly in phase 1", () => {
    render(<NextEventCard event={event} />);
    const button = screen.getByRole("button", { name: /Sign up/ });
    expect((button as HTMLButtonElement).disabled).toBe(true);
  });

  it("can hide the signup placeholder", () => {
    render(<NextEventCard event={event} showSignupPlaceholder={false} />);
    expect(screen.queryByRole("button", { name: /Sign up/ })).toBeNull();
  });

  it("omits optional facts when they are absent", () => {
    render(<NextEventCard event={{ ...event, location: undefined, host: undefined }} />);
    expect(screen.queryByText(/Where:/)).toBeNull();
    expect(screen.queryByText(/Hosted by:/)).toBeNull();
  });
});
